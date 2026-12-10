// The cmd/pgsi adapter from the Phase 2 activity collector to the two Phase 4
// API interfaces the collector's own type does not satisfy:
// api.ActiveQueriesSource (`internal/api/server.go:228`'s field, R4.1's
// GET /api/v1/active-queries) and api.TerminateSource (`internal/api/server.go:244`'s
// field, R4.5's POST /api/v1/sessions/{pid}/terminate).
//
// WHY AN ADAPTER IS NEEDED AT ALL, AND WHY IT LIVES HERE.
// The two interfaces are declared in `internal/api` in terms of `dto` types —
// `ActiveQueries(ctx, namespace, cluster) (dto.ActiveQueriesResponse, error)`
// (`internal/api/active_queries.go:99`) and
// `TerminateSession(ctx, namespace, cluster, pid) (bool, error)`
// (`internal/api/sessions.go:141`) — while the collector that owns the data
// speaks `CollectSessions(ctx, Target) ([]Session, Result, error)`
// (`internal/collector/activity.go:314`). Neither side can adopt the other's
// signature without breaking a contract the other one owns: the API's is the
// wire shape R16.8 pins with a JSON fixture and a TypeScript type, and the
// collector's is R9.1's split, where `Collect` returns the metrics half and
// `CollectSessions` the rows half from one round.
//
// So the projection lives in the composition root, which is the one package
// already importing both. `internal/api/probe_presence.go:54-55` states the rule
// for exactly this shape in the present tense — "the projection from a fleet
// entry to a collector.Target lives in cmd/pgsi (targets.go's ...)" — and
// `NewProbePresenceSource`'s second parameter is the same target-resolver func
// this file's `targets` field is. `cmd/pgsi/main.go:906` builds that closure for
// the extension-presence route; `newActivitySource` below is given an equivalent
// one for these two routes.
//
// WHY ONE TYPE FILLS TWO FIELDS.
// `internal/api/server.go:214-226` explains at length why `ActiveQueries` is a
// separate field from `Queries` — the two routes "answer different questions from
// different data" and "a deployment can serve one and not the other", so one
// field per interface is what lets it. That argument separates the *fields*; it
// does not require two *implementations*, and §5-D20's resolution names one
// source for both ("Wire both from `newRegistry`'s activity collector"). One
// value assigned to both fields keeps the two halves of R4's requirement group
// answering from the same fleet view and the same credentials, which is what stops
// the list route and the action route disagreeing about which instance a pid
// lives on.
//
// The second half of R4.5 is the reason the struct carries an opener and a config
// and not only the collector: `pg_terminate_backend` is a SQL round-trip, and the
// collector exposes no method for it (`internal/collector/activity.go`'s five
// methods are Descriptor, Collect, CollectSessions, projections and specFor).
// `internal/api/sessions.go:180` names the type it expected to be given —
// `collector.SQLExecutor` — and that type does not exist; this file is the
// implementation the docblock was written ahead of. It opens its transaction
// through `collector.SQLOpener` (`internal/collector/sql.go:143`) because that is
// the only SQL path cmd/pgsi has, and it inherits that path's `READ ONLY`
// (`internal/collector/pgxopener/pgxopener.go:440`). That is worth reading twice
// rather than glossed: R2.7's read-only transaction is a *collector* rule —
// sql.go:111-125's rationale is snapshot consistency and round-trip cost across a
// collection round — and R4.5's terminate is not a collection round. `pg_terminate_backend`
// signals a backend and writes no database state, so it executes in a read-only
// transaction, and the statement_timeout the opener applies
// (`internal/collector/pgxopener/pgxopener.go:448`) is the same bound every other
// query this process issues gets. A future `collector.SQLExecutor`, if A5's
// package grows one, replaces this field without changing either route's handler.
package main

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/frankellis/pgsql-insights/internal/api"
	"github.com/frankellis/pgsql-insights/internal/api/dto"
	"github.com/frankellis/pgsql-insights/internal/collector"
	"github.com/frankellis/pgsql-insights/internal/discovery"
)

// Compile-time proof of the two contracts. Both are asserted rather than relied
// on because `api.Config`'s fields are interfaces: a method whose signature
// drifts by one parameter type stops satisfying the interface silently at the
// assignment site, and the assignment site is a line in runServe that a test
// never executes.
var (
	_ api.ActiveQueriesSource = (*activitySource)(nil)
	_ api.TerminateSource     = (*activitySource)(nil)
)

// errNoOpenerForTerminate is the second of the two ways this source can decline a
// terminate without contradicting the fleet.
//
// The first is `errNoTerminateSource` (`internal/api/sessions.go:119`), which the
// api's own default returns and which the handler renders as 503
// ErrUnavailable (`internal/api/sessions.go:287`). This one is the same status and
// a different fact: the process has a fleet and an activity collector but no SQL
// opener, so it can answer the list from cache-shaped data and cannot make the
// call. It is not `api.ErrNotPrimary` (`internal/api/sessions.go:107`), which
// answers 403 and asserts something about the *target* — this says something about
// the server, and the two must not share a message.
var errNoOpenerForTerminate = errors.New("this process has no SQL opener: pg_terminate_backend cannot be issued (R4.5)")

// activitySource is the adapter. It holds the three read dependencies and no
// state, matching `probePresenceSource` (`internal/api/probe_presence.go:76`).
type activitySource struct {
	// activity is the collector whose rounds produce the rows. It is the
	// constructor's first argument and the only field the list route reads.
	activity *collector.ActivityCollector
	// opener and sqlCfg are the terminate path's pair, taken from the same values
	// `cmd/pgsi/main.go:704`'s `newSQLOpener` call and its `collector.SQLConfig`
	// literal already pass to every SQL collector, so the process has one answer
	// to "who do we connect as and with what timeout" rather than one per route.
	opener collector.SQLOpener
	sqlCfg collector.SQLConfig
	// targets resolves the (namespace, cluster) a request names to the
	// collector.Target the collector and the opener both need. It is a func rather
	// than a discovery.Inventory for the reason `internal/api/probe_presence.go:54`
	// gives: the projection from a fleet entry to a collector.Target lives in
	// cmd/pgsi, and a func keeps the dependency a comment, which is what lets this
	// file's behaviour be tested without a cluster.
	//
	// It is called per request rather than snapshotted, which is the rule
	// `cmd/pgsi/main.go:905` states for its own closure: "a cluster that appears
	// mid-round has to be resolvable by this route in the same round it becomes
	// collectable".
	targets func(namespace, cluster string) (collector.Target, bool)
}

// newActivitySource builds the adapter for the three arguments runServe already
// has in scope inside the discovery branch: the registry's activity collector,
// the opener, and the fleet.
//
// It takes the collector rather than the whole registry because the registry is
// the set of ten and this source needs one of them; `cmd/pgsi/main.go`'s call
// site does the `Registry.Get` and the type assertion, so a registry built without
// the activity collector (the nil-opener shape `newRegistry`'s gate produces)
// leaves both fields unassigned and each api accessor hands back its documented
// empty source — which is the correct answer for a pooler-only process and the
// same shape the seven store-backed source assignments at `cmd/pgsi/main.go:874`
// give for their own memory-profile nils.
func newActivitySource(
	activity *collector.ActivityCollector,
	opener collector.SQLOpener,
	sqlCfg collector.SQLConfig,
	targets func(namespace, cluster string) (collector.Target, bool),
) *activitySource {
	return &activitySource{activity: activity, opener: opener, sqlCfg: sqlCfg, targets: targets}
}

// targetResolver builds the (namespace, cluster) → collector.Target closure over a
// live discoverer.
//
// It exists as a function rather than an inline literal at the call site because
// there are now two of these closures in the package and they must not drift:
// `cmd/pgsi/main.go`'s extension-presence source gets one built over the same
// `collectTargets(disc.Inventory(), apiBase, logSource)` call (`cmd/pgsi/main.go:905`), and this one
// serves the two session routes. Two literals over the same expression is where
// one gets updated and the other does not.
//
// It takes *discovery.Discoverer plus the apiBase collectTargets needs for its S11
// targets, and calls Inventory() per request rather than taking a snapshotted
// []collector.Target — the rule the cited line states for its own closure: a
// cluster that appears mid-round must be resolvable in the round it appears.
func targetResolver(disc *discovery.Discoverer, apiBase string, logSource collector.LogSource) func(namespace, cluster string) (collector.Target, bool) {
	return func(namespace, cluster string) (collector.Target, bool) {
		for _, t := range collectTargets(disc.Inventory(), apiBase, logSource) {
			if t.Namespace == namespace && t.Cluster == cluster {
				return t, true
			}
		}
		return collector.Target{}, false
	}
}

// ActiveQueries implements api.ActiveQueriesSource by running one round against
// the instance the request names and projecting it into R4.1's response.
//
// The round is `CollectSessions`, not `Collect`: R9.1 puts session rows on the
// API plane and metrics on the other, and `CollectSessions` is the entry point
// R4.8's acceptance test names. One call means one read-only transaction
// (R2.7), which is the property the whole response depends on — the scorecard,
// the top-50 list and the chains all have to be derived from the same set of rows
// or the header can contradict the table beneath it, which is what
// `internal/api/dto/sessions.go:162-172` exists to prevent.
//
// An unknown (namespace, cluster) answers empty rather than erroring, and that is
// the list-route rule, not a shortcut: `emptyActiveQueriesSource`
// (`internal/api/active_queries.go:103`) answers "no sessions" for any cluster
// because "a cluster with no backends is a cluster that exists"
// (`internal/api/active_queries.go:112`), and `probePresenceSource`
// (`internal/api/probe_presence.go:112`) returns nil for the same reason. A 503
// here would be a claim about *why* there are no rows, made by a code path that is
// being asked what the rows are.
//
// A failed round does error, and the handler turns it into 503 ErrUnavailable
// (`internal/api/active_queries.go:238`). That is the honest mapping: the
// collector reached the instance and the query failed, which is neither "no
// sessions" nor "no such cluster".
func (s *activitySource) ActiveQueries(ctx context.Context, namespace, cluster string) (dto.ActiveQueriesResponse, error) {
	tgt, ok := s.targets(namespace, cluster)
	if !ok {
		// projectSessions(nil) yields the byte-identical shape
		// emptyActiveQueriesSource returns — empty non-nil data, an initialised
		// empty byState, an empty non-nil chains list — so the two sources cannot
		// put two encodings of "nothing" on the wire.
		return projectActiveQueries(nil), nil
	}

	sessions, _, err := s.activity.CollectSessions(ctx, tgt)
	if err != nil {
		// The Result is dropped. R2.7's round accounting belongs to the scheduler's
		// budget (R13.1), and this route's contract has no field for it —
		// dto.ActiveQueriesResponse's four keys are data, scorecard, blockingChains
		// and meta, and none of them is "how many queries this took".
		return dto.ActiveQueriesResponse{}, err
	}
	return projectActiveQueries(sessions), nil
}

// TerminateSession implements api.TerminateSource by issuing
// pg_terminate_backend on the instance the request names and reporting PG's
// answer.
//
// The replica refusal comes before the query, and it is the adapter's job rather
// than the handler's because the handler cannot know it: `api.ErrNotPrimary`
// (`internal/api/sessions.go:107`) is documented as "the source's refusal to act
// on a replica" and the interface method's own docblock (`internal/api/sessions.go:144-146`)
// instructs the implementation that it "must not attempt the call in that case".
// The handler has the same fact available and deliberately does not use it — it
// maps the error to 403 (`internal/api/sessions.go:282`) instead of pre-checking,
// because the authority on a target's role is the thing that resolves the target.
//
// The pid is inlined into the statement rather than bound as a parameter because
// `collector.Tx.Query` takes a bare string (`internal/collector/sql.go:133`) with
// no argument list — the same shape every collector's projection is built for.
// That is safe here for a reason worth naming: the handler parses the pid with
// `strconv.Atoi` and rejects anything that is not a positive integer
// (`internal/api/sessions.go:231`), so by the time this line runs the value is an
// `int` and `%d` renders exactly the digits that were validated. The statement is
// aliased to `terminated` because the column name PG would otherwise give is
// `pg_terminate_backend`, and reading a value back by a name the query chose is
// weaker than reading it back by a name the query states.
func (s *activitySource) TerminateSession(ctx context.Context, namespace, cluster string, pid int) (bool, error) {
	tgt, ok := s.targets(namespace, cluster)
	if !ok {
		// The keyed-route rule: a request that names a pid and gets nothing has one
		// true answer and "no rows" is not it (`internal/api/sessions.go:152`).
		// This is the same 503 the api's own default produces, with a message that
		// says which of the two reasons applies.
		return false, fmt.Errorf("no instance %s/%s in this process's fleet: cannot terminate pid %d (R4.5)", namespace, cluster, pid)
	}

	// R4.5's refusal, before the connection is opened. Target.Role is R9.3's
	// instance_role and carries "primary", "replica" or "" (`internal/collector/
	// collector.go:424`), sourced from cnpg.io/instanceRole
	// (`internal/api/dto/clusters.go:226`). An empty role is not a replica, so it
	// does not trigger this branch: refusing on "unknown" would decline work the
	// process may well do, and PG's own permission check is the authority for a
	// target whose role the CR does not state.
	if tgt.Role == "replica" {
		return false, api.ErrNotPrimary
	}

	if s.opener == nil {
		return false, errNoOpenerForTerminate
	}

	tx, err := s.opener.Begin(ctx, tgt, s.sqlCfg)
	if err != nil {
		return false, fmt.Errorf("begin on %s: %w", tgt.Key(), err)
	}

	rows, err := tx.Query(ctx, fmt.Sprintf("SELECT pg_terminate_backend(%d) AS terminated", pid))
	if err != nil {
		// Every path ends the transaction. The rule is sql.go:126-128's — "a failed
		// round cannot leak a transaction open on the instance" — and it applies to
		// a terminate exactly as it does to a collection round.
		_ = tx.Rollback()
		return false, fmt.Errorf("pg_terminate_backend(%d) on %s: %w", pid, tgt.Key(), err)
	}

	if len(rows) == 0 {
		_ = tx.Rollback()
		return false, fmt.Errorf("pg_terminate_backend(%d) on %s returned no row", pid, tgt.Key())
	}

	raw, ok := rows[0].Get("terminated")
	if !ok {
		_ = tx.Rollback()
		return false, fmt.Errorf("pg_terminate_backend(%d) on %s returned no `terminated` column", pid, tgt.Key())
	}

	// PG's boolean renders through pgxopener's stringify (`internal/collector/
	// pgxopener/pgxopener.go:635`) as Go's `%v` of a bool — "true" or "false" —
	// and strconv.ParseBool accepts that spelling (and the "t"/"f" a text-format
	// driver would give), so one parse covers both without a second table of
	// truth about how a boolean is spelled.
	terminated, err := strconv.ParseBool(raw)
	if err != nil {
		_ = tx.Rollback()
		return false, fmt.Errorf("pg_terminate_backend(%d) on %s: unparseable result %q", pid, tgt.Key(), raw)
	}

	// Commit, not Rollback. The function's effect is not transactional — the
	// target backend is gone whether or not this transaction closes cleanly — but
	// `SET LOCAL statement_timeout` and the read-only property were both set
	// inside it, and Commit is the path that ends the transaction the way
	// `internal/collector/sql.go:129-130` documents for the success case.
	if err := tx.Commit(); err != nil {
		return false, fmt.Errorf("commit on %s: %w", tgt.Key(), err)
	}
	return terminated, nil
}

// projectActiveQueries is the single place a collector session set becomes
// R4.1's response body.
//
// It is one function over the three keys rather than three call sites because the
// three must come from one session set: `internal/api/dto/sessions.go:162-172`
// documents that `scorecard.total` is the count *before* the top-50 cut
// specifically so the header and the table cannot disagree, and a response
// assembled from two different sets would break that with no field left to notice.
//
// The `action` column is deliberately not filled here. The collector leaves it
// empty and says why on the struct it leaves it empty on
// (`internal/collector/activity.go:231`): the value depends on R12.8's
// `--allow-actions`, a runtime flag on the API server and not a fact about the
// session. The handler owns it and fills every copy of it
// (`internal/api/active_queries.go:174`'s applyActions walks all four sites a row
// appears in); a projection that set it would be a second answer, and the handler
// would overwrite it anyway.
func projectActiveQueries(sessions []collector.Session) dto.ActiveQueriesResponse {
	return dto.ActiveQueriesResponse{
		Data:           projectSessions(collector.TopSessions(sessions, 0)),
		Scorecard:      projectScorecard(collector.Summarize(sessions)),
		BlockingChains: projectChains(collector.BlockingChains(sessions)),
	}
}

// projectSessions projects the top-N slice into R4.1's table rows.
//
// The empty case returns an empty non-nil slice, never nil: dto's contract is that
// its list fields are never null, because "`[]` and `null` would be two encodings
// of one fact and the UI would have to handle both"
// (`internal/api/dto/sessions.go:130-132`). `make([]dto.SessionView, 0, n)` gives
// that for every n including zero.
func projectSessions(sessions []collector.Session) []dto.SessionView {
	out := make([]dto.SessionView, 0, len(sessions))
	for i := range sessions {
		out = append(out, projectSession(sessions[i]))
	}
	return out
}

// projectSession is the field-for-field projection of one collector.Session onto
// one dto.SessionView.
//
// "Field for field" is the dto's own words for the relationship
// (`internal/api/dto/sessions.go:50`), and the two field lists are the same
// nineteen members — so this function has no decisions in it, which is the point:
// a projection with decisions in it is where a field gets dropped, and a dropped
// field on this route is a missing column in R10.8's table.
func projectSession(s collector.Session) dto.SessionView {
	// blockingPids is the one field that needs a guard rather than a copy. dto's
	// never-null rule (`internal/api/dto/sessions.go:196-198`) covers it, and
	// collector.Session.BlockingPids is nil for the overwhelmingly common
	// not-blocked session (parseBlockingPids returns nil for an empty array,
	// `internal/collector/activity.go:710-713`), so a plain copy would put `null`
	// on the wire for every unblocked row.
	pids := s.BlockingPids
	if pids == nil {
		pids = []int{}
	}

	return dto.SessionView{
		Pid:                        s.Pid,
		Query:                      s.Query,
		QueryType:                  s.QueryType,
		Status:                     s.Status,
		SessionDurationSeconds:     s.SessionDurationSeconds,
		TransactionDurationSeconds: s.TransactionDurationSeconds,
		QueryDurationSeconds:       s.QueryDurationSeconds,
		WaitEventType:              s.WaitEventType,
		WaitEvent:                  s.WaitEvent,
		UnknownWaitEvent:           s.UnknownWaitEvent,
		Database:                   s.Database,
		ApplicationName:            s.ApplicationName,
		UserName:                   s.UserName,
		ClientAddress:              s.ClientAddress,
		ClientPort:                 s.ClientPort,
		BackendType:                s.BackendType,
		QueryID:                    s.QueryID,
		BlockingPids:               pids,
		Action:                     s.Action,
		SourceTime:                 s.SourceTime,
	}
}

// projectScorecard projects collector.Scorecard onto dto.ScorecardView.
//
// The two pointer fields keep their pointer-ness for the reason the dto gives
// (`internal/api/dto/sessions.go:179-181`): "no such session exists" is a third
// state besides every row, and a zero-valued SessionView would say "pid 0, 0
// seconds" where the omission says the truth. Copying through a local and taking
// its address is what keeps the projected copy independent of the collector's
// slice — the handler later writes `action` through this pointer
// (`internal/api/active_queries.go:180`), and aliasing the collector's own
// element would let an API response mutate a collector value.
func projectScorecard(sc collector.Scorecard) dto.ScorecardView {
	v := dto.ScorecardView{ByState: sc.ByState, Total: sc.Total}
	if v.ByState == nil {
		// Summarize initialises it (`internal/collector/activity.go:608`), so this
		// is a guard against a Scorecard built any other way, not a live path.
		v.ByState = map[string]int{}
	}
	if sc.LongestQuery != nil {
		longest := projectSession(*sc.LongestQuery)
		v.LongestQuery = &longest
	}
	if sc.LongestIdleInTransaction != nil {
		idle := projectSession(*sc.LongestIdleInTransaction)
		v.LongestIdleInTransaction = &idle
	}
	return v
}

// projectChains projects R4.4's chains onto their dto shape.
//
// `blockers` is built as an empty non-nil slice even when a chain has none, for
// the never-null rule (`internal/api/dto/sessions.go:210-212`). The collector
// guarantees a chain always has at least one blocker
// (`internal/collector/activity.go:728`), so the empty case is unreachable here
// and still correct to handle.
func projectChains(chains []collector.BlockingChain) []dto.BlockingChainView {
	out := make([]dto.BlockingChainView, 0, len(chains))
	for _, c := range chains {
		blockers := make([]dto.SessionView, 0, len(c.Blockers))
		for _, b := range c.Blockers {
			blockers = append(blockers, projectSession(b))
		}
		out = append(out, dto.BlockingChainView{
			Blocked:  projectSession(c.Blocked),
			Blockers: blockers,
		})
	}
	return out
}

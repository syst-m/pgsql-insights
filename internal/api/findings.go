// GET /api/v1/insights/findings — R5.11's sequence findings, R5.12's xmin horizon
// and R3.16's setup classification, over HTTP.
//
//	GET /api/v1/insights/findings?namespace=&cluster=&db=&limit=&sort=&cursor=
//
// # The parameter set this route owes R8.4
//
// The file landed through PR #9 with a handler that accepted exactly two query
// parameters and answered 400 to any other. R8.4 says *every* list endpoint
// supports `?namespace=`, `?cluster=`, `?db=`, `?from=`, `?to=`, `?limit=` and
// `?sort=`, and R8.10 gives every one of them a cursor — so `?limit=20` and
// `?cursor=…` were InvalidRequest on the one insights route that was written
// last, while the envelope it returned already carried `meta.total`,
// `truncated: false` and no `nextCursor`: the body advertised R8.4's paging
// fields and the handler refused to page. A client generated from
// api/openapi.yaml sends exactly the parameters the route rejected.
//
// The repair is the shape the other list routes take, and it is none of it new:
// the query is `ListQuery`, parsed by paging.go's `parseListQuery` against this
// route's `QuerySpec`, and the page is cut by `pageRows`. What this file
// contributes is the per-route half the shared machinery is parameterised on —
// the sort vocabulary, the row identity and the sort-key function — which is the
// split paging.go's own header states ("the generic half lives here and the
// per-resource half stays with the resource"). The unknown-parameter guard that
// used to be private to this file is now `rejectUnknownParams` beside the parser
// it complements, because R8.4's parameter set is the one thing both halves have
// to agree on.
package api

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/syst-m/pgsql-insights/internal/api/dto"
	"github.com/syst-m/pgsql-insights/internal/collector"
)

// FindingsPath is GET /api/v1/insights/findings.
const FindingsPath = "/api/v1/insights/findings"

// FindingSource returns the findings for one optional (namespace, cluster)
// filter. An empty string means "do not filter on that field".
//
// The signature takes the two scope fields rather than a `ListQuery` because
// that is all a finding is scoped by: `db`, `from` and `to` are accepted by the
// route and ignored by the source (handleFindings names why), and a source that
// took the whole struct would advertise three filters it cannot apply.
type FindingSource func(namespace, cluster string) []dto.FindingView

// FindingsFromSamples projects one target's samples into findings.
//
// Only the samples that are themselves a finding are projected:
// sequence_near_max, xmin_holder_age, and statements_setup when the state is
// not ready. The companion gauges (utilization, last value, horizon age) are
// the evidence those rows quote, not extra findings.
func FindingsFromSamples(tgt collector.Target, samples []collector.Sample) []dto.FindingView {
	util := map[string]float64{}
	for _, s := range samples {
		if s.Metric != collector.MetricSequenceUtilization {
			continue
		}
		util[s.Labels["schemaname"]+"."+s.Labels["sequencename"]] = s.Value
	}
	var out []dto.FindingView
	for _, s := range samples {
		switch s.Metric {
		case collector.MetricSequenceNearMax:
			if s.Value != 1 {
				continue
			}
			key := s.Labels["schemaname"] + "." + s.Labels["sequencename"]
			pct := util[key]
			out = append(out, dto.FindingView{
				Namespace:    tgt.Namespace,
				Cluster:      tgt.Cluster,
				Pod:          tgt.Pod,
				InstanceRole: tgt.Role,
				Kind:         "sequence_exhaustion",
				Severity:     "warning",
				Summary: fmt.Sprintf("sequence %s (%s) is at %.0f%% of its maximum",
					key, s.Labels["data_type"], pct*100),
				Evidence: fmt.Sprintf("utilization=%.3f threshold=%.2f", pct, collector.SequenceWarnRatio),
				Action:   "Move the sequence to bigint before nextval fails at the type maximum. A serial or identity column is the sequence's owner.",
			})
		case collector.MetricXminHolder:
			out = append(out, xminFinding(tgt, s))
		case collector.MetricStatementsSetup:
			if s.Labels["state"] == collector.SetupReady || s.Value >= 2 {
				continue
			}
			out = append(out, setupFinding(tgt, s))
		}
	}
	return out
}

func xminFinding(tgt collector.Target, s collector.Sample) dto.FindingView {
	kind := s.Labels["holder_kind"]
	id := s.Labels["holder_id"]
	action := "Inspect the holder. Vacuum cannot advance the xmin horizon past it."
	switch kind {
	case "backend":
		action = "Commit or roll back this backend. An idle-in-transaction session holds the xmin horizon until it ends."
	case "prepared":
		action = "COMMIT PREPARED or ROLLBACK PREPARED for this transaction. A prepared transaction holds xmin until it is finished."
	case "replication_slot":
		action = "Drop the replication slot if nothing is consuming it, or advance the consumer. An inactive slot retains xmin and WAL."
	case "hot_standby_feedback":
		action = "A replica is sending hot_standby_feedback. A long query on that replica holds vacuum on the primary until the query ends."
	}
	return dto.FindingView{
		Namespace:    tgt.Namespace,
		Cluster:      tgt.Cluster,
		Pod:          tgt.Pod,
		InstanceRole: tgt.Role,
		Kind:         "xmin_horizon",
		Severity:     "warning",
		Summary:      fmt.Sprintf("%s %s holds the xmin horizon at age %.0f", kind, id, s.Value),
		Evidence:     fmt.Sprintf("holder_kind=%s holder_id=%s age=%.0f detail=%s", kind, id, s.Value, s.Labels["detail"]),
		Action:       action,
	}
}

func setupFinding(tgt collector.Target, s collector.Sample) dto.FindingView {
	state := s.Labels["state"]
	db := s.Labels["datname"]
	summary := "pg_stat_statements is not queryable"
	if db != "" {
		summary = fmt.Sprintf("pg_stat_statements is not ready in database %s (%s)", db, state)
	} else if state != "" {
		summary = fmt.Sprintf("pg_stat_statements is not queryable (%s)", state)
	}
	return dto.FindingView{
		Namespace:    tgt.Namespace,
		Cluster:      tgt.Cluster,
		Pod:          tgt.Pod,
		InstanceRole: tgt.Role,
		Kind:         "statements_setup",
		Severity:     "warning",
		Database:     db,
		Summary:      summary,
		Evidence:     "state=" + state,
		Action:       collector.SetupAction(state),
	}
}

// TargetFindings builds the FindingSource the server calls. targets is read
// on each request so a cluster that appears after startup is visible without
// a restart. samples is collector.Sink.Samples.
func TargetFindings(targets func() []collector.Target, samples func(collector.Target, string) []collector.Sample) FindingSource {
	return func(namespace, cluster string) []dto.FindingView {
		if targets == nil || samples == nil {
			return nil
		}
		return FindingsForTargets(namespace, cluster, targets(), samples)
	}
}

// FindingsForTargets is the production FindingSource: one pass over the SQL
// targets, reading the four collectors that publish the diagnostic samples.
func FindingsForTargets(namespace, cluster string, targets []collector.Target, samples func(collector.Target, string) []collector.Sample) []dto.FindingView {
	names := []string{
		collector.CollectorSequences,
		collector.CollectorXmin,
		collector.CollectorSettings,
		collector.CollectorStatement,
	}
	var out []dto.FindingView
	for _, t := range targets {
		if t.Source != collector.SourceSQL {
			continue
		}
		if namespace != "" && t.Namespace != namespace {
			continue
		}
		if cluster != "" && t.Cluster != cluster {
			continue
		}
		for _, name := range names {
			out = append(out, FindingsFromSamples(t, samples(t, name))...)
		}
	}
	return DedupeFindings(out)
}

// DedupeFindings drops the statements collector's database-less sample when
// the settings collector has already classified the same pod per database.
// The per-database row is the more specific of the two and names the action.
func DedupeFindings(in []dto.FindingView) []dto.FindingView {
	specific := map[string]bool{}
	for _, f := range in {
		if f.Kind == "statements_setup" && f.Database != "" {
			specific[f.Namespace+"/"+f.Cluster+"/"+f.Pod] = true
		}
	}
	out := make([]dto.FindingView, 0, len(in))
	for _, f := range in {
		if f.Kind == "statements_setup" && f.Database == "" && specific[f.Namespace+"/"+f.Cluster+"/"+f.Pod] {
			continue
		}
		out = append(out, f)
	}
	return out
}

// Sort keys this route accepts and no existing file declares: the six FindingView
// json tags the other three files do not already name. SortAction is tags.go's
// ("action"), SortNamespace and SortPGMajor are clusters.go's, and SortCluster
// and SortDatabase are queries.go's — the rule databases.go and tags.go both
// state for their own sets, and the reason it matters here is that a second const
// with the same value in the same package is a second answer to what
// `?sort=action` means.
const (
	SortPod          = "pod"
	SortInstanceRole = "instanceRole"
	SortKind         = "kind"
	SortSeverity     = "severity"
	SortSummary      = "summary"
	SortEvidence     = "evidence"
)

// FindingsEnvelope is the response body of GET /api/v1/insights/findings: an
// alias over R8.4's one generic, named for the reason TagsEnvelope and
// DatabasesEnvelope are one — the name exists so the document has something to
// `$ref`, and an alias creates no second envelope for two names to disagree about.
// api/openapi.yaml's `FindingsEnvelope` schema names this type in its `Go:` field,
// which is the check that the route's body and the document's schema are one
// contract (R16.8) rather than two spellings.
type FindingsEnvelope = dto.Envelope[dto.FindingView]

// findingsListQuerySpec is this route's R8.4 vocabulary, handed to the shared
// parser. It is all ten of FindingView's json tags — the eight identity and
// descriptive strings plus `database`, which only R3.16's setup findings carry —
// which is exhaustive the way tags.go's set is and for the same reason: the set
// is then countable, and a key the parser accepts while the sort-key switch below
// has no case for it does not error, it silently sorts on the identity alone.
var findingsListQuerySpec = QuerySpec{
	Sorts: []string{
		SortNamespace, SortCluster, SortPod, SortInstanceRole, SortKind,
		SortSeverity, SortSummary, SortEvidence, SortAction, SortDatabase,
	},
	// Neither default the rollup routes use is expressible here. `loadByTotalTime`
	// does not exist on a finding — FindingView carries no LoadColumns, because a
	// finding is a measurement phrased for an operator and not a rollup — and
	// `severity` carries one band today, the one dto/findings.go names ("The
	// collectors do not invent a second band"), so it orders nothing. What remains
	// is the axis the row's own documentation lists first: R5.11, R5.12 and R3.16
	// each own one kind, and `kind` ascending reads the list as those three groups.
	// The direction is the spec's default rather than a ruling: no requirement
	// states an order, so the default is the one that costs nothing to change.
	Default:     SortKind,
	DefaultDesc: false,
}

// FindingsQuery is the parsed query string of GET /api/v1/insights/findings:
// R8.4's parameter set plus R8.10's cursor, an alias of ListQuery for the reason
// QueryListQuery and DatabasesQuery are one — R8.4 states the parameter set once,
// and a per-route struct would be a second copy of it.
type FindingsQuery = ListQuery

// parseFindingsQuery validates this route's parameters through the shared parser.
func parseFindingsQuery(q url.Values) (FindingsQuery, error) {
	return parseListQuery(q, findingsListQuerySpec)
}

// findingIdentity is a row's unique key. The other routes compose theirs from
// fields the resource keys on — a cluster by (namespace, cluster, name), a query
// by (namespace, cluster, fingerprint) — and FindingView has no such field: one
// pod yields a sequence finding per sequence and an xmin finding per holder, so
// (namespace, cluster, pod, kind, database) is not unique. The row's own summary
// is what distinguishes them, and it is in the key: summary names what was
// measured, including the sequence or holder id, so two rows sharing it are the
// same finding and swapping them between pages is invisible to the client.
func findingIdentity(v dto.FindingView) string {
	return strings.Join([]string{
		v.Namespace, v.Cluster, v.Pod, v.Kind, v.Database, v.Summary,
	}, "/")
}

// findingSortKey returns the string a row sorts on for one key, with the identity
// appended as the tiebreaker — the queries.go and clusters.go pattern, and for the
// reason they state: without it two rows with equal sort values let sort.Slice's
// unstable ordering swap them between consecutive pages.
func findingSortKey(v dto.FindingView, key string) string {
	primary := v.Namespace
	switch key {
	case SortCluster:
		primary = v.Cluster
	case SortPod:
		primary = v.Pod
	case SortInstanceRole:
		primary = v.InstanceRole
	case SortKind:
		primary = v.Kind
	case SortSeverity:
		primary = v.Severity
	case SortSummary:
		primary = v.Summary
	case SortEvidence:
		primary = v.Evidence
	case SortAction:
		primary = v.Action
	case SortDatabase:
		primary = v.Database
	}
	return primary + "|" + findingIdentity(v)
}

// sortFindings orders rows by one key and direction — the named instantiation of
// the shared sortRowsBy.
func sortFindings(rows []dto.FindingView, key string, desc bool) {
	sortRowsBy(rows, findingSortKey, key, desc)
}

// pageFindings pages a set of rows into R8.4's envelope. pageRows sorts, cuts at
// the cursor, cuts at the limit and mints `nextCursor`, so the `meta` the handler
// returns is the one every other list route's is — which is the half PR #9's
// handler was missing while its envelope already advertised the fields.
func pageFindings(rows []dto.FindingView, q FindingsQuery, now time.Time) FindingsEnvelope {
	return pageRows(rows, q, findingSortKey, dto.Meta{GeneratedAt: now})
}

// handleFindings is R8.2's findings route, in the order every list route uses:
// parameters, readiness, rows, page. A malformed request is malformed whether or
// not the collector has read anything, so the 400 is checked before the 503 —
// answering NotReady to `?limit=abc` tells the client to retry something that
// will never succeed.
//
// `db`, `from` and `to` are validated by the parse and then ignored, which is the
// /clusters precedent the components' own descriptions carry: a finding names a
// database only when the statements collector classified one (R3.16) — sequence
// and xmin findings have no database — and no finding carries a timestamp.
func (s *Server) handleFindings(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if err := rejectUnknownParams(q); err != nil {
		writeErrorBody(w, http.StatusBadRequest, dto.NewError(dto.ErrInvalidRequest, err.Error()))
		return
	}
	parsed, err := parseFindingsQuery(q)
	if err != nil {
		writeErrorBody(w, http.StatusBadRequest, dto.NewError(dto.ErrInvalidRequest, err.Error()))
		return
	}
	if !s.readiness.Ready() {
		writeErrorBody(w, http.StatusServiceUnavailable,
			dto.NewError(dto.ErrNotReady, "discovery has not completed its first sync"))
		return
	}
	// The source returns every row in scope, not a page: `meta.total` is R8.4's
	// pre-cut match count (D18), and a source that honoured `q.Limit` would be
	// wrong in a way the compiler cannot catch and the shared pager can.
	var rows []dto.FindingView
	if s.cfg.Findings != nil {
		rows = s.cfg.Findings(parsed.Namespace, parsed.Cluster)
	}
	env := pageFindings(rows, parsed, time.Now().UTC())
	s.logDebug("findings served",
		"route", FindingsPath,
		"namespace", parsed.Namespace,
		"cluster", parsed.Cluster,
		"sort", parsed.Sort,
		"rows", len(env.Data),
		"total", env.Meta.Total,
	)
	writeJSON(w, http.StatusOK, env)
}

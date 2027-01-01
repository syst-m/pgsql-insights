// statements.go is §3.3's statement collector: R3.1's pg_stat_statements feed.
//
// §3.3:196's row is `| statement | 60 s | S2 pg_stat_statements | The Query
// Insights feed; gated on extension presence (R3.1) |`, and the file is the
// implementation of that row. It has two products and the split is R9.1's:
//
//   - the metrics plane — Collect returns the R9.5 per-query family for the
//     top-N rows, which is what /metrics serves and what R9.5b's label rule
//     governs;
//   - the API plane — CollectStatements returns the rows themselves, which is
//     what the store persists and what R3.2's acceptance test compares against a
//     manual `SELECT … FROM pg_stat_statements ORDER BY total_exec_time DESC
//     LIMIT 50`.
//
// Collect runs one round through CollectStatements and derives its samples from
// the rows that round returned, so every metric value traces to a row and every
// row traces to the SQL — the same property activity.go states for its own
// split, and the reason the two methods exist rather than one.
//
// The row types live here and not in internal/store for a dependency reason.
// store/sink.go imports collector, so collector cannot import store, and the
// collector has to name the type it produces. StatementRow and Snapshot were
// authored in store (store/statements.go was their first consumer) and moved
// here with store's declarations kept as aliases — the repo's existing answer to
// "a type belongs to another package but the local name has consumers", used at
// internal/api/series.go:96-109 for the dto types, where an alias "creates no
// second type, so every existing spelling keeps compiling and keeps naming one
// definition". store.StatementRow, store.Snapshot and store.QuerySource now name
// these three; nothing in store changed a call site.
//
// Two framework answers from A1 are baked into the shape and are worth naming
// because both were open questions when this file was scoped:
//
//   - The database a round came from is a *column*, not a config field.
//     SQLOpener.Begin takes a Target, which is per-pod, and a pod hosts N
//     databases, so the target cannot carry the axis — which is why
//     store.QuerySource exists at all. `pg_catalog.current_database()` as an
//     Extra puts it on every row instead, so a round's rows name their own
//     database and the collector needs no per-database configuration to group
//     them. A1's `Database` field shipped in `6e88618` and the round loop fans
//     out to N databases per round, and the file did not change: each of the N
//     transactions returns rows that name the database they came from, and the
//     fan-out shows up as N snapshots and N round-trips, not as a new parameter.
//   - The typed entry point. activity.go shipped the pattern — `Collect` is a
//     four-line adapter over `CollectSessions` — and CollectStatements is the
//     same adapter with the rows typed as the store's rows, which is what closes
//     the "who calls store.PutSnapshot" question: the cmd/pgsi round loop does,
//     and it needs nothing but the value this method returns to call it.
package collector

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/syst-m/pgsql-insights/internal/api/dto"
	"github.com/syst-m/pgsql-insights/internal/collector/pgversion"
	"github.com/syst-m/pgsql-insights/internal/query"
)

// CollectorStatement is §3.3:196's collector name. Singular, as the table spells
// it, even though the view is plural: the name identifies the collector, and the
// registry, the sink's `collector` column and R2.1's Descriptor all take the
// table's spelling.
const CollectorStatement = "statement"

// StatementInterval is §3.3:196's interval: 60 s.
const StatementInterval = 60 * time.Second

// statementsViewGroup is R2.7's group name for this collector's SQL.
//
// The group is per-database, and this is one of two places where a collector's
// view group is not also its whole round — the other is the settings
// collector's `extensions` group (`6e88618`, S119). R2.7's rule is one
// read-only transaction per *view group*, not per round, so a pod hosting N
// databases is N transactions and N entries in Result.RoundTrips, the number
// R13.1's "<40 SQL round-trips per cluster" is measured from.
const statementsViewGroup = "statements"

// statementViews is the view set this collector reads, and it is the set that
// decides which majors the collector applies to.
//
// AppliesToViews is the all-views rule (R2.7's applicability is conjunctive: a
// collector applies to a major only if every view it reads has a column set
// there), and pg_stat_statements_info exists on PG 14–18 only —
// pgversion.StatStatementsInfoPG14to18 is the only column set it has, at
// matrix.go:551. So the collector applies to PG 14–18 and not to PG 13.
//
// That is not a reduction of R13.9's PG 15–18 range: PG 13 is outside it. It is
// also not a loss of R3.3's PG 13 behaviour, which is implemented in the store —
// store.Snapshot.StatsReset's doc is the normative statement that a zero means
// "no epoch available" and selects the per-row decrease-detection fallback, and
// that is exactly what a PG 13 deployment gets from a collector that never reads
// the info view. The alternative, reading pg_stat_statements alone on PG 13,
// would give the collector a second column set to maintain for a major R13.9
// excludes.
var statementViews = []pgversion.View{
	pgversion.ViewStatStatements,
	pgversion.ViewStatStatementsInfo,
}

// extensionSchemaQuery resolves the schema pg_stat_statements is installed in,
// and it is the query R2.5's 2026-12-27 ruling turns on (S471).
//
// `pg_stat_statements` is an extension, not a schema: CREATE EXTENSION puts its
// views in whichever schema was current at the time, and
// `pg_extension.extrelocatable` is `t`, so the operator picks. The join is for
// `n.nspname` rather than the `extnamespace` OID the settings collector's
// projection already selects (pgversion/matrix_data.go:121) — an OID is not a
// schema name and cannot be spelled into a FROM — and `extnamespace` is not read
// directly because the settings collector drops it at settings.go:637, which is
// where this ruling found it.
//
// It is written here rather than built with Project because the matrix models one
// relation per view and this reads two, and it is not a matrix projection: the
// shape ValidateProjection checks a projection for does not apply to a query no
// projection produced. Every reference in it is schema-qualified by hand for the
// same reason R2.5 asks of an Extra, and both are pg_catalog's.
var extensionSchemaQuery = "SELECT n.nspname FROM pg_catalog.pg_extension AS e " +
	"JOIN pg_catalog.pg_namespace AS n ON n.oid = e.extnamespace " +
	"WHERE e.extname = " + quoteSQLLiteral(PGStatStatements)

// statementsWhere is R2.8's exclusion, applied at query level.
//
// R2.8: "Exclude our own sessions from every count we report, by setting
// application_name=pgsi-collector and filtering it out of
// pg_stat_activity-derived metrics (the postgres_exporter
// --collector.stat_statements.exclude_users pattern, applied by us at query
// level)." 1b11199:IMPLEMENTATION.md:763 assigns the pg_stat_statements half of that to
// this file: "the same for the `pg_stat_statements` `exclude_users` pattern the
// requirement cites as the model".
//
// The pattern's mechanism is a *user* filter, and a user filter is wrong here for
// a reason worth writing down: conn.go's credential precedence tries the
// `<cluster>-app` secret first, so on a zero-config cluster this collector
// connects as the application's own role — and filtering `userid = current_user`
// out of pg_stat_statements would then delete the application's entire workload,
// which is the population R3.2's top-N exists to rank. The requirement's other
// half is the answer: our sessions are identifiable by the SQL they run, because
// R2.5 guarantees every query this codebase issues is schema-qualified and
// Project builds them in one place. So the filter is on the statement text, and
// it matches the shape our own query builder produces rather than a role name.
//
// The `_` is escaped because in LIKE it is a single-character wildcard: an
// unescaped `pg_catalog` pattern would also match `pgXcatalog`. ValidateProjection
// accepts it because unqualifiedCall only inspects `(` characters and this clause
// has none.
//
// The second pattern's schema is a *parameter* now, and that is S471's second
// consequence. R2.8's completeness argument rests on R2.5's: the patterns cover
// every query this codebase issues from a view, which held while the FROM schema
// was a literal the same package spelled. Once the schema is resolved per round,
// a literal `pg_stat_statements.` pattern excludes a query this collector never
// issues and stops excluding the ones it does — the filter would silently stop
// working on exactly the clusters the fix makes work. The three LIKE
// metacharacters (`\`, `%`, `_`) are escaped in whatever the operator named the
// schema, since a schema called `my_app` would otherwise match `myXapp` and
// `myapp`.
//
// The filter is on the pg_stat_statements spec only. The info view has no `query`
// column, so a WHERE naming it would be invalid SQL there.
//
// **The extension pattern must match on the source alias, not on the bare view
// name** (A3's 2026-12-31 ruling on this row, S482/S485). Two defects and one
// refusal, and they are not the same kind of thing:
//
//   - The pattern was `SELECT%FROM <schema>.pg\_stat\_statements.%` — a literal
//     dot after the view name — while Project builds `SELECT … FROM <schema>.<view>
//     WHERE …` and puts no dot there (sql.go's Project appends ` WHERE` directly
//     after the FROM). **The collector's own projection query did not match its own
//     exclusion.** Measured on the reference cluster, which is what made this worth
//     a row rather than a code comment: the top stored row for `open-webui-pg` was
//     the collector's own projection at loadByTotalTime 62.14, and of 24 stored rows
//     every one was pgsi's own session. On that cluster the exclusion excluded
//     nothing and the product's headline page ranked the monitor as the database's
//     top query.
//   - The fix is not the widening the pattern invites (`…pg\_stat\_statements%`),
//     which also excludes a legitimate application query that reads the view — and
//     this cluster's application *does*: `open-webui` is the query whose table
//     `chat_message` names. R2.8's rule is that *our* sessions are excluded, not
//     that monitoring queries are. The marker that separates them already exists:
//     Project appends `now() AS pgsi_source_now` to every query it builds
//     (SourceNowColumn), an alias no application produces and which the live rows
//     carry. So the pattern requires the alias, and the view name stays as a belt:
//     `SELECT%pgsi\_source\_now%FROM <schema>.<view>%`.
//   - **The alias comes before the FROM, not after it**, and getting that backwards
//     is the second half of the same defect. Project assembles
//     `SELECT <cols>, <extras>, now() AS pgsi_source_now FROM <schema>.<view>
//     [WHERE …]` — the source column is the last item in the select list, so it
//     sits immediately left of the keyword. A pattern written as
//     `…<view>%pgsi\_source\_now` — the view first, the alias after — matches
//     nothing, which is the identical failure to the missing dot one revision
//     earlier: an exclusion that reads right and excludes nothing. The order in the
//     pattern is the order Project emits, and TestStatementsR28ExcludesOurOwnProjectionNotTheApplicationsReadOfTheView
//     matches the shipped pattern against a real projection rather than against a
//     hand-written sentence, so the ordering cannot drift back.
//   - **The first pattern is left alone and recorded as over-excluding.**
//     `SELECT%FROM pg\_catalog.%` excludes an application query that reads
//     pg_catalog as though it were ours — R2.8 read in the other direction, and a
//     real one: `SELECT%FROM pg\_catalog.%pgsi\_source\_now` would not fix it
//     either, because an application has no reason to alias the column that way.
//     Narrowing it needs a rule R2.8 does not state, so it is flagged rather than
//     taken here.
//
// LIKE's wildcards are greedy but the pattern has to match the whole string, so the
// trailing `%` is what lets a projection's own WHERE clause (which carries this very
// pattern's text as a string literal) still match.
func statementsWhere(extSchema string) string {
	return `query NOT LIKE 'SELECT%FROM pg\_catalog.%' ` +
		`AND query NOT LIKE 'SELECT%` + likeEscapePattern(SourceNowColumn) +
		`%FROM ` + likeEscapePattern(extSchema) +
		`.` + likeEscapePattern(PGStatStatements) + `%'`
}

// statStatementsScope is R3.10's ruling (iii) as SQL: the read is scoped to the
// database this connection opened on.
//
// It is a constant because two places need the identical string and a divergence
// between them is a scope that silently stops scoping — specFor builds the query
// with it, and the test fixture's server model recognises a scoped read by it.
//
// The right-hand side is `pg_catalog.current_database()` and not a database name,
// and that is deliberate rather than a shortcut: the fan-out opens a connection to
// the database it is reading, so the connection's database *is* the scope. That
// makes the scope and the `datname` Extra one answer instead of two that have to
// agree, which is what R3.2's S484 mislabelling was — every cross-database row
// reporting the connection's database, all 30 API rows on the reference cluster
// reading `postgres`.
//
// **It is a subquery against pg_database and not
// `pg_catalog.pg_database_oid(name)`, because the latter does not exist.** That is
// a measurement, not a preference: `pg_database_oid` is an internal backend
// function and not SQL-callable, and on the reference cluster's PG 16.15
// `select oid::regprocedure from pg_proc where proname ilike 'pg_database%'`
// returns exactly three functions — pg_database_size(oid), pg_database_size(name)
// and pg_database_collation_actual_version(oid). Asking for the fourth produced
// `ERROR: function pg_catalog.pg_database_oid(unknown) does not exist (SQLSTATE
// 42883)` — which is the error this collector was about to ship. A future revision
// that reaches for the name should read this paragraph before debugging it.
//
// The subquery stays inside QuerySpec.Where's contract: the field is a clause
// appended to one FROM, so a *joined* second relation would make it a query rather
// than a filter, while a scalar subquery remains a predicate.
//
// A database the catalogue does not hold makes the subquery return no rows, which
// makes the comparison yield no rows — the honest answer, and not an error.
const statStatementsScope = "dbid = (SELECT oid FROM pg_catalog.pg_database " +
	"WHERE datname = pg_catalog.current_database())"

// likeEscapePattern escapes s for embedding in a LIKE pattern, which Postgres
// reads with a backslash escape character by default. The escape character itself
// goes first, or the backslash this function adds to a `%` would be escaped in
// turn.
func likeEscapePattern(s string) string {
	var b strings.Builder
	b.Grow(len(s) + 4)
	for _, r := range s {
		switch r {
		case '\\', '%', '_':
			b.WriteRune('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}

// statementSpecs gives each view its Extras. The WHERE is not here: it names the
// resolved schema, so statementsWhere builds it per round in specFor.
//
// The datname Extra on both is the "the database is a column" decision from the
// header: it is what lets CollectStatements group one round's rows into one
// snapshot per database, and it is what store.validateSnapshot requires (its
// fourth case rejects a snapshot whose source has no datname).
//
// The usename Extra on pg_stat_statements is how store.StatementRow's Usename
// doc gets satisfied — "the view has `userid` (an OID) on every major and never
// the name, so the collector resolves it through pg_authid and hands the store
// the name; empty means unresolved". pg_get_userbyid is the function that reads
// pg_authid, and Extra is the framework's answer to a value a column list cannot
// express (sql.go's Extra doc names R5.2's pg_database_size as the precedent).
// It is schema-qualified per R2.5, which is what ValidateProjection checks.
var statementSpecs = map[pgversion.View]QuerySpec{
	pgversion.ViewStatStatements: {
		Extras: []Extra{
			{Expr: "pg_catalog.pg_get_userbyid(userid)", Alias: "usename"},
			{Expr: "pg_catalog.current_database()", Alias: "datname"},
		},
	},
	pgversion.ViewStatStatementsInfo: {
		Extras: []Extra{
			{Expr: "pg_catalog.current_database()", Alias: "datname"},
		},
	},
}

// The top-N window, from R9.5: "for the **top-N only**: default **N=50 per
// cluster** (see §5 — `metrics.topN` is per cluster, not per database), range
// 0–1000. N=0 disables the family. This mirrors postgres_exporter's
// --collector.stat_statements.limit (default 100) as the cardinality lever."
const (
	// DefaultTopN is R9.5's default.
	DefaultTopN = 50
	// MaxTopN is the top of R9.5's range.
	MaxTopN = 1000
)

// ValidTopN reports whether n is inside R9.5's 0–1000 range.
//
// It is exported for the same stated reason query.ValidLength is: the range is a
// configuration rule, and the flag/config layer that reads `metrics.topN` needs
// to reject 1001 without the library refusing to normalise. The collector itself
// accepts any n >= 0 — WithTopN clamps rather than erroring — because a collector
// that returns an error for a number the constructor already accepted is two
// places with two opinions.
func ValidTopN(n int) bool { return n >= 0 && n <= MaxTopN }

// StatementRow is one pg_stat_statements row as the collector read it.
//
// The field set is the view's projection (collector/pgversion's
// StatStatementsPG15to16 and friends) minus the columns no DTO renders
// (local_blks_*, temp_blks_*, wal_*, jit_*, the plan-time columns) plus the two
// the store derives. What the view does *not* have, the collector does not
// claim: there is no lock_time column on any major, which is R3.2's "no per-query
// source" and why query_rollup stores -1 rather than a number (see the store's
// rollupTable).
//
// It moved here from store/statements.go so the collector can name its own
// output; store.StatementRow is now an alias for this type and the doc moved with
// it rather than being rewritten in two places.
type StatementRow struct {
	// QueryID is PostgreSQL's queryid, as a string. The view has a bigint and
	// dto.QueryView.QueryID is a string for the reason stated there — a JSON
	// number past 2^53 is an id JavaScript rounds, so "the UI would display an
	// id the API never sent". Storing the collector's decimal spelling is what
	// keeps the store's answer and the API's answer the same string.
	QueryID string

	// SQL is the raw statement text (the view's `query` column). The store
	// normalizes it in PutSnapshot, and that is the store's only normalization
	// site: R3.5's rules and R3.6's length cap applied in one place is what keeps
	// the fingerprint the API serves identical to the one the collector stored.
	//
	// The collector also needs the fingerprint, because R9.5b makes it the
	// per-query family's identifier label. It gets it from the same pure function
	// with the same Options the store uses (query.Normalize with the collector's
	// normalizer fields, defaulting to query.DefaultQueryStringLength), so the
	// metric's label and the API's fingerprint are one function's output on one
	// string rather than two rules that happen to agree. A deployment that sets a
	// non-default length has to pass it to both — WithNormalizer is the
	// collector's half of that.
	SQL string

	// Usename is the role the statement ran as. The view has `userid` (an OID)
	// on every major and never the name, so the collector resolves it through
	// pg_authid and hands the store the name; empty means unresolved, which the
	// DTOs omit rather than rendering blank.
	Usename string

	Calls            int64
	TotalExecTimeMs  float64
	RowsReturned     float64
	SharedBlocksHit  float64
	SharedBlocksRead float64

	// BlockReadMs and BlockWriteMs are the per-major IO pair the collector
	// picked: blk_read_time/blk_write_time on PG 15–16,
	// shared_blk_read_time/shared_blk_write_time on PG 17+ (R3.2's derivation,
	// quoted at dto.LoadColumns). The store sums them into io_wait_ms and
	// subtracts that sum from TotalExecTimeMs for cpu_ms, so R3.2's two derived
	// columns are derived once instead of in every read path — which is the only
	// way a PG16 row and a PG17 row end up with comparable numbers.
	//
	// The collector picks the pair by preferring the PG 17+ spelling and falling
	// back to the PG 15–16 one, because succession.go already declares the two
	// spellings one value and MetricName gives them one family name; a row that
	// has both (there is no such major) reads the preferred one.
	BlockReadMs  float64
	BlockWriteMs float64

	// Min, Max and Stddev complete dto.LatencyView's four named stats; Mean is
	// derived from Total/Calls and is not stored. StddevExecTimeMs is a pointer
	// because the view reports NULL stddev when the row has no sample, and the
	// store must tell "no sample" (stored as -1) from "0" — the same
	// not-available-vs-zero distinction as rollupTable's lock_wait_ms sentinel.
	MinExecTimeMs    float64
	MaxExecTimeMs    float64
	StddevExecTimeMs *float64

	// Plan is R3.10's captured plan for this statement, nil when this round
	// captured none. R3.10's sampling is bounded, so most rounds capture none for
	// most queries and nil is the common case, not the error case.
	//
	// A plan is not a column of pg_stat_statements, so the collector leaves it nil
	// unless a PlanSampler is configured (plans.go). The field is on this type
	// because the store's row and the collector's row are one type, and a type
	// that exists twice is a second copy of a contract this repo refuses.
	Plan *dto.PlanSampleView
}

// QuerySource is the (instance, database) a snapshot came from.
//
// It embeds Target — namespace, cluster, pod, role, address, source, pg major —
// because that is R9.3's instance identity and the store must key on the same
// triple the scheduler and the sink key on (A1's sink.go: "no two distinct
// triples can produce the same key"). Datname is the addition the target cannot
// carry: pg_stat_statements is per-database, so one pod yields one snapshot per
// database it hosts, and R9.4's row identity names the database.
type QuerySource struct {
	Target
	Datname string
}

// Snapshot is one collector round's rows for one source.
//
// Every field is something the collector knows: Source is the Target the round ran
// against plus the datname the rows carry, CapturedAt is the row's
// pgsi_source_now (R13.11's instance clock, which Project appends to every
// query), IngestedAt is SQLConfig.Now, StatsReset is the info view's value for
// that database, and Rows are the rows.
//
// That last pairing is the reason the type is here rather than being assembled by
// the caller. store.Snapshot's StatsReset is R3.3's counter epoch —
// "every rate is current − previous snapshot, with the snapshot's
// pg_stat_statements_info.stats_reset (PG14+) checked — a reset must reset the
// baseline rather than produce a negative or wrapped rate. On PG13, which has no
// stats_reset in the info view, fall back to detecting counter decreases per
// row." Zero means "no epoch available", which selects that fallback rather than
// disabling reset detection. A collector that returned rows without the epoch
// would leave its caller with no way to tell "no epoch" from "we did not look",
// which is the difference between two different behaviours of the same rule.
type Snapshot struct {
	Source     QuerySource
	CapturedAt time.Time
	IngestedAt time.Time

	// StatsReset is pg_stat_statements_info.stats_reset (PG14+; the view has no
	// row on PG13). See the type doc for what R3.3 does with it.
	StatsReset time.Time

	Rows []StatementRow
}

// StatementsCollector is §3.3's statement collector. Its product is two things
// at once: the R9.5 metric family and the R3.2 rows. The Collector interface
// can only return the first, so CollectStatements returns both and Collect
// adapts one to the other, which is activity.go's shape for the same stated
// reason.
type StatementsCollector struct {
	opener      SQLOpener
	cfg         SQLConfig
	desc        Descriptor
	norm        query.Options
	topN        int
	excludeRole string
	plans       *PlanSampler
	snapsink    SnapshotSink
}

// SnapshotSink is where a statements round's typed rows go — the write half of
// R3.7's producer contract, and the seam A3's S462 filed as missing: the
// statement-to-store pipeline was unwired end to end, PutSnapshot had no
// non-test caller, and the Collector interface "has nowhere to put" the rows
// (Collect's own docblock said as much).
//
// It is a separate interface rather than a method on Sink for the reason
// ProbePublisher and EventPublisher's docblocks each give: Sink's contract is
// the sample set (Publish replaces what /metrics serves), and the rows are a
// different product of the same round with a different consumer. The SQLite
// store (internal/store's Store.PutSnapshots) is the production
// implementation; a collector with no sink set is the metrics-plane-only
// collector the interface always described, so nothing that runs today changes
// behavior by this type existing.
//
// The method takes the round's whole slice, not one snapshot, because that is
// the shape the store's batch rules need: CollectStatements fans out one
// Snapshot per database and R5.4's collapse counts distinct databases within
// one batch (A3's S460), so a per-snapshot hand-off would hand the guard a
// batch of one database every time.
type SnapshotSink interface {
	PutSnapshots(ctx context.Context, snaps []Snapshot) error
}

// NewStatementsCollector builds the collector on top of an opener (R2.7's
// transaction source) and a config (R2.7's timeout, R2.8's application name,
// R13.11's clock), with every unset field resolved by SQLConfig.withDefaults.
//
// The top-N window defaults to R9.5's 50 and the normalizer to query.Options{}
// (R3.6's default 1024-char cap); WithTopN and WithNormalizer change them.
func NewStatementsCollector(opener SQLOpener, cfg SQLConfig) *StatementsCollector {
	c := &StatementsCollector{
		opener: opener,
		cfg:    cfg.withDefaults(),
		norm:   query.Options{},
		topN:   DefaultTopN,
	}
	c.desc = Descriptor{
		Name:     CollectorStatement,
		Interval: StatementInterval,
		Source:   SourceSQL,
		// CostExpensive, which is the class collector.go names this collector for:
		// "a large result set, a multi-view group, or an interval short enough
		// that its per-round cost is paid four times a minute: the statements and
		// activity collectors." A pg_stat_statements round returns every
		// normalised statement in the database — thousands of rows, the largest
		// payload of the five §3.3 collectors — and R2.3's --disable-collector
		// "exists mostly so a production user can turn this class off", which is
		// the same lever R9.5's N exists for on the export side.
		Cost: CostExpensive,
		// AppliesTo is the all-views rule over statementViews; see that var's doc
		// for why it lands on PG 14–18.
		AppliesTo: AppliesToViews(statementViews...),
		// Timeout unset: R2.1's 10 s default, for the reason database.go and
		// settings.go give — the round timeout is a hang guard and R2.7's
		// statement_timeout is the tuning knob. It is also the right default here
		// for a reason the others do not have: the expensive class is the one a
		// raised statement_timeout would help, and that knob is SQLConfig's, not
		// the Descriptor's.
		ViewGroups: []string{statementsViewGroup},
	}
	return c
}

// Descriptor returns the R2.1 declaration built at construction.
func (c *StatementsCollector) Descriptor() Descriptor {
	return c.desc
}

// WithTopN sets the R9.5 window and returns the collector for chaining.
//
// It clamps rather than rejecting: n < 0 becomes 0 (R9.5's floor, which disables
// the family) and n > MaxTopN becomes MaxTopN (its ceiling). The exported
// ValidTopN is what a config layer uses to *reject* 1001; a constructor that
// silently accepted a number outside the documented range and a collector that
// exported 1001 series are both worse than a clamp the doc states.
func (c *StatementsCollector) WithTopN(n int) *StatementsCollector {
	switch {
	case n < 0:
		n = 0
	case n > MaxTopN:
		n = MaxTopN
	}
	c.topN = n
	return c
}

// WithNormalizer sets the query.Options the R9.5b fingerprint label is computed
// with, and returns the collector for chaining.
//
// The single reason this exists is the store's sentence: "the store normalizes it
// here, and this is the package's only normalization site: R3.5's rules and R3.6's
// length cap applied in one place is what keeps the fingerprint the API serves
// identical to the one the collector stored." The store reads
// store.Config.Normalizer; if a deployment sets R3.6's Enterprise-Plus 10 000 and
// the collector keeps the 1 024 default, the metric's fingerprint and the API's
// fingerprint are two hashes of one statement and the family no longer joins to
// the API, which is the entire content of R9.5b. Passing the same Options to both
// is what keeps that sentence true.
//
// A zero Options is the default, not a zero-length template: query.Normalize
// applies query.Options.withDefaults itself, so Options{} means R3.6's 1 024 and
// not "empty string".
func (c *StatementsCollector) WithNormalizer(opts query.Options) *StatementsCollector {
	c.norm = opts
	return c
}

// checkTarget is the half of the old projections() that a round can fail before
// it opens a transaction: a major to build from, and an applicability answer.
// The projection-building half moved after the extension-schema resolution
// (see projections), and the reason it stayed here is R13.1's budget — a target
// this collector cannot serve must not cost even the resolution query.
//
// The reason this collector is a file in package collector, rather than in a
// package of its own, is the framework's own location: Collector, Project, Tx and
// SQLConfig all live in sql.go, and the two subpackages that exist (pgversion,
// cnpgmetrics) hold data — the matrix and the registry — not collectors. R2.5's
// ruling exported ValidateProjection and retired the sentence that named its
// unexportedness as the constraint; sql.go:531-537 records that this function's
// stated justification had already gone stale once before (D20's S11), so the
// durable reason is written here rather than the one that expired.
func (c *StatementsCollector) checkTarget(tgt Target) error {
	if tgt.PGMajor <= 0 {
		return fmt.Errorf("collector %s: target %s has no PostgreSQL major, so R2.4 has no column set to build SQL from",
			CollectorStatement, tgt.Key())
	}
	if !c.desc.Applies(tgt.PGMajor) {
		names := make([]string, 0, len(statementViews))
		for _, v := range statementViews {
			names = append(names, string(v))
		}
		return fmt.Errorf("collector %s: not applicable on PostgreSQL %d (one of [%s] has no column set there)",
			CollectorStatement, tgt.PGMajor, strings.Join(names, " "))
	}
	return nil
}

// projections builds one viewProjection per view, from the schema the round
// resolved rather than from the view alone.
//
// It runs *after* the transaction opens and the extension's schema is read, which
// is the ordering S471's fix needs: the FROM cannot be built until the catalogue
// has said which schema the extension is in, and the catalogue read has to be in
// the same transaction as the queries it qualifies (R2.7's rule, and the reason
// the answer cannot be carried over from the settings collector's round — that is
// a different transaction, possibly a different database, and possibly a different
// minute). checkTarget is the half that still runs before Begin, so a target with
// no major or no applicability costs zero round-trips.
//
// cfg travels in because the round fans out per database (R3.10's ruling (iii)) and
// the projection is no longer a function of the view alone: the dbid filter is built
// from cfg.Database, so one collector with two databases in its fan-out has two
// different pg_stat_statements queries. Building the projections inside the
// per-database transaction is what makes them match the transaction they run in, and
// settings.go's runTx refuses the pairing when the two disagree for the same reason.
func (c *StatementsCollector) projections(tgt Target, cfg SQLConfig, extSchema string) ([]viewProjection, error) {
	out := make([]viewProjection, 0, len(statementViews))
	for _, v := range statementViews {
		p, ok := Project(v, tgt.PGMajor, c.specFor(v, cfg, extSchema))
		if !ok {
			return nil, fmt.Errorf("collector %s: no projection for %s on PostgreSQL %d", CollectorStatement, v, tgt.PGMajor)
		}
		if err := ValidateProjection(p); err != nil {
			return nil, err
		}
		out = append(out, viewProjection{view: v, Projection: p})
	}
	return out, nil
}

// extensionSchema resolves the schema pg_stat_statements is installed in, inside
// the transaction the round is already open in, and reports whether the
// extension is there at all.
//
// found=false is R3.16's not_installed and is not an error: the extension may
// lawfully be absent from one database of a cluster, and the settings collector's
// probe reports the same fact per database. schema is what R2.5's qualification
// rule is applied with, and the two views' FROM clauses are built from it.
//
// The cost is one round-trip added to every round, and it is worth naming:
// R13.1's budget is measured from Result.RoundTrips, and the resolution
// cannot be folded into either view query — a FROM clause is static SQL, so the
// schema has to be known before the query that uses it is written. The
// alternative is a guess, which is the defect.
func (c *StatementsCollector) extensionSchema(ctx context.Context, tx Tx) (schema string, found bool, err error) {
	rows, err := tx.Query(ctx, extensionSchemaQuery)
	if err != nil {
		return "", false, fmt.Errorf("collector %s: resolve %s schema: %w", CollectorStatement, PGStatStatements, err)
	}
	for _, r := range rows {
		if n, ok := r.Get("nspname"); ok && n != "" {
			return n, true, nil
		}
	}
	return "", false, nil
}

// Collect is the Collector interface method: the metrics half of R9.1's split.
//
// It runs the round through CollectStatements and renders the R9.5 family from
// the rows that round returned, so a metric value is always derivable from a row
// the API can also show. The rows themselves are what the store wants and the
// interface has nowhere to put them, which is why the typed method returns them
// and a collector with a SnapshotSink attached (WithSnapshotSink) hands them to
// that sink from here — the seam A3's S462 filed as missing.
func (c *StatementsCollector) Collect(ctx context.Context, tgt Target) (Result, error) {
	snaps, res, err := c.CollectStatements(ctx, tgt)
	if err != nil {
		return res, err
	}
	// The store's write half, before the samples are assembled. A sink failure
	// fails the round: R2.2's last-good rule is the scheduler not publishing a
	// failed round's samples, and publishing the metrics while dropping the
	// rows would leave /metrics and the store describing two different minutes
	// — the divergence R3.14's week-over-week answer is read against. An empty
	// snapshot set is not a failure and not a call: a round that collected
	// nothing has nothing to hand the store, and the setup-gap path above
	// (no snapshots, one sample) returns before here.
	if c.snapsink != nil && len(snaps) > 0 {
		if err := c.snapsink.PutSnapshots(ctx, snaps); err != nil {
			return Result{}, fmt.Errorf("collector %s: snapshot sink: %w", CollectorStatement, err)
		}
	}
	res.Samples = append(res.Samples, c.samplesFor(snaps)...)
	return res, nil
}

// CollectStatements runs one round and returns one Snapshot per connectable
// database, plus the round's accounting.
//
// **The round fans out per database** (A3's R3.10 ruling (iii), 2026-12-31), and
// this is the shape the file's header said it was already written for: "when the
// round loop fans out (A1's SQLConfig.Database), each transaction's rows name
// their own database through the datname Extra and the slice grows without this
// signature changing." The reason the fan-out is here and not in the caller is the
// one settings.go's extension probe gives for the same loop: `EXPLAIN` cannot
// resolve a relation in another database, so a plan for database D can only be
// captured on a connection to D, and no scoping rule substitutes for that.
//
// Three things the fan-out has to get right, and each one is a defect it fixes:
//
//   - **The enumeration.** `pg_database` is read once, in the configured database's
//     own transaction, filtered on the credential's CONNECT privilege and
//     `datallowconn` — settings.go's `probedDatabases`, reused verbatim rather than
//     re-derived, because the two rules have to agree or a database can be probed by
//     one collector and invisible to the other. That transaction *is* the
//     configured database's, so it costs no connection and no extra trip beyond the
//     enumeration query itself.
//   - **The `dbid` filter.** Without it, N transactions each return the whole
//     cluster's rows and every snapshot holds a copy of the cluster's workload
//     labelled with its own connection's database. specFor carries the filter.
//   - **The `datname`.** With the filter, `pg_catalog.current_database()` is
//     correct by construction and the Extra stays as it is (R3.2's S484).
//
// The error paths return the round-trips issued so far *and* the snapshots and
// setup samples the databases that did answer produced, because the Collector
// contract requires RoundTrips and settings.go's runTx already established that a
// partial round's work is returned intact rather than discarded: the scheduler
// publishes nothing on a failed round (R2.2's last-good rule), so handing the work
// back costs nothing, and a caller that logs the result has something to log.
//
// The fan-out is also what makes R3.16's setup answer per database rather than per
// round: a cluster where the extension is in `postgres` and not in `open-webui` now
// reports both facts, where before one transaction answered for the whole cluster.
func (c *StatementsCollector) CollectStatements(ctx context.Context, tgt Target) ([]Snapshot, Result, error) {
	if err := c.checkTarget(tgt); err != nil {
		// Zero is correct: nothing was issued, and the guard is what tells us
		// there is nothing to issue.
		return nil, Result{}, err
	}

	var (
		snaps   []Snapshot
		trips   int
		setup   []Sample
		seenSet = make(map[string]bool)
	)
	// addSetup dedupes the R3.16 setup samples across the fan-out. The key is
	// (metric, state, datname) — the sample's whole identity — so two databases
	// cannot collapse into one answer and one database cannot report twice, which is
	// the same duplicate-series argument R9.2's prefix exists for.
	addSetup := func(s Sample) {
		key := s.Metric + "|" + s.Labels["state"] + "|" + s.Labels["datname"]
		if seenSet[key] {
			return
		}
		seenSet[key] = true
		setup = append(setup, s)
	}

	absorb := func(r dbRound) {
		trips += r.trips
		snaps = append(snaps, r.snapshots...)
		for _, s := range r.setup {
			addSetup(s)
		}
	}

	// R3.10's bound is per *cluster* — "default 5 plans/minute/cluster" — so the
	// fan-out spends one budget across every database rather than giving each
	// database its own. Without this the bound is 5×N plans a minute, which is also
	// the number that decides whether the round fits R13.1's <40 round-trips: a
	// parameterised capture costs three queries, so 5×3+1 per database is 16 and a
	// three-database cluster would spend 48 on plans alone.
	planBudget := c.plans.PerRound()

	root := c.collectDatabase(ctx, tgt, c.cfg, true, &planBudget)
	absorb(root)
	if root.err != nil {
		return snaps, Result{RoundTrips: trips, Samples: setup}, root.err
	}

	// Every remaining connectable database gets its own transaction and its own
	// snapshot. The configured one is skipped because the round above already ran
	// there — the same skip and the same reason settings.go's extension loop gives.
	for _, db := range root.databases {
		if db == c.cfg.Database {
			continue
		}
		cfg := c.cfg
		cfg.Database = db
		r := c.collectDatabase(ctx, tgt, cfg, false, &planBudget)
		absorb(r)
		if r.err != nil {
			return snaps, Result{RoundTrips: trips, Samples: setup}, r.err
		}
	}
	return snaps, Result{RoundTrips: trips, Samples: setup}, nil
}

// dbRound is what one database's statements transaction produced.
//
// It is a struct rather than three return values because the caller has to carry
// four things across the fan-out loop and a fourth tuple return is how a caller
// ends up pairing the wrong one with the wrong one. `databases` is the
// `pg_database` enumeration read in the transaction, which only the configured
// database's round has; every other database's round leaves it empty.
type dbRound struct {
	snapshots []Snapshot
	setup     []Sample
	trips     int
	err       error

	// databases names the connectable databases the enumeration found, *including*
	// the one this transaction opened on. The caller skips its own.
	databases []string
}

// collectDatabase runs one database's statements round: resolve the extension's
// schema, read both views scoped to this database, capture plans on this
// connection, commit, and turn the rows into one snapshot.
//
// cfg.Database is the database it opens on, and everything this function produces
// is about that database — the dbid filter, the datname Extra, the R3.16 setup
// sample's label, and the plans, which can only be captured here.
//
// enumerate is true for exactly one call per round, the configured database's: the
// pg_database read is an input to the *round*, not to a database, and reading it N
// times would be N extra queries against a budget R13.1 measures. Only the round's
// first transaction carries the answer in dbRound.databases.
func (c *StatementsCollector) collectDatabase(ctx context.Context, tgt Target, cfg SQLConfig, enumerate bool, planBudget *int) dbRound {
	tx, err := c.opener.Begin(ctx, tgt, cfg)
	if err != nil {
		return dbRound{err: fmt.Errorf("collector %s: begin read-only transaction: %w", CollectorStatement, err)}
	}

	trips := 0
	// R2.5's resolved-schema half (S471): the extension's schema comes out of
	// this transaction's own catalogue read, before any FROM that needs it is
	// written. R2.7 is what forbids taking the answer from the settings
	// collector's round instead — one transaction per view group, and a
	// transaction belongs to one database, so the schema this round qualifies
	// with has to be the schema in the database this transaction opened.
	extSchema, installed, err := c.extensionSchema(ctx, tx)
	trips++
	if err != nil {
		_ = tx.Rollback()
		return dbRound{trips: trips, err: err}
	}
	if !installed {
		// R3.16: no pg_extension row in this database, so the views are not
		// here. This is the state the collector used to reach by reading the
		// view query's error message, and the message could not tell it apart
		// from a wrong-schema failure — S472's whole case. The catalogue can.
		// The database is cfg.Database, which under the fan-out is the database
		// *this* transaction opened on and not the configured one: that is the
		// difference between "somewhere on this cluster the extension is missing"
		// and "this database is missing it", and R3.16 asks for the second.
		//
		// This is also the branch cookbook-pg and freeidp-pg take on the reference
		// cluster, where neither the extension nor shared_preload_libraries has it:
		// one sample, no error, and no louder than it was before the fan-out.
		_ = tx.Rollback()
		return dbRound{
			trips: trips,
			setup: []Sample{statementsSetupSample(SetupNotInstalled, cfg.Database, cfg.Now())},
		}
	}

	projections, err := c.projections(tgt, cfg, extSchema)
	if err != nil {
		_ = tx.Rollback()
		return dbRound{trips: trips, err: err}
	}

	var (
		// rowsByView holds each view's rows until the transaction commits. The
		// alternative — turning rows into samples inside the loop — is what the
		// other collectors do, and it cannot work here: the info view's row is
		// needed to fill the stat_statements rows' Snapshot.StatsReset, and the
		// two views' rows have to be paired before either becomes a snapshot.
		rowsByView = make(map[pgversion.View][]Row, len(projections))
	)
	for _, pv := range projections {
		rows, qerr := tx.Query(ctx, pv.Query)
		trips++
		if qerr != nil {
			_ = tx.Rollback()
			// R3.16, and the half S472 corrects. The catalogue said the
			// extension is installed in this database a query ago, so a
			// relation-not-found here is not the view being absent: it is this
			// round failing, and statementsSetupGap's `installed` gate is what
			// makes that answer come back as an error instead of a state. The
			// settings collector still names the cause (not preloaded vs not
			// created) once it has read the GUC.
			if state, ok := statementsSetupGap(qerr, installed); ok {
				// The database is cfg.Database, the one this transaction opened on:
				// the query that failed ran there, so it is the database whose
				// setup is being reported not-ready. R3.16 asks for "a state label
				// and datname when the database was probed", and the settings
				// collector's sample for the same metric already carries both.
				return dbRound{
					trips: trips,
					setup: []Sample{statementsSetupSample(state, cfg.Database, cfg.Now())},
				}
			}
			return dbRound{trips: trips,
				err: fmt.Errorf("collector %s: query %s: %w", CollectorStatement, pv.view, qerr)}
		}
		rowsByView[pv.view] = rows
	}
	out := dbRound{}

	// The enumeration, read in this database's own transaction before the commit —
	// the same shape settings.go's extension group uses, and for the same reason:
	// the query that reads pg_database has to be in a transaction, and the
	// configured database's transaction is already open, so the enumeration costs
	// one query and no connection.
	//
	// It is settings.go's projection and settings.go's rule, reused rather than
	// re-derived: the CONNECT privilege filter is database.go's databaseSpecs entry
	// reached through viewSpecs, and probedDatabases applies datallowconn and
	// template0 on top. Two collectors enumerating databases under two rules is how
	// a database ends up probed by one and invisible to the other.
	//
	// A failure here is *not* a round failure and does not abort this database's
	// round. The rows this transaction read are correct and are what the round is
	// for; what the failure costs is the discovery of the databases this one does
	// not name, which is a smaller loss than discarding the read, and a much
	// smaller one than an error the operator cannot act on. The collector package
	// has no log sink of its own — logging is the scheduler's, R13.7 — so the fact
	// is carried in the round's own accounting: an empty `databases` reads as
	// "this cluster has one database", which is the honest answer for a round that
	// read this database's statements successfully.
	if enumerate {
		names, enumTrips, err := c.enumerateDatabases(ctx, tx, tgt)
		trips += enumTrips
		if err == nil {
			out.databases = names
		}
	}

	// R3.10: plans are captured here, on this transaction and before the commit;
	// plans.go owns the strategy. The connection is this database's, which is what
	// makes the captured plans resolvable at all (R3.10's ruling (iii)).
	plans, planTrips, err := c.plans.sample(ctx, tx, rowsByView[pgversion.ViewStatStatements], planBudget)
	trips += planTrips
	if err != nil {
		_ = tx.Rollback()
		return dbRound{trips: trips, err: err}
	}
	if cerr := tx.Commit(); cerr != nil {
		_ = tx.Rollback()
		return dbRound{trips: trips,
			err: fmt.Errorf("collector %s: commit: %w", CollectorStatement, cerr)}
	}

	// The info view has exactly one row per database — the one this connection is
	// in — so under the fan-out there is one datname here and the map-and-order
	// machinery below collapses to it. It is kept rather than simplified because
	// the "no statements yet still yields a snapshot" rule (R3.14) is what the
	// empty-info-row case is about, and a reader comparing this to a previous
	// revision should see that the rule did not move.
	resets := make(map[string]time.Time)
	order := make([]string, 0, len(rowsByView[pgversion.ViewStatStatementsInfo]))
	for _, r := range rowsByView[pgversion.ViewStatStatementsInfo] {
		dn, ok := r.Get("datname")
		if !ok || dn == "" {
			continue
		}
		if _, seen := resets[dn]; seen {
			continue
		}
		resets[dn], _ = parseTimestamp(mustGet(r, "stats_reset"))
		order = append(order, dn)
	}

	// Group the statement rows by the database they came from. Under the dbid
	// filter (specFor) there is exactly one group and it is cfg.Database; the
	// grouping stays because the datname Extra is the source the snapshot's identity
	// is built from and a row that lost the Extra still has to be reported rather
	// than silently attributed to the connection's database.
	grouped := make(map[string][]StatementRow, len(order))
	for i, r := range rowsByView[pgversion.ViewStatStatements] {
		dn, ok := r.Get("datname")
		if !ok {
			// A row with no datname is a projection that lost the Extra. It is
			// not a database, so it becomes its own group keyed "" and the store
			// rejects it with its own message ("snapshot source has no datname")
			// rather than the collector silently dropping a row it did read.
			dn = ""
		}
		grouped[dn] = append(grouped[dn], c.rowWithPlan(statementRowFrom(r), i, plans))
		if _, seen := resets[dn]; !seen {
			order = append(order, dn)
		}
	}

	snapshots := make([]Snapshot, 0, len(order))
	for _, dn := range order {
		snap := Snapshot{
			Source:     QuerySource{Target: tgt, Datname: dn},
			CapturedAt: c.cfg.Now(),
			IngestedAt: c.cfg.Now(),
			StatsReset: resets[dn],
			Rows:       grouped[dn],
		}
		// R13.11's CapturedAt is the instance clock the rows were measured
		// against, not this process's clock: Project appends
		// `now() AS pgsi_source_now` to every query precisely so a collector on a
		// pod with clock drift can still report when the instance measured. The
		// rows in one transaction share one value, so the first row's is the
		// round's. SQLConfig.Now stays the source for IngestedAt, which is the
		// field R13.11 wants the local clock in.
		if rows := rowsByView[pgversion.ViewStatStatements]; len(rows) > 0 {
			if st, ok := parseTimestamp(mustGet(rows[0], SourceNowColumn)); ok {
				snap.CapturedAt = st
			}
		}
		snapshots = append(snapshots, snap)
	}
	out.snapshots = snapshots
	out.trips = trips
	return out
}

// enumerateDatabases reads pg_database in an already-open transaction and returns
// the databases the statements round can fan out to.
//
// It is called inside the configured database's own transaction, before its commit,
// and it costs one round-trip — the second return value is that count, or zero when
// the projection could not be built and no query was issued. It returns the
// enumeration *including* the configured database; the caller skips that one,
// because its round already ran.
//
// The failure is returned to the caller rather than raised, and the caller does not
// treat it as a round failure — see the call site for why.
func (c *StatementsCollector) enumerateDatabases(ctx context.Context, tx Tx, tgt Target) ([]string, int, error) {
	p, ok := Project(pgversion.ViewDatabase, tgt.PGMajor, viewSpecs[pgversion.ViewDatabase])
	if !ok {
		return nil, 0, fmt.Errorf("collector %s: no projection for %s on PostgreSQL %d", CollectorStatement, pgversion.ViewDatabase, tgt.PGMajor)
	}
	if err := ValidateProjection(p); err != nil {
		return nil, 0, err
	}
	rows, err := tx.Query(ctx, p.Query)
	if err != nil {
		return nil, 1, fmt.Errorf("collector %s: query %s: %w", CollectorStatement, pgversion.ViewDatabase, err)
	}
	return probedDatabases(rows), 1, nil
}

// statementMember is one member of R9.5's per-query family.
//
// It names a column and reads a StatementRow field, which is the narrowest shape
// that keeps the family a pure function of the row type: the metric and the API
// answer cannot disagree, because there is one parse (statementRowFrom) and the
// family reads what that parse produced. The alternative — re-reading the Row here
// — would put a second parse on the path between a row and its metric.
//
// The limit that comes with it is worth stating next to R3.14's
// answer-not-available-vs-zero rule: StatementRow's four counters are plain
// float64s with no way to say "absent" (only StddevExecTimeMs is a pointer, and
// for the reason its doc gives), so a row whose `rows` cell the driver returned as
// unparseable exports 0 rather than nothing. That is the shared row type's answer,
// not this file's invention, and it is the same answer the store gives for the
// same field.
type statementMember struct {
	// column is the spelling MetricName is called with to get the family name.
	// It is the canonical spelling rather than the per-major one because
	// MetricName canonicalises first (naming.go's rule 1): PG 13's total_time and
	// PG 14+'s total_exec_time are one value under two names — succession.go's
	// first enumerated rename, and naming.go:155 gives both the same family name —
	// so the family a row belongs to does not depend on which major produced it.
	column string
	// value reads the member's value off a row, already in the family's unit.
	value func(StatementRow) float64
}

// statementMembers is R9.5's member list, in the order A3's S25 enumerates it.
//
// R9.5: "**Ruling (S25, from A3's review of the Phase 3/6b surface): this cell's
// open question — which metrics are in the family — is answered `execution_time`,
// `rows`, `shared_blocks_hit`, `shared_blocks_read`, and not `lock_time`.**" The
// four are the R3.2 per-query sources that exist per query; lock_time is withheld
// here and admitted at R9.4's granularity instead, on the granularity-specific
// argument that cell gives (the divergence table renders per-query lock_time `n/a`
// and sources it at database/user level).
//
// `calls` is not in the list either, even though naming.go:130 has a row for it
// ("R3.2's Load column; R9.5's top-N ranking key"). A3's S25 closed this cell's
// list at four members and `calls` is not one of the four it names; the comment's
// "ranking key" claim is also not what R9.5 ranks by — see topN's doc for the
// ranking rule.
//
// The count gets one more sentence because two cells disagree about it. §5:544's
// per-query row budgets "N per cluster × 6 metric series = 50 × 6 = **300**", and
// R9.4's *aggregate* list is now six members — the four A3's S25 named plus
// lock_time and io_time, both admitted to that cell by later rulings. A3's S25
// closed this cell at four and says so in terms ("the four named members are the
// R3.2 per-query sources that exist per query"), and R9.4 protects the separation
// itself: "the two families declare their member lists separately", and "A3's S25
// closed R9.5's *per-query* member list". So this file implements four and §5's 300
// is the pre-ruling number. The discrepancy is A3's to rule on; it is not resolvable
// from here by picking a different count, and a collector that exported six would be
// minting two members A3's S25 withheld.
var statementMembers = []statementMember{
	{column: "total_exec_time", value: func(r StatementRow) float64 { return r.TotalExecTimeMs / msPerSecond }},
	{column: "rows", value: func(r StatementRow) float64 { return r.RowsReturned }},
	{column: "shared_blks_hit", value: func(r StatementRow) float64 { return r.SharedBlocksHit }},
	{column: "shared_blks_read", value: func(r StatementRow) float64 { return r.SharedBlocksRead }},
}

// msPerSecond is the scale between the view's time columns and the family's unit.
//
// pg_stat_statements reports every time column in milliseconds on every major
// R13.9 covers — PG 13's total_time and PG 14+'s total_exec_time are both ms, the
// rename changed the name and not the unit — and R9.4's family name is
// query_execution_time_**seconds**_total. The store keeps the millisecond value
// (StatementRow.TotalExecTimeMs is named for it, and dto.LatencyView is in ms);
// the metric divides. A collector that skipped this would export a cluster that
// spent 1.5 s in one query as pgsi_query_execution_time_seconds_total=1500.
const msPerSecond = 1000

// samplesFor renders the R9.5 family for a whole round.
//
// It takes every snapshot the round produced, not one snapshot, because the window
// is per cluster and a round's snapshots are the widest view of one instance the
// Collector interface allows. R9.5:397: "default **N=50 per cluster** (see §5 —
// `metrics.topN` is per cluster, **not per database**)". Applying N inside the
// per-database loop — the shape every other collector has, since the others have
// one snapshot's worth of rows to render — would give a pod hosting three
// databases 3 × 50 exported rows, which is the exact misreading the parenthetical
// exists to prevent and which the fan-out A1's SQLConfig.Database opens up makes
// live. The interface's unit is the Target and the config's unit is the cluster,
// so a per-round window is the closest the interface gets: on a primary-plus-
// replica cluster each target ranks its own rows, and no collector can see two
// targets in one Collect call.
//
// The window is applied here rather than in CollectStatements because the store
// needs every row (R3.2's top-N is a query over stored history, and R3.3's deltas
// need rows that fell out of this round's window to keep their baseline) while
// R9.5's family is "for the top-N only". The ranking rule is the one R10.7's
// ruling names as R9.5's — "Choosing by `total_exec_ms` is the rule R9.5 already
// applies to pick which queries to export, and internal/store/statements.go:384
// applies it inside the store for the same reason; naming it here stops a second
// implementation choosing alphabetically" — with the fingerprint and then the
// queryid as tie-breaks so a round with two equal rows exports a stable set.
//
// N=0 disables the family (R9.5's own sentence) without disabling the round: the
// rows still come back from CollectStatements and the round still counts its
// round-trips, because the collector's job is the feed and R9.5's lever bounds only
// what gets exported from it.
//
// One series set per row, not per fingerprint. R9.5b makes the fingerprint the
// identifier and `queryid` the secondary label, and §5:544's per-query row lists
// both as the series identity ("`…,fingerprint,queryid`"), so two rows that share
// a fingerprint — the same statement run by two roles, which the store keeps as
// two rows because its own key is (fingerprint, usename) — have different label
// sets here and need no collapsing. That matters for the reason the R9.7 ruling
// gives for summing pg_stat_wal instead of emitting per database: N rows against
// one label set is "N samples with identical label sets: an invalid exposition
// whose surviving value is whichever row the driver returned last" (D20's S8
// class). `queryid` is what keeps this family out of that class.
func (c *StatementsCollector) samplesFor(snaps []Snapshot) []Sample {
	if c.topN == 0 {
		return nil
	}

	// One entry per row, carrying the snapshot it came from so the sample's three
	// timestamps are that database's, and its fingerprint, which the ranking needs
	// before the emission loop gets it. Normalizing is the expensive part of this
	// function, so it happens once per row here rather than once per member below.
	type entry struct {
		snap *Snapshot
		row  StatementRow
		fp   string
	}
	all := make([]entry, 0, len(snaps)*8)
	fingerprints := make(map[string]string)
	for i := range snaps {
		snap := &snaps[i]
		for _, r := range snap.Rows {
			fp, ok := fingerprints[r.SQL]
			if !ok {
				fp = query.Normalize(r.SQL, c.norm).Fingerprint
				fingerprints[r.SQL] = fp
			}
			all = append(all, entry{snap: snap, row: r, fp: fp})
		}
	}
	if len(all) == 0 {
		return nil
	}

	sort.Slice(all, func(i, j int) bool {
		if all[i].row.TotalExecTimeMs != all[j].row.TotalExecTimeMs {
			return all[i].row.TotalExecTimeMs > all[j].row.TotalExecTimeMs
		}
		if all[i].fp != all[j].fp {
			return all[i].fp < all[j].fp
		}
		return all[i].row.QueryID < all[j].row.QueryID
	})
	if len(all) > c.topN {
		all = all[:c.topN]
	}

	samples := make([]Sample, 0, len(all)*len(statementMembers))
	for _, e := range all {
		labels := map[string]string{"fingerprint": e.fp}
		// R9.5b: "The per-query family's identifier label is the **fingerprint**
		// (canonical, joins to the API), with `queryid` as a secondary
		// informational label." The identity labels (namespace, cluster, pod,
		// instance_role) are deliberately absent — the scheduler's
		// ApplyIdentityLabels adds them and wins the four keys, which is why
		// every collector here sets only series-specific labels.
		if e.row.QueryID != "" {
			labels["queryid"] = e.row.QueryID
		}
		for _, m := range statementMembers {
			samples = append(samples, Sample{
				Metric:     MetricName(pgversion.ViewStatStatements, m.column),
				Labels:     labels,
				Value:      m.value(e.row),
				SourceTime: e.snap.CapturedAt,
				IngestTime: e.snap.IngestedAt,
				StatsReset: e.snap.StatsReset,
			})
		}
	}
	return samples
}

// statementRowFrom turns one raw row of the pg_stat_statements projection into a
// StatementRow.
//
// It reads the twelve fields the type has and no others. The projection has
// between 33 and 52 columns depending on the major (matrix_data.go's sets), and
// the type's doc states which ones it takes — the view's projection minus the
// columns no DTO renders — so this function is that sentence executed, not a
// per-column classification. database.go needs a columnKind classifier because its
// families come from column names and it has to decide per column whether a column
// is a value; here the field set is fixed by a type that already exists, so a new
// column in the matrix (a PG19 pg_stat_statements addition) is by definition not a
// new field and needs no change here.
//
// The two per-major pairs are resolved by preferring the PG 17+ spelling and
// falling back to the PG 15–16 one:
//
//   - total_exec_time, then total_time (succession.go's first enumerated rename);
//   - shared_blk_read_time/shared_blk_write_time, then
//     blk_read_time/blk_write_time (the pair R3.2's derivation names at
//     dto.LoadColumns, and the reason StatementRow has one BlockReadMs rather than
//     four columns).
//
// A field whose column the row does not have is left at its zero value, and
// StddevExecTimeMs stays nil — which is the type's own spelling for "no sample",
// not a fallback.
func statementRowFrom(row Row) StatementRow {
	r := StatementRow{
		QueryID: mustGet(row, "queryid"),
		SQL:     mustGet(row, "query"),
		// The usename Extra's alias. pg_get_userbyid returns NULL for a dropped
		// role, and the driver gives an empty string for a NULL, which is the
		// "empty means unresolved" case the field's doc names.
		Usename: mustGet(row, "usename"),
	}
	if v, ok := firstFloat(row, "total_exec_time", "total_time"); ok {
		r.TotalExecTimeMs = v
	}
	if v, ok := firstFloat(row, "rows"); ok {
		r.RowsReturned = v
	}
	if v, ok := firstFloat(row, "shared_blks_hit"); ok {
		r.SharedBlocksHit = v
	}
	if v, ok := firstFloat(row, "shared_blks_read"); ok {
		r.SharedBlocksRead = v
	}
	if v, ok := firstFloat(row, "shared_blk_read_time", "blk_read_time"); ok {
		r.BlockReadMs = v
	}
	if v, ok := firstFloat(row, "shared_blk_write_time", "blk_write_time"); ok {
		r.BlockWriteMs = v
	}
	if v, ok := firstFloat(row, "min_exec_time"); ok {
		r.MinExecTimeMs = v
	}
	if v, ok := firstFloat(row, "max_exec_time"); ok {
		r.MaxExecTimeMs = v
	}
	// A pointer, because the view reports NULL stddev when the row has no sample
	// and the store has to tell that from a 0. An absent or unparseable cell is
	// nil; a real 0 is &0.
	if v, ok := firstFloat(row, "stddev_exec_time"); ok {
		r.StddevExecTimeMs = &v
	}
	if v, ok := firstInt(row, "calls"); ok {
		r.Calls = v
	}
	return r
}

// firstFloat returns the value of the first of cols the row has and can parse.
//
// It is the parse every field on StatementRow goes through, which is what keeps
// one row parsed once: the metrics family reads the struct, and so does the store.
// settings.go's mustGet is the same idea for a string; this is its numeric half,
// shared with the multi-spelling lookup the two per-major pairs need.
func firstFloat(row Row, cols ...string) (float64, bool) {
	for _, c := range cols {
		raw, ok := row.Get(c)
		if !ok {
			continue
		}
		if v, ok := parseValue(raw); ok {
			return v, true
		}
		// Present and unparseable: stop rather than try the next spelling. The
		// callers' multi-spelling lists are alternates for one value, so a value
		// that exists but does not parse is a parse failure, not a hint that the
		// other spelling is the live one.
		return 0, false
	}
	return 0, false
}

// firstInt is firstFloat for the columns the store keeps as int64.
//
// It parses through parseValue and converts, because parseValue is the package's
// one numeric parser (it is what handles the boolean columns' t/f spellings) and a
// second ParseFloat call site would be a second answer to "what is a number here".
// The conversion is exact for every value pg_stat_statements puts in a bigint
// counter that fits a float64, which is every counter below 2^53; a calls column
// past that is a statement executed nine quadrillion times.
func firstInt(row Row, cols ...string) (int64, bool) {
	v, ok := firstFloat(row, cols...)
	if !ok {
		return 0, false
	}
	return int64(v), true
}

// WithExcludeRole supplies the role half of R2.8's exclusion.
//
// A3's ruling on the cell (requirements.md:85) splits the requirement's two
// identifiers by the role the collector connected as: "while the collector shares
// the app's role, statement-text matching is the form (statementsWhere); when a
// dedicated credential is configured at R1.8's --credential-secret level, the
// role filter is the form and the text filter is a belt." The text form is the
// const and it is always applied; this method supplies the role, which is the
// half that exists only once a dedicated credential is configured, and setting it
// puts the role clause in front of the text patterns instead of replacing them.
//
// Empty — the default, and the zero-config cluster's answer, where conn.go
// resolves the credential to <cluster>-app and a role filter would delete the
// workload R3.2 exists to rank — leaves every query exactly as R2.5's projection
// builder produced it.
func (c *StatementsCollector) WithExcludeRole(role string) *StatementsCollector {
	c.excludeRole = role
	return c
}

// specFor returns the query spec for one of the collector's views, and it is
// where R2.8's role half of the exclusion is applied.
//
// statementSpecs holds the static half (the two Extras and the text WHERE) and
// this method adds the role clause, which cannot live in the map because it reads
// c.excludeRole. The parenthesising is load-bearing: the const's two LIKE patterns
// are joined with AND, and while AND's associativity makes an unparenthesised
// `a <> 'x' AND b AND c` mean the same thing today, it would make the role filter
// scope to the first pattern alone the moment the const grows an OR. The parens
// state the intent — exclude this role from everything the text filter covers —
// rather than leaving it to operator precedence.
//
// The expression is schema-qualified per R2.5, which is what ValidateProjection
// checks on the assembled WHERE; the same function the spec's usename Extra
// already uses, so the filter compares on the value the row carries in `usename`.
func (c *StatementsCollector) specFor(v pgversion.View, cfg SQLConfig, extSchema string) QuerySpec {
	spec := statementSpecs[v]
	// Both views are the extension's, so both are qualified with the schema the
	// round resolved. An empty extSchema cannot reach here: the round returns
	// R3.16's setup sample before it builds a projection when the catalogue has
	// no row, and ValidateProjection rejects an unresolved Schema either way.
	spec.Schema = extSchema
	if v == pgversion.ViewStatStatements {
		spec.Where = statementsWhere(extSchema)
		// R3.10's ruling (iii): the read is scoped to this database, and without
		// the scope the fan-out multiplies the cluster's rows instead of splitting
		// them. `dbid` is a column on every major 13–18 (pgversion's six
		// StatStatements* sets all carry it second), so the filter needs no per-major
		// column set — it is a WHERE, not a projection.
		//
		// The whole argument for this clause — why a subquery and not
		// pg_database_oid, why current_database() and not a name — is on
		// statStatementsScope, and it is measured on the reference cluster rather
		// than reasoned. What belongs here is only the part specific to this call.
		//
		// An empty cfg.Database cannot reach this line: SQLConfig.withDefaults
		// resolves the zero to DefaultDatabase, and the collector's own defaulted
		// config is the only source of the spec.
		spec.Where += " AND " + statStatementsScope
		if c.excludeRole != "" {
			spec.Where = "pg_catalog.pg_get_userbyid(userid) <> " + quoteSQLLiteral(c.excludeRole) +
				" AND (" + spec.Where + ")"
		}
	}
	return spec
}

// WithPlanSampler attaches R3.10's plan capture to this collector and returns c.
//
// It is a builder and not a constructor argument for the reason WithTopN (:379)
// and WithExcludeRole (:889) give for being builders: the constructor signature is
// shared by every registry entry and R3.10's knob is not something the other nine
// collectors take. The value is used as built — NewPlanSampler resolves and clamps
// the per-minute number through PlanConfig.withDefaults, so there is nothing left
// here to clamp, and passing nil is the way to build a collector that captures no
// plans (sample on a nil receiver returns no plans and issues no queries).
func (c *StatementsCollector) WithPlanSampler(s *PlanSampler) *StatementsCollector {
	c.plans = s
	return c
}

// WithSnapshotSink attaches the round's rows to a SnapshotSink and returns c,
// the WithPlanSampler builder shape: the constructor signature is shared by
// every registry entry and the sink is wiring only the store profile has.
//
// The registry holds the *StatementsCollector pointer, so cmd/pgsi can attach
// the sink after the registry is built — the same post-registration shape the
// ActivityCollector wiring already uses — without re-registering anything.
// Attaching mutates the registered collector in place; that is what WithPlanSampler
// does too, and it is why the method is safe to call once at startup and never
// again.
func (c *StatementsCollector) WithSnapshotSink(s SnapshotSink) *StatementsCollector {
	c.snapsink = s
	return c
}

// rowWithPlan returns row with its captured plan attached, or row unchanged.
//
// plans is keyed by index into the view's rows (PlanSampler.sample explains why an
// index and not a fingerprint), and this is the only place the pairing happens: the
// grouping loop at :541 has the index in hand, and re-deriving a key from the row
// here would be a second contract for one row.
func (c *StatementsCollector) rowWithPlan(row StatementRow, i int, plans map[int]*dto.PlanSampleView) StatementRow {
	p, ok := plans[i]
	if !ok || p == nil {
		return row
	}
	row.Plan = p
	return row
}

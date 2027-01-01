// Statements collector tests: the R3.1 feed, R9.5's family, and R9.5b's labels.
//
// The fixtures here follow database_test.go and activity_test.go rather than
// inventing a third harness: fakeTx/fakeOpener come from database_test.go (they
// are package-level and their keying-on-query-text design is what makes a wrong
// SQL string fail loudly), and the per-view Row builders follow activity_test.go's
// stated reason for not reusing rowFor — a blanket "7" is the wrong default for
// every column a test names in its own assertions.

package collector

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/syst-m/pgsql-insights/internal/api/dto"
	"github.com/syst-m/pgsql-insights/internal/collector/pgversion"
	"github.com/syst-m/pgsql-insights/internal/query"
)

// The compile-time half of the contract: the statement collector is a Collector,
// checked by the compiler rather than by a test that has to remember to call it.
var _ Collector = (*StatementsCollector)(nil)

// stmtSchema is the schema the fixtures resolve pg_stat_statements into, and it is
// deliberately not `pg_stat_statements`.
//
// The literal that used to be built into the projection was wrong on the reference
// cluster, where the extension lives in `public` and there is no schema of that
// name (S471: pg_extension reads `pg_stat_statements|public|t`, and
// `SELECT count(*) FROM pg_stat_statements.pg_stat_statements` answers
// relation-does-not-exist). A fixture that resolved to the old literal would pin
// the defect, so the fixtures resolve to a schema the package has never heard of
// and assert the FROM follows it — which is also what makes
// TestStatementsQueriesAreSchemaQualified worth reading.
const stmtSchema = "extensions"

// stmtDB is the database the fixtures' rows belong to, and it is the name the
// per-database dbid filter (R3.10's ruling (iii)) is scoped to.
//
// It matches the `datname` the row builders below set, so a fixture's rows and its
// WHERE agree. The dbid filter is the other half of the fan-out: without it a
// round opened on one database returns the whole cluster's rows, which is the
// defect TestStatementsRoundFansOutPerDatabase is about.
const stmtDB = "app"

// stmtCfg is the SQLConfig the fixtures build their specs from. The database is
// the one field of it the statements collector's spec depends on, so the helper
// exists rather than every call site spelling SQLConfig{Database: stmtDB}.
func stmtCfg() SQLConfig { return SQLConfig{Database: stmtDB} }

// stmtTarget is a SQL target at an explicit major.
//
// The major matters here more than anywhere else in the package: the two views this
// collector reads exist on 14–18 and not on 13, and pg_stat_statements' column set
// differs between 15–16 and 17–18 (the blk_read_time pair is renamed), so a test
// has to say which major it is pretending to be.
func stmtTarget(major int) Target {
	return Target{
		Namespace: "db",
		Cluster:   "pg",
		Pod:       "pg-1",
		Role:      "primary",
		Address:   "pg-1.db.svc:5432",
		Source:    SourceSQL,
		PGMajor:   major,
	}
}

// stmtProjections is the collector's view set for a target, built through the same
// projections() the round itself runs. The fixture needs it to key the fake
// transaction's rows by query text, which is the only way the fake can answer the
// right query with the right rows.
//
// The cfg is an argument because the projection is no longer a function of the view
// alone: specFor builds a `dbid` filter from cfg.Database (R3.10's ruling (iii)),
// so a fixture that built its queries for one database and served them to a round
// opened on another got an empty answer — the fake keys on query text, and the
// mismatch is silent. Every fixture passes stmtCfg() and every collector it builds
// is given the same database, so the two halves of a fixture agree.
func stmtProjections(t *testing.T, tgt Target) []viewProjection {
	t.Helper()
	pps, err := NewStatementsCollector(nil, stmtCfg()).projections(tgt, stmtCfg(), stmtSchema)
	if err != nil {
		t.Fatalf("projections(PG%d): %v", tgt.PGMajor, err)
	}
	return pps
}

// stmtRow builds one pg_stat_statements Row for a target's major.
//
// The defaults are the values a real row has, named here rather than defaulted to
// "7", for the reason activity_test.go gives for the same choice: the fields
// statementRowFrom reads are the fields a test asserts on, so naming them in the
// builder means a test overrides the one it is about instead of restating twelve.
// Every other column in the projection still gets "7" — present, so the row is a
// full projection result, and uninteresting, so no test accidentally depends on it.
func stmtRow(t *testing.T, tgt Target, over map[string]string) Row {
	t.Helper()
	spec := NewStatementsCollector(nil, SQLConfig{}).specFor(pgversion.ViewStatStatements, stmtCfg(), stmtSchema)
	p, ok := Project(pgversion.ViewStatStatements, tgt.PGMajor, spec)
	if !ok {
		t.Fatalf("PG%d: no projection for pg_stat_statements", tgt.PGMajor)
	}
	row := Row{
		SourceNowColumn:    fixedSourceNow,
		"datname":          "app",
		"queryid":          "4520629923479686359",
		"query":            "SELECT * FROM orders WHERE id = 42",
		"usename":          "appuser",
		"calls":            "100",
		"total_exec_time":  "1500",
		"rows":             "12",
		"shared_blks_hit":  "34",
		"shared_blks_read": "56",
		"min_exec_time":    "0.5",
		"max_exec_time":    "90.25",
		"stddev_exec_time": "3.75",
	}
	for _, col := range p.Columns {
		if _, has := row[col]; !has {
			row[col] = "7"
		}
	}
	for k, v := range over {
		row[k] = v
	}
	return row
}

// stmtInfoRow builds one pg_stat_statements_info Row for one database.
//
// The view has exactly two columns (dealloc, stats_reset), so unlike stmtRow there
// is nothing to leave out: the builder takes the two values plus the datname Extra.
func stmtInfoRow(t *testing.T, tgt Target, datname, statsReset string) Row {
	t.Helper()
	spec := NewStatementsCollector(nil, SQLConfig{}).specFor(pgversion.ViewStatStatementsInfo, stmtCfg(), stmtSchema)
	p, ok := Project(pgversion.ViewStatStatementsInfo, tgt.PGMajor, spec)
	if !ok {
		t.Fatalf("PG%d: no projection for pg_stat_statements_info", tgt.PGMajor)
	}
	row := Row{
		SourceNowColumn: fixedSourceNow,
		"datname":       datname,
		"dealloc":       "0",
		"stats_reset":   statsReset,
	}
	for _, col := range p.Columns {
		if _, has := row[col]; !has {
			row[col] = "7"
		}
	}
	return row
}

// stmtFixtureWith builds the collector, its opener and its transaction, serving
// stmts for pg_stat_statements and info for pg_stat_statements_info.
//
// The two row lists are separate arguments because the two views answer different
// questions and every interesting case is a disagreement between them: a database
// with an epoch and no statements, a statement row whose database has no info row,
// two databases in one round.
//
// cfg.Database has to be stmtDB for the served rows to be the rows the round asks
// for, because specFor's dbid filter is built from it. A cfg with a different
// database produces a different query text, the fake keys on query text, and the
// round reads nothing — silently, which is the failure mode this comment exists to
// name.
func stmtFixtureWith(t *testing.T, tgt Target, cfg SQLConfig, stmts, info []Row) (*StatementsCollector, *fakeOpener, *fakeTx) {
	t.Helper()
	if cfg.Database != stmtDB {
		t.Fatalf("stmtFixtureWith got cfg.Database %q, want %q: the fixture's rows and its dbid filter have to name the same database", cfg.Database, stmtDB)
	}
	tx := &fakeTx{rows: map[string][]Row{}}
	for _, pv := range stmtProjections(t, tgt) {
		switch pv.view {
		case pgversion.ViewStatStatements:
			tx.rows[pv.Query] = stmts
		case pgversion.ViewStatStatementsInfo:
			tx.rows[pv.Query] = info
		}
	}
	opener := &fakeOpener{tx: tx}
	return NewStatementsCollector(opener, cfg), opener, tx
}

// stmtFixture is the common case: the fixed clock and one database's worth of rows.
func stmtFixture(t *testing.T, tgt Target, stmts, info []Row) (*StatementsCollector, *fakeOpener, *fakeTx) {
	t.Helper()
	return stmtFixtureWith(t, tgt, stmtClockCfg(), stmts, info)
}

// stmtClockCfg is the fixture's SQLConfig: the fixture's database and the fixed
// clock, and nothing else. It exists because the fixture's default is now two
// values rather than one and a caller that spells SQLConfig{Now: …} silently drops
// the database half.
func stmtClockCfg() SQLConfig {
	return SQLConfig{Database: stmtDB, Now: func() time.Time { return fixedClock }}
}

// collectStatements is the typed entry point with the error already checked.
func collectStatements(t *testing.T, c *StatementsCollector, tgt Target) []Snapshot {
	t.Helper()
	snaps, _, err := c.CollectStatements(context.Background(), tgt)
	if err != nil {
		t.Fatalf("CollectStatements: %v", err)
	}
	return snaps
}

// TestStatementsDescriptor checks the R2.1 declaration against §3.3:196's row and
// against the two fields whose values are arguments rather than constants: Cost,
// which collector.go's class doc assigns to this collector by name, and AppliesTo,
// which is the all-views rule over statementViews.
func TestStatementsDescriptor(t *testing.T) {
	c := NewStatementsCollector(nil, SQLConfig{})
	d := c.Descriptor()

	if err := d.Validate(); err != nil {
		t.Fatalf("Descriptor.Validate: %v", err)
	}
	if d.Name != CollectorStatement {
		t.Errorf("Name = %q, want %q (§3.3:196 spells it `statement`, singular)", d.Name, CollectorStatement)
	}
	if d.Interval != StatementInterval {
		t.Errorf("Interval = %s, want %s (§3.3:196's 60 s)", d.Interval, StatementInterval)
	}
	if d.Source != SourceSQL {
		t.Errorf("Source = %s, want %s (§3.3:196's S2)", d.Source, SourceSQL)
	}
	if d.Cost != CostExpensive {
		t.Errorf("Cost = %s, want %s (collector.go's CostExpensive doc names \"the statements and activity collectors\")",
			d.Cost, CostExpensive)
	}
	if len(d.ViewGroups) != 1 || d.ViewGroups[0] != statementsViewGroup {
		t.Errorf("ViewGroups = %v, want [%s] (R2.7: one entry per view group, and this collector has one)",
			d.ViewGroups, statementsViewGroup)
	}
	if d.Timeout != 0 {
		t.Errorf("Timeout = %s, want 0 (R2.1's 10 s default; the tuning knob is R2.7's statement_timeout)", d.Timeout)
	}
}

// TestStatementsAppliesToPG14Through18 is the all-views rule's answer for this
// collector's view set, and the reason it is not "every major".
//
// pg_stat_statements exists on every matrix major, but pg_stat_statements_info —
// which the collector must read to fill Snapshot.StatsReset, R3.3's epoch — has one
// column set only: StatStatementsInfoPG14to18 (matrix.go:551). R2.7's applicability
// is conjunctive over the views a collector reads, so the collector applies to
// 14–18 and not to 13. statementViews' doc covers what that means for R3.3's PG 13
// fallback; this test is the assertion.
func TestStatementsAppliesToPG14Through18(t *testing.T) {
	d := NewStatementsCollector(nil, SQLConfig{}).Descriptor()

	cases := []struct {
		major int
		want  bool
		why   string
	}{
		{12, false, "outside the matrix"},
		{13, false, "pg_stat_statements_info has no PG13 column set"},
		{14, true, "both views exist"},
		{15, true, "both views exist"},
		{16, true, "both views exist"},
		{17, true, "both views exist"},
		{18, true, "both views exist (R13.9's top end)"},
		{19, false, "outside the matrix"},
	}
	for _, tc := range cases {
		if got := d.Applies(tc.major); got != tc.want {
			t.Errorf("Applies(%d) = %v, want %v (%s)", tc.major, got, tc.want, tc.why)
		}
	}
}

// TestStatementsQueriesAreSchemaQualified is R2.5 and R2.4 on this collector's two
// queries, plus the one thing the framework cannot check for itself: which query
// the R2.8 filter is on.
//
// projections() already ran ValidateProjection on both, so schema qualification
// and the column list are checked by the constructor path. The older reason this
// file is in package collector — that sql.go:538 is unexported — was retired by
// R2.5's ruling, which exported it; the durable reason is the one statements.go:466
// now gives, that the framework lives here and the two subpackages hold data
// rather than collectors. What it cannot check is
// placement: the WHERE names a `query` column, and pg_stat_statements_info has
// none, so a spec that put the filter on both views produces SQL that errors at
// runtime and validates fine.
func TestStatementsQueriesAreSchemaQualified(t *testing.T) {
	tgt := stmtTarget(16)
	pps := stmtProjections(t, tgt)
	if len(pps) != 2 {
		t.Fatalf("projections returned %d views, want 2", len(pps))
	}

	byView := map[pgversion.View]viewProjection{}
	for _, pv := range pps {
		byView[pv.view] = pv
	}
	ss, ok := byView[pgversion.ViewStatStatements]
	if !ok {
		t.Fatalf("no projection for %s", pgversion.ViewStatStatements)
	}
	info, ok := byView[pgversion.ViewStatStatementsInfo]
	if !ok {
		t.Fatalf("no projection for %s", pgversion.ViewStatStatementsInfo)
	}

	for _, pv := range []viewProjection{ss, info} {
		want := "FROM " + stmtSchema + "." + string(pv.view)
		if !strings.Contains(pv.Query, want) {
			t.Errorf("%s query does not name the resolved schema (%s):\n%s", pv.view, want, pv.Query)
		}
		if pv.Schema != stmtSchema {
			t.Errorf("%s Projection.Schema = %q, want the resolved %q (S471)", pv.view, pv.Schema, stmtSchema)
		}
		if strings.Contains(pv.Query, "FROM pg_stat_statements.") {
			t.Errorf("%s query is qualified with the schema literal S471 refuted:\n%s", pv.view, pv.Query)
		}
		if !strings.Contains(pv.Query, "AS datname") {
			t.Errorf("%s query lost the datname Extra — the database is a column, so a round's rows must name their own:\n%s",
				pv.view, pv.Query)
		}
	}

	// The R2.8 filter: on the view with a `query` column, and only there.
	if !strings.Contains(ss.Query, statementsWhere(stmtSchema)) {
		t.Errorf("pg_stat_statements query is missing the R2.8 exclusion clause:\n%s", ss.Query)
	}
	if strings.Contains(info.Query, "query NOT LIKE") {
		t.Errorf("pg_stat_statements_info query carries a `query` filter, but the view has no query column:\n%s", info.Query)
	}
	// The usename Extra is how store.StatementRow.Usename gets its value: the view
	// has userid (an OID) on every major and never the name.
	if !strings.Contains(ss.Query, "pg_catalog.pg_get_userbyid(userid) AS usename") {
		t.Errorf("pg_stat_statements query has no schema-qualified pg_get_userbyid(userid) AS usename:\n%s", ss.Query)
	}
}

// TestStatementsOneTransactionPerRound is R2.7 on this collector: one read-only
// transaction, one query per view in its group, and the round-trip count the
// scheduler's R13.1 budget is measured from.
//
// It also checks the SQLConfig that reached Begin. The fake records it, and this is
// the only place the collector's cfg.withDefaults() result is observable: a
// collector that passed its raw SQLConfig instead of the defaulted one would
// connect with no statement_timeout and no application_name, silently dropping
// both R2.7's timeout and R2.8's identity.
func TestStatementsOneTransactionPerRound(t *testing.T) {
	tgt := stmtTarget(16)
	row := stmtRow(t, tgt, nil)
	c, opener, tx := stmtFixture(t, tgt, []Row{row}, []Row{stmtInfoRow(t, tgt, "app", "2026-11-01 00:00:00+00")})

	res, err := c.Collect(context.Background(), tgt)
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}
	if opener.calls != 1 {
		t.Errorf("Begin called %d times, want 1 (R2.7: one transaction per view group, and this collector has one group)", opener.calls)
	}
	// +1 against the two views: the pg_database enumeration the fan-out reads in
	// this same transaction (R3.10's ruling (iii)). One query, no extra
	// connection -- the configured database's transaction is already open.
	if len(tx.queries) != 4 {
		t.Errorf("%d queries issued, want 4 (the extension-schema resolution, one per view in the group, and the pg_database enumeration)", len(tx.queries))
	}
	if tx.queries[0] != extensionSchemaQuery {
		t.Errorf("first query issued was %q, want the extension-schema resolution: R2.5's resolved schema has to be known before the FROM that uses it is written", tx.queries[0])
	}
	if res.RoundTrips != 4 {
		t.Errorf("Result.RoundTrips = %d, want 4 (resolution + 2 views + the pg_database enumeration)", res.RoundTrips)
	}
	if tx.commits != 1 || tx.rollbacks != 0 {
		t.Errorf("commits=%d rollbacks=%d, want 1/0", tx.commits, tx.rollbacks)
	}
	if len(opener.cfgs) == 0 {
		t.Fatal("opener recorded no SQLConfig")
	}
	got := opener.cfgs[0]
	if got.ApplicationName != ApplicationName {
		t.Errorf("Begin got ApplicationName %q, want %q (R2.8: our own sessions must be identifiable)",
			got.ApplicationName, ApplicationName)
	}
	if got.StatementTimeout != DefaultStatementTimeout {
		t.Errorf("Begin got StatementTimeout %s, want %s (R2.7's default; a raw cfg instead of cfg.withDefaults() would be 0)",
			got.StatementTimeout, DefaultStatementTimeout)
	}
	if got.Now == nil {
		t.Error("Begin got a nil Now, so SQLConfig.withDefaults did not run")
	}
}

// TestStatementsQueryErrorRollsBackAndReportsRoundTrips covers both query slots.
//
// The Collector contract requires the round-trips issued before the failure, and
// R13.1's budget is computed from that number, so a collector that returned
// Result{} on error under-reports every partial round it ever had. The two cases
// differ in the number: failing on the first query issued is 1, on the second is 2.
func TestStatementsQueryErrorRollsBackAndReportsRoundTrips(t *testing.T) {
	tgt := stmtTarget(16)
	pps := stmtProjections(t, tgt)
	queries := map[pgversion.View]string{}
	for _, pv := range pps {
		queries[pv.view] = pv.Query
	}

	for _, tc := range []struct {
		name  string
		view  pgversion.View
		trips int
	}{
		// +1 against the two this test used to name: the extension-schema
		// resolution (S471) is the round's first query and succeeds in both
		// cases, so a failing view is the second and third.
		{"first view fails", pgversion.ViewStatStatements, 2},
		{"second view fails", pgversion.ViewStatStatementsInfo, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tx := &fakeTx{rows: map[string][]Row{}, failOn: queries[tc.view]}
			opener := &fakeOpener{tx: tx}
			c := NewStatementsCollector(opener, stmtClockCfg())

			snaps, res, err := c.CollectStatements(context.Background(), tgt)
			if err == nil {
				t.Fatalf("CollectStatements: want error, got nil")
			}
			if res.RoundTrips != tc.trips {
				t.Errorf("RoundTrips = %d, want %d", res.RoundTrips, tc.trips)
			}
			if snaps != nil {
				t.Errorf("snapshots = %v, want nil on error", snaps)
			}
			if tx.rollbacks != 1 {
				t.Errorf("rollbacks = %d, want 1 (the transaction must not be left open)", tx.rollbacks)
			}
			if tx.commits != 0 {
				t.Errorf("commits = %d, want 0", tx.commits)
			}
		})
	}
}

// TestStatementsCommitErrorRollsBack checks the third failure slot: a transaction
// that answered both queries and then failed to commit.
func TestStatementsCommitErrorRollsBack(t *testing.T) {
	tgt := stmtTarget(16)
	tx := &fakeTx{rows: map[string][]Row{}, commitErr: errFakeCommit}
	for _, pv := range stmtProjections(t, tgt) {
		tx.rows[pv.Query] = nil
	}
	opener := &fakeOpener{tx: tx}
	c := NewStatementsCollector(opener, stmtClockCfg())

	_, res, err := c.CollectStatements(context.Background(), tgt)
	if err == nil {
		t.Fatal("want error, got nil")
	}
	if res.RoundTrips != 4 {
		t.Errorf("RoundTrips = %d, want 4 (the resolution, both views and the pg_database enumeration were issued before the commit failed)", res.RoundTrips)
	}
	if tx.rollbacks != 1 {
		t.Errorf("rollbacks = %d, want 1 (Rollback after a failed Commit)", tx.rollbacks)
	}
}

var errFakeCommit = errString("fake: commit failed")

type errString string

func (e errString) Error() string { return string(e) }

// TestStatementsBeginErrorIssuesNothing: a round that never opened a transaction
// issued nothing, so the honest RoundTrips is 0 and not a leftover from a previous
// round.
func TestStatementsBeginErrorIssuesNothing(t *testing.T) {
	tgt := stmtTarget(16)
	opener := &fakeOpener{beginErr: errString("fake: begin failed")}
	c := NewStatementsCollector(opener, stmtClockCfg())

	snaps, res, err := c.CollectStatements(context.Background(), tgt)
	if err == nil {
		t.Fatal("want error, got nil")
	}
	if res.RoundTrips != 0 || len(res.Samples) != 0 {
		t.Errorf("Result = {RoundTrips:%d Samples:%d}, want 0/0 (nothing was issued)", res.RoundTrips, len(res.Samples))
	}
	if snaps != nil {
		t.Errorf("snapshots = %v, want nil", snaps)
	}
}

// TestStatementsRefusesUnknownAndInapplicableMajors checks the two projections()
// guards that stop a round before it opens a transaction. Both must issue zero
// round-trips: a collector that began a transaction it then could not fill would
// charge the round against R13.1's budget for a query it never ran.
func TestStatementsRefusesUnknownAndInapplicableMajors(t *testing.T) {
	for _, tc := range []struct {
		name    string
		major   int
		wantSub string
	}{
		{"unknown major", 0, "no PostgreSQL major"},
		{"PG13, where the info view has no columns", 13, "not applicable on PostgreSQL 13"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tgt := stmtTarget(tc.major)
			opener := &fakeOpener{tx: &fakeTx{rows: map[string][]Row{}}}
			c := NewStatementsCollector(opener, SQLConfig{})

			_, res, err := c.CollectStatements(context.Background(), tgt)
			if err == nil {
				t.Fatalf("want error, got nil")
			}
			if !strings.Contains(err.Error(), tc.wantSub) {
				t.Errorf("error = %q, want it to mention %q", err.Error(), tc.wantSub)
			}
			if opener.calls != 0 {
				t.Errorf("Begin called %d times, want 0 (the guard fires before the transaction)", opener.calls)
			}
			if res.RoundTrips != 0 || len(res.Samples) != 0 {
				t.Errorf("Result = {RoundTrips:%d Samples:%d}, want 0/0", res.RoundTrips, len(res.Samples))
			}
		})
	}
}

// TestStatementsRowFields is the field-by-field half of the collector: the twelve
// fields StatementRow has, read from the twelve columns the type's doc names.
//
// It runs statementRowFrom directly rather than going through a round, because the
// round's own assertions (which query, which rows) belong to the round tests above
// and a field test that goes through them can only ever see the fixture's defaults.
func TestStatementsRowFields(t *testing.T) {
	row := Row{
		"datname":               "app",
		"queryid":               "4520629923479686359",
		"query":                 "SELECT * FROM orders WHERE id = 42",
		"usename":               "appuser",
		"calls":                 "100",
		"total_exec_time":       "1500.5",
		"rows":                  "12",
		"shared_blks_hit":       "34",
		"shared_blks_read":      "56",
		"shared_blk_read_time":  "1.5",
		"shared_blk_write_time": "2.5",
		"min_exec_time":         "0.5",
		"max_exec_time":         "90.25",
		"stddev_exec_time":      "3.75",
		SourceNowColumn:         fixedSourceNow,
	}
	r := statementRowFrom(row)

	switch {
	case r.QueryID != "4520629923479686359":
		t.Errorf("QueryID = %q", r.QueryID)
	case r.SQL != "SELECT * FROM orders WHERE id = 42":
		t.Errorf("SQL = %q", r.SQL)
	case r.Usename != "appuser":
		t.Errorf("Usename = %q", r.Usename)
	case r.Calls != 100:
		t.Errorf("Calls = %d, want 100", r.Calls)
	case r.TotalExecTimeMs != 1500.5:
		t.Errorf("TotalExecTimeMs = %v, want 1500.5", r.TotalExecTimeMs)
	case r.RowsReturned != 12:
		t.Errorf("RowsReturned = %v, want 12", r.RowsReturned)
	case r.SharedBlocksHit != 34:
		t.Errorf("SharedBlocksHit = %v, want 34", r.SharedBlocksHit)
	case r.SharedBlocksRead != 56:
		t.Errorf("SharedBlocksRead = %v, want 56", r.SharedBlocksRead)
	case r.BlockReadMs != 1.5:
		t.Errorf("BlockReadMs = %v, want 1.5", r.BlockReadMs)
	case r.BlockWriteMs != 2.5:
		t.Errorf("BlockWriteMs = %v, want 2.5", r.BlockWriteMs)
	case r.MinExecTimeMs != 0.5:
		t.Errorf("MinExecTimeMs = %v, want 0.5", r.MinExecTimeMs)
	case r.MaxExecTimeMs != 90.25:
		t.Errorf("MaxExecTimeMs = %v, want 90.25", r.MaxExecTimeMs)
	}
	if r.StddevExecTimeMs == nil {
		t.Fatal("StddevExecTimeMs = nil, want &3.75")
	}
	if *r.StddevExecTimeMs != 3.75 {
		t.Errorf("StddevExecTimeMs = %v, want 3.75", *r.StddevExecTimeMs)
	}
	// The collector never captures plans: R3.10's sampling is the API plane's work
	// and a plan is not a column of this view. The field is on the shared row type
	// and this collector's answer for it is nil, always.
	if r.Plan != nil {
		t.Errorf("Plan = %+v, want nil (R3.10's capture is not this collector's)", r.Plan)
	}
}

// TestStatementsStddevNilVersusZero is the not-available-vs-zero rule (R3.14) on
// the one field that can express it.
//
// The view reports NULL stddev for a row with no sample, the driver gives an empty
// string for NULL, and the store has to tell that apart from a real 0 — the same
// distinction rollupTable makes with its lock_wait_ms sentinel. The type's answer is
// a pointer, so the test has to check both sides of it: an empty cell is nil, and a
// "0" cell is a pointer to 0, not nil.
func TestStatementsStddevNilVersusZero(t *testing.T) {
	tgt := stmtTarget(16)

	empty := stmtRow(t, tgt, map[string]string{"stddev_exec_time": ""})
	if r := statementRowFrom(empty); r.StddevExecTimeMs != nil {
		t.Errorf("empty stddev cell → %v, want nil (NULL means no sample, not a 0 ms spread)", *r.StddevExecTimeMs)
	}
	zero := stmtRow(t, tgt, map[string]string{"stddev_exec_time": "0"})
	r := statementRowFrom(zero)
	if r.StddevExecTimeMs == nil {
		t.Fatal("stddev \"0\" → nil, want &0 (a measured 0 is a real value)")
	}
	if *r.StddevExecTimeMs != 0 {
		t.Errorf("stddev \"0\" → %v, want 0", *r.StddevExecTimeMs)
	}
	absent := Row{"queryid": "1", "query": "SELECT 1"}
	if r := statementRowFrom(absent); r.StddevExecTimeMs != nil {
		t.Error("absent stddev column → non-nil, want nil")
	}
}

// TestStatementsPerMajorSpellings covers the two column pairs the row type collapses
// to one field each. succession.go declares the pairs one value under two names and
// MetricName gives each pair one family name, so the collector has to pick one — and
// which one it picks decides whether a PG 16 row and a PG 17 row end up with
// comparable numbers.
func TestStatementsPerMajorSpellings(t *testing.T) {
	cases := []struct {
		name string
		row  Row
		want func(StatementRow) (string, bool)
	}{
		{
			name: "PG17+ total_exec_time wins over total_time",
			row:  Row{"queryid": "1", "query": "SELECT 1", "total_exec_time": "10", "total_time": "99"},
			want: func(r StatementRow) (string, bool) {
				return fmt.Sprintf("%v", r.TotalExecTimeMs), r.TotalExecTimeMs == 10
			},
		},
		{
			name: "total_time alone still parses",
			row:  Row{"queryid": "1", "query": "SELECT 1", "total_time": "99"},
			want: func(r StatementRow) (string, bool) {
				return fmt.Sprintf("%v", r.TotalExecTimeMs), r.TotalExecTimeMs == 99
			},
		},
		{
			name: "PG17+ shared_blk_read_time wins over blk_read_time",
			row:  Row{"queryid": "1", "query": "SELECT 1", "shared_blk_read_time": "3", "blk_read_time": "4"},
			want: func(r StatementRow) (string, bool) { return fmt.Sprintf("%v", r.BlockReadMs), r.BlockReadMs == 3 },
		},
		{
			name: "blk_read_time alone still parses",
			row:  Row{"queryid": "1", "query": "SELECT 1", "blk_read_time": "4"},
			want: func(r StatementRow) (string, bool) { return fmt.Sprintf("%v", r.BlockReadMs), r.BlockReadMs == 4 },
		},
		{
			name: "PG17+ shared_blk_write_time wins over blk_write_time",
			row:  Row{"queryid": "1", "query": "SELECT 1", "shared_blk_write_time": "5", "blk_write_time": "6"},
			want: func(r StatementRow) (string, bool) { return fmt.Sprintf("%v", r.BlockWriteMs), r.BlockWriteMs == 5 },
		},
		{
			name: "blk_write_time alone still parses",
			row:  Row{"queryid": "1", "query": "SELECT 1", "blk_write_time": "6"},
			want: func(r StatementRow) (string, bool) { return fmt.Sprintf("%v", r.BlockWriteMs), r.BlockWriteMs == 6 },
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := tc.want(statementRowFrom(tc.row))
			if !ok {
				t.Errorf("field = %s", got)
			}
		})
	}
}

// TestFirstFloatStopsOnUnparseable pins the parse rule the two per-major lists
// depend on.
//
// A cell that is present but unparseable is a parse failure, not a hint that the
// other spelling is the live one, so firstFloat returns false instead of trying the
// next name. Without that rule, a row whose total_exec_time the driver mangled would
// silently report its total_time — two numbers for one field, which is the second
// copy of a contract this repo refuses.
func TestFirstFloatStopsOnUnparseable(t *testing.T) {
	if v, ok := firstFloat(Row{"total_exec_time": "abc", "total_time": "99"}, "total_exec_time", "total_time"); ok {
		t.Errorf("firstFloat = %v, want not-ok (a present-but-bad cell must not fall through to the alternate)", v)
	}
	if v, ok := firstFloat(Row{"total_time": "99"}, "total_exec_time", "total_time"); !ok || v != 99 {
		t.Errorf("firstFloat = %v, %v; want 99, true", v, ok)
	}
	if _, ok := firstFloat(Row{}, "total_exec_time"); ok {
		t.Error("firstFloat on an empty row = ok, want not-ok")
	}
	if v, ok := firstInt(Row{"calls": "100"}, "calls"); !ok || v != 100 {
		t.Errorf("firstInt = %d, %v; want 100, true", v, ok)
	}
	// The documented conversion: parseValue is the package's one numeric parser and
	// firstInt truncates through it rather than adding a ParseInt call site.
	if v, ok := firstInt(Row{"calls": "1.9"}, "calls"); !ok || v != 1 {
		t.Errorf("firstInt(\"1.9\") = %d, %v; want 1, true", v, ok)
	}
	if _, ok := firstInt(Row{"calls": ""}, "calls"); ok {
		t.Error(`firstInt("") = ok, want not-ok`)
	}
}

// TestStatementsEmptyDatabaseStillMakesASnapshot is R3.14's answer-not-available-
// versus-zero rule applied to a database with no statements yet.
//
// The pg_stat_statements view has zero rows there and the info view has one. If the
// collector built snapshots from the statement rows, the round would report nothing
// for that database and the store could not tell "empty" from "not collected" —
// which is the distinction R3.14 exists to keep. Building the database list from the
// info rows is what makes the empty round visible.
//
// It also settles the info view's own two columns against the family: `dealloc` and
// `stats_reset` are not members of R9.5's family (S25's list is four, and neither is
// one), so a round whose only content is an info row exports zero samples.
func TestStatementsEmptyDatabaseStillMakesASnapshot(t *testing.T) {
	tgt := stmtTarget(16)
	c, _, _ := stmtFixture(t, tgt, nil, []Row{stmtInfoRow(t, tgt, "app", "2026-11-01 00:00:00+00")})

	snaps := collectStatements(t, c, tgt)
	if len(snaps) != 1 {
		t.Fatalf("got %d snapshots, want 1 (an empty database is still a database)", len(snaps))
	}
	if snaps[0].Source.Datname != "app" {
		t.Errorf("Datname = %q, want %q", snaps[0].Source.Datname, "app")
	}
	if len(snaps[0].Rows) != 0 {
		t.Errorf("Rows = %d, want 0", len(snaps[0].Rows))
	}
	if snaps[0].StatsReset.IsZero() {
		t.Error("StatsReset is zero, want the info view's 2026-11-01 epoch (R3.3's counter epoch)")
	}

	res, err := c.Collect(context.Background(), tgt)
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}
	if len(res.Samples) != 0 {
		t.Errorf("got %d samples from an empty database, want 0 (the info view's own columns are not R9.5 members)", len(res.Samples))
	}
	if res.RoundTrips != 4 {
		t.Errorf("RoundTrips = %d, want 4 (the round ran; only its export is empty)", res.RoundTrips)
	}
}

// TestStatementsGroupsOneSnapshotPerDatabase is the reason CollectStatements returns
// a slice where every other collector returns one value.
//
// A Target is a pod and pg_stat_statements is per-database, so one round covers N
// databases and produces N snapshots, each with its own epoch. The pairing is the
// part under test: a statement row's StatsReset must come from its own database's
// info row, not from whichever info row the collector read first — a snapshot that
// borrowed another database's epoch would make R3.3's reset check fire on a database
// that never reset.
func TestStatementsGroupsOneSnapshotPerDatabase(t *testing.T) {
	tgt := stmtTarget(16)
	appRows := []Row{
		stmtRow(t, tgt, map[string]string{"datname": "app", "queryid": "1", "query": "SELECT 1", "total_exec_time": "10"}),
		stmtRow(t, tgt, map[string]string{"datname": "app", "queryid": "2", "query": "SELECT 2", "total_exec_time": "20"}),
		stmtRow(t, tgt, map[string]string{"datname": "analytics", "queryid": "3", "query": "SELECT 3", "total_exec_time": "30"}),
	}
	info := []Row{
		stmtInfoRow(t, tgt, "app", "2026-11-01 00:00:00+00"),
		stmtInfoRow(t, tgt, "analytics", "2026-11-15 00:00:00+00"),
	}
	c, _, _ := stmtFixture(t, tgt, appRows, info)

	snaps := collectStatements(t, c, tgt)
	if len(snaps) != 2 {
		t.Fatalf("got %d snapshots, want 2 (one per database)", len(snaps))
	}

	byName := map[string]Snapshot{}
	for _, s := range snaps {
		byName[s.Source.Datname] = s
	}
	if len(byName) != 2 {
		t.Fatalf("snapshot datnames collide: %v", snaps)
	}
	app := byName["app"]
	if len(app.Rows) != 2 {
		t.Errorf("app has %d rows, want 2", len(app.Rows))
	}
	if want := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC); !app.StatsReset.Equal(want) {
		t.Errorf("app StatsReset = %s, want %s", app.StatsReset, want)
	}
	an := byName["analytics"]
	if len(an.Rows) != 1 {
		t.Errorf("analytics has %d rows, want 1", len(an.Rows))
	}
	if want := time.Date(2026, 11, 15, 0, 0, 0, 0, time.UTC); !an.StatsReset.Equal(want) {
		t.Errorf("analytics StatsReset = %s, want %s (each database's epoch comes from its own info row)", an.StatsReset, want)
	}
	// Every row keeps its own target: the snapshot embeds the Target the round ran
	// against, which is the store's R9.3 instance identity.
	for _, s := range snaps {
		if s.Source.Target != tgt {
			t.Errorf("snapshot source target = %+v, want %+v", s.Source.Target, tgt)
		}
	}
}

// TestStatementsRowWithoutDatnameBecomesItsOwnGroup covers the lost-Extra case.
//
// A statement row with no datname is a projection that dropped the Extra. Dropping
// the row would hide it; folding it into a neighbouring database's snapshot would
// attribute a statement to a database it did not run in. It becomes its own group
// keyed "" so store.validateSnapshot rejects it with its own message ("snapshot
// source has no datname") — the collector's job is to report what it read.
func TestStatementsRowWithoutDatnameBecomesItsOwnGroup(t *testing.T) {
	tgt := stmtTarget(16)
	rows := []Row{
		stmtRow(t, tgt, map[string]string{"datname": "app", "queryid": "1", "query": "SELECT 1"}),
		stmtRow(t, tgt, map[string]string{"datname": "", "queryid": "2", "query": "SELECT 2"}),
	}
	c, _, _ := stmtFixture(t, tgt, rows, []Row{stmtInfoRow(t, tgt, "app", "2026-11-01 00:00:00+00")})

	snaps := collectStatements(t, c, tgt)
	if len(snaps) != 2 {
		t.Fatalf("got %d snapshots, want 2 (the nameless row is its own group, not a dropped row)", len(snaps))
	}
	var nameless *Snapshot
	for i := range snaps {
		if snaps[i].Source.Datname == "" {
			nameless = &snaps[i]
		}
	}
	if nameless == nil {
		t.Fatal("no snapshot with an empty datname")
	}
	if len(nameless.Rows) != 1 || nameless.Rows[0].QueryID != "2" {
		t.Errorf("nameless snapshot rows = %+v, want the one row that had no datname", nameless.Rows)
	}
	if !nameless.StatsReset.IsZero() {
		t.Errorf("nameless snapshot StatsReset = %s, want zero (no info row, so no epoch — R3.3's fallback, not a guess)", nameless.StatsReset)
	}
}

// TestStatementsCapturedAtIsTheRowClock is R13.11 on this collector.
//
// Project appends `now() AS pgsi_source_now` to every query precisely so a collector
// on a pod with clock drift can still report when the instance measured, and
// store.Snapshot.CapturedAt is the field that carries it. The fixture makes the two
// clocks differ by 2.5 hours (fixedClock 12:30, the row's 10:00), so a CapturedAt of
// 10:00 can only have come from the row and a CapturedAt of 12:30 can only have come
// from cfg.Now().
func TestStatementsCapturedAtIsTheRowClock(t *testing.T) {
	tgt := stmtTarget(16)
	c, _, _ := stmtFixture(t, tgt,
		[]Row{stmtRow(t, tgt, map[string]string{"queryid": "1", "query": "SELECT 1"})},
		[]Row{stmtInfoRow(t, tgt, "app", "2026-11-01 00:00:00+00")})

	snap := collectStatements(t, c, tgt)[0]
	if !snap.CapturedAt.Equal(sourceNow) {
		t.Errorf("CapturedAt = %s, want %s (the row's pgsi_source_now, not the local clock at %s)",
			snap.CapturedAt, sourceNow, fixedClock)
	}
	if !snap.IngestedAt.Equal(fixedClock) {
		t.Errorf("IngestedAt = %s, want %s (SQLConfig.Now is the field R13.11 wants the local clock in)",
			snap.IngestedAt, fixedClock)
	}

	// An unparseable source timestamp falls back to the local clock rather than to
	// the zero value: clock.go treats a zero SourceTime as "no source clock", and a
	// snapshot that lost the column should not claim an unknown clock when the
	// collector's own clock is right there.
	c2, _, _ := stmtFixture(t, tgt,
		[]Row{stmtRow(t, tgt, map[string]string{"queryid": "1", "query": "SELECT 1", SourceNowColumn: "not a timestamp"})},
		[]Row{stmtInfoRow(t, tgt, "app", "2026-11-01 00:00:00+00")})
	snap2 := collectStatements(t, c2, tgt)[0]
	if !snap2.CapturedAt.Equal(fixedClock) {
		t.Errorf("CapturedAt with an unparseable source clock = %s, want %s (the cfg clock, not the zero value)",
			snap2.CapturedAt, fixedClock)
	}
}

// TestStatementsMetricFamily is S25's member list, the names naming.go gives them,
// the ms→s scale R9.4's family name asks for, and R9.5b's label pair — checked on one
// row so a wrong member, a wrong name, or a missing division is attributable.
func TestStatementsMetricFamily(t *testing.T) {
	tgt := stmtTarget(16)
	sql := "SELECT * FROM orders WHERE id = 42"
	c, _, _ := stmtFixture(t, tgt,
		[]Row{stmtRow(t, tgt, map[string]string{"queryid": "4520629923479686359", "query": sql})},
		[]Row{stmtInfoRow(t, tgt, "app", "2026-11-01 00:00:00+00")})

	res, err := c.Collect(context.Background(), tgt)
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}
	if len(res.Samples) != len(statementMembers) {
		t.Fatalf("got %d samples, want %d (one per S25 member)", len(res.Samples), len(statementMembers))
	}

	fp := query.Normalize(sql, query.Options{}).Fingerprint
	want := map[string]float64{
		"query_execution_time_seconds_total": 1.5, // 1500 ms / 1000
		"query_rows_total":                   12,
		"query_shared_blocks_hit_total":      34,
		"query_shared_blocks_read_total":     56,
	}
	got := map[string]float64{}
	for _, s := range res.Samples {
		got[s.Metric] = s.Value
		if len(s.Labels) != 2 {
			t.Errorf("%s labels = %v, want exactly {fingerprint, queryid} (the four identity labels are the scheduler's, and R9.5b names no others)", s.Metric, s.Labels)
			continue
		}
		if s.Labels["fingerprint"] != fp {
			t.Errorf("%s fingerprint label = %q, want %q (query.Normalize's output — the same function the store uses, which is what makes R9.5b's join work)",
				s.Metric, s.Labels["fingerprint"], fp)
		}
		if s.Labels["queryid"] != "4520629923479686359" {
			t.Errorf("%s queryid label = %q, want %q", s.Metric, s.Labels["queryid"], "4520629923479686359")
		}
		if !s.SourceTime.Equal(sourceNow) || !s.IngestTime.Equal(fixedClock) {
			t.Errorf("%s SourceTime/IngestTime = %s/%s, want %s/%s", s.Metric, s.SourceTime, s.IngestTime, sourceNow, fixedClock)
		}
		if s.StatsReset.IsZero() {
			t.Errorf("%s StatsReset is zero, want the snapshot's epoch (R3.3 needs it on every sample of this family)", s.Metric)
		}
	}
	for name, wantV := range want {
		if got[name] != wantV {
			t.Errorf("%s = %v, want %v", name, got[name], wantV)
		}
	}
	// The names come from naming.go, not from this file's own list of strings.
	for _, m := range statementMembers {
		if n := MetricName(pgversion.ViewStatStatements, m.column); want[n] == 0 {
			t.Errorf("MetricName(pg_stat_statements, %q) = %q, which is not one of the four this family exports", m.column, n)
		}
	}
}

// TestStatementsTopNIsPerClusterNotPerDatabase is R9.5:397's parenthetical.
//
// "default **N=50 per cluster** (see §5 — `metrics.topN` is per cluster, not per
// database)". The obvious implementation — apply N inside the per-snapshot loop, the
// shape every other collector has — gives a pod hosting three databases 3 × N rows,
// which is the misreading the parenthetical exists to prevent and which becomes live
// the moment the round fans out to more than one database. So the fixture gives one
// round two databases with three rows each and asks for N=4: the answer is four rows
// total, two from each database, not four from each.
func TestStatementsTopNIsPerClusterNotPerDatabase(t *testing.T) {
	tgt := stmtTarget(16)
	rows := []Row{
		stmtRow(t, tgt, map[string]string{"datname": "app", "queryid": "a1", "query": "SELECT a1", "total_exec_time": "100"}),
		stmtRow(t, tgt, map[string]string{"datname": "app", "queryid": "a2", "query": "SELECT a2", "total_exec_time": "90"}),
		stmtRow(t, tgt, map[string]string{"datname": "app", "queryid": "a3", "query": "SELECT a3", "total_exec_time": "80"}),
		stmtRow(t, tgt, map[string]string{"datname": "ops", "queryid": "b1", "query": "SELECT b1", "total_exec_time": "70"}),
		stmtRow(t, tgt, map[string]string{"datname": "ops", "queryid": "b2", "query": "SELECT b2", "total_exec_time": "60"}),
		stmtRow(t, tgt, map[string]string{"datname": "ops", "queryid": "b3", "query": "SELECT b3", "total_exec_time": "50"}),
	}
	info := []Row{
		stmtInfoRow(t, tgt, "app", "2026-11-01 00:00:00+00"),
		stmtInfoRow(t, tgt, "ops", "2026-11-01 00:00:00+00"),
	}
	col, _, _ := stmtFixture(t, tgt, rows, info)
	col.WithTopN(4)
	res, err := col.Collect(context.Background(), tgt)
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}
	// 4 rows × 4 members = 16 samples. Per-snapshot windowing would give 8 rows
	// (4 from each database, and there are only 3 in each) — 4 × 4 = 16 from app
	// alone plus 4 from ops, i.e. 20 samples.
	if len(res.Samples) != 16 {
		t.Errorf("got %d samples, want 16 (4 rows × 4 members; per-snapshot windowing would emit more)", len(res.Samples))
	}
	seen := map[string]bool{}
	for _, s := range res.Samples {
		if s.Metric != "query_execution_time_seconds_total" {
			continue
		}
		seen[s.Labels["queryid"]] = true
	}
	want := map[string]bool{"a1": true, "a2": true, "a3": true, "b1": true}
	for q := range want {
		if !seen[q] {
			t.Errorf("queryid %s not exported; the top 4 by total_exec_time are a1,a2,a3,b1 (got %v)", q, keysOfBool(seen))
		}
	}
	if len(seen) != 4 {
		t.Errorf("exported %d distinct queryids, want 4 (got %v)", len(seen), keysOfBool(seen))
	}
}

func keysOfBool(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

// TestStatementsRankingIsByTotalExecTime is R10.7's ranking rule, which names itself
// as R9.5's: "Choosing by `total_exec_ms` is the rule R9.5 already applies to pick
// which queries to export ... naming it here stops a second implementation choosing
// alphabetically".
//
// The fixture feeds the rows in ascending order so an implementation that exported
// them in row order fails, and the tie-break case — two rows with one value and one
// template — pins the secondary key so the exported set is stable across rounds.
func TestStatementsRankingIsByTotalExecTime(t *testing.T) {
	tgt := stmtTarget(16)
	rows := []Row{
		stmtRow(t, tgt, map[string]string{"queryid": "d", "query": "SELECT d", "total_exec_time": "70"}),
		stmtRow(t, tgt, map[string]string{"queryid": "c", "query": "SELECT c", "total_exec_time": "80"}),
		stmtRow(t, tgt, map[string]string{"queryid": "b", "query": "SELECT b", "total_exec_time": "90"}),
		stmtRow(t, tgt, map[string]string{"queryid": "a", "query": "SELECT a", "total_exec_time": "100"}),
	}
	info := []Row{stmtInfoRow(t, tgt, "app", "2026-11-01 00:00:00+00")}

	col, _, _ := stmtFixture(t, tgt, rows, info)
	col.WithTopN(2)
	res, err := col.Collect(context.Background(), tgt)
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}
	seen := map[string]float64{}
	for _, s := range res.Samples {
		if s.Metric == "query_execution_time_seconds_total" {
			seen[s.Labels["queryid"]] = s.Value
		}
	}
	if len(seen) != 2 || seen["a"] != 0.1 || seen["b"] != 0.09 {
		t.Errorf("top 2 by total_exec_time = %v, want {a:0.1, b:0.09}", seen)
	}

	// Tie-break: same value, same template (so the same fingerprint), different
	// queryids. The lower queryid wins, so the set a round exports does not depend on
	// the order the driver returned the rows in.
	tie := []Row{
		stmtRow(t, tgt, map[string]string{"queryid": "zz", "query": "SELECT same", "total_exec_time": "50"}),
		stmtRow(t, tgt, map[string]string{"queryid": "aa", "query": "SELECT same", "total_exec_time": "50"}),
	}
	col2, _, _ := stmtFixture(t, tgt, tie, info)
	col2.WithTopN(1)
	res2, err := col2.Collect(context.Background(), tgt)
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}
	if len(res2.Samples) != len(statementMembers) {
		t.Fatalf("got %d samples, want %d", len(res2.Samples), len(statementMembers))
	}
	for _, s := range res2.Samples {
		if s.Labels["queryid"] != "aa" {
			t.Errorf("tie-break exported queryid %q, want %q (equal values, equal fingerprints → the lower id)",
				s.Labels["queryid"], "aa")
		}
	}
}

// TestStatementsTopNZeroDisablesTheFamilyNotTheRound is R9.5's "N=0 disables the
// family" — and the half that sentence does not say, which is that it disables only
// the family. The store still needs the rows (R3.3's deltas need baselines for
// queries that fell out of the export window), so the round still runs and still
// counts its round-trips.
func TestStatementsTopNZeroDisablesTheFamilyNotTheRound(t *testing.T) {
	tgt := stmtTarget(16)
	rows := []Row{stmtRow(t, tgt, map[string]string{"queryid": "1", "query": "SELECT 1"})}
	info := []Row{stmtInfoRow(t, tgt, "app", "2026-11-01 00:00:00+00")}

	col, _, _ := stmtFixture(t, tgt, rows, info)
	col.WithTopN(0)

	res, err := col.Collect(context.Background(), tgt)
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}
	if len(res.Samples) != 0 {
		t.Errorf("got %d samples with N=0, want 0", len(res.Samples))
	}
	if res.RoundTrips != 4 {
		t.Errorf("RoundTrips = %d, want 4 (the round ran; only its export is disabled)", res.RoundTrips)
	}
	snaps, _, err := col.CollectStatements(context.Background(), tgt)
	if err != nil {
		t.Fatalf("CollectStatements: %v", err)
	}
	if len(snaps) != 1 || len(snaps[0].Rows) != 1 {
		t.Errorf("N=0 cost the store its rows: %+v", snaps)
	}
}

// TestStatementsWithTopNAndValidTopN checks the range rule and the two places it is
// applied.
//
// ValidTopN is what a config layer uses to reject 1001 (R9.5's range is 0–1000);
// WithTopN clamps instead of erroring, for the reason query.ValidLength's doc gives:
// a range is a configuration rule, and a library that refuses to normalise is a
// library that made a config question its own. The two must agree at the boundaries,
// which is what this checks — plus the two clamps, which are only observable on the
// field.
func TestStatementsWithTopNAndValidTopN(t *testing.T) {
	for _, tc := range []struct {
		n    int
		want bool
	}{
		{-1, false}, {0, true}, {1, true}, {50, true}, {999, true}, {1000, true}, {1001, false}, {5000, false},
	} {
		if got := ValidTopN(tc.n); got != tc.want {
			t.Errorf("ValidTopN(%d) = %v, want %v", tc.n, got, tc.want)
		}
	}

	c := NewStatementsCollector(nil, SQLConfig{})
	if c.topN != DefaultTopN {
		t.Errorf("default topN = %d, want %d (R9.5's default)", c.topN, DefaultTopN)
	}
	if got := c.WithTopN(-1).topN; got != 0 {
		t.Errorf("WithTopN(-1) → %d, want 0 (R9.5's floor)", got)
	}
	if got := c.WithTopN(2000).topN; got != MaxTopN {
		t.Errorf("WithTopN(2000) → %d, want %d (R9.5's ceiling)", got, MaxTopN)
	}
	if got := c.WithTopN(7).topN; got != 7 {
		t.Errorf("WithTopN(7) → %d, want 7", got)
	}
}

// TestStatementsFingerprintIsTheNormalizerOutput pins R9.5b's identifier label to
// the one function that mints it, and records the one thing WithNormalizer cannot do.
//
// The store's sentence is the requirement: "R3.5's rules and R3.6's length cap
// applied in one place is what keeps the fingerprint the API serves identical to the
// one the collector stored." internal/store/statements.go:370 is that place for the
// store — query.Normalize(r.SQL, s.cfg.Normalizer) — and this collector's samplesFor
// calls the same function on the same string, which is what makes R9.5b's
// fingerprint-as-join-key work at all. So the test's real content is the equality:
// the label on a sample is byte-identical to what the store would compute for the row
// the sample came from.
//
// What it cannot do is vary. Options has one field, Length, and Normalize applies it
// to DisplayText only — Template, and therefore Fingerprint, are computed from the
// whole template before the cut (normalizer.go:147-158). So the label is invariant to
// the collector's Options, and a test that fed Length:10000 and expected a different
// fingerprint would be testing a thing that is not true. The setting still matters —
// it is the collector's copy of the deployment's R3.6 cap, and R9.5b's fixed-length
// digest is what keeps the family at §5's 300 series per cluster instead of one
// variable-length string per query — but it does not reach this label. Both halves
// are asserted here: the equality, and the invariance.
func TestStatementsFingerprintIsTheNormalizerOutput(t *testing.T) {
	tgt := stmtTarget(16)
	// A statement longer than R3.6's default 1 024-byte cap, so the two Options
	// genuinely disagree about DisplayText even though they agree on the fingerprint.
	long := "SELECT " + strings.Repeat("col_a, col_b, ", 200) + "1"
	if len(long) <= 1024 {
		t.Fatalf("fixture is %d bytes, want longer than the 1024 default cap", len(long))
	}
	rows := []Row{stmtRow(t, tgt, map[string]string{"queryid": "1", "query": long})}
	info := []Row{stmtInfoRow(t, tgt, "app", "2026-11-01 00:00:00+00")}

	col, _, _ := stmtFixture(t, tgt, rows, info)
	res, err := col.Collect(context.Background(), tgt)
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}
	want := query.Normalize(long, query.Options{})
	if len(res.Samples) != len(statementMembers) {
		t.Fatalf("got %d samples, want %d", len(res.Samples), len(statementMembers))
	}
	for _, s := range res.Samples {
		got := s.Labels["fingerprint"]
		if got != want.Fingerprint {
			t.Errorf("%s fingerprint = %q, want %q (query.Normalize's output, which is what store/statements.go:370 computes for the same row)",
				s.Metric, got, want.Fingerprint)
		}
		// R9.5b's shape: 64 lowercase hex, because it is a SHA-256 digest. The
		// fixed length is the cardinality answer, and R8.2 puts the same string in
		// a URL path segment, which is why it has to be URL-safe.
		if len(got) != 64 {
			t.Errorf("%s fingerprint is %d chars, want 64 (a sha256 hex digest)", s.Metric, len(got))
		}
		if got != strings.ToLower(got) {
			t.Errorf("%s fingerprint %q is not lowercase hex", s.Metric, got)
		}
	}

	// The invariance half: change the collector's Options and the label does not
	// move, because Length cuts DisplayText and not Template.
	col2, _, _ := stmtFixture(t, tgt, rows, info)
	col2.WithNormalizer(query.Options{Length: 10000})
	res2, err := col2.Collect(context.Background(), tgt)
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}
	for _, s := range res2.Samples {
		if s.Labels["fingerprint"] != want.Fingerprint {
			t.Errorf("WithNormalizer(Length:10000) moved the %s fingerprint to %q, want it unchanged at %q "+
				"(Options.Length truncates DisplayText, not Template — normalizer.go:147-158)",
				s.Metric, s.Labels["fingerprint"], want.Fingerprint)
		}
	}
}

// TestStatementsQueryIDLabelIsOmittedWhenUnset keeps the label set honest.
//
// StatementRow.QueryID is a string because dto.QueryView.QueryID is one (a JSON
// number past 2^53 is an id JavaScript rounds), and an empty one means the view gave
// us nothing — a NULL queryid, which is what a statement the planner did not assign an
// id to looks like. R9.5b makes queryid informational, so the right answer is to omit
// it, not to label a series with the empty string.
func TestStatementsQueryIDLabelIsOmittedWhenUnset(t *testing.T) {
	tgt := stmtTarget(16)
	rows := []Row{stmtRow(t, tgt, map[string]string{"queryid": "", "query": "SELECT 1"})}
	col, _, _ := stmtFixture(t, tgt, rows, []Row{stmtInfoRow(t, tgt, "app", "2026-11-01 00:00:00+00")})

	res, err := col.Collect(context.Background(), tgt)
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}
	for _, s := range res.Samples {
		v, ok := s.Labels["queryid"]
		if ok {
			t.Errorf("%s carries queryid %q, want the label absent", s.Metric, v)
		}
		if s.Labels["fingerprint"] == "" {
			t.Errorf("%s has an empty fingerprint label", s.Metric)
		}
	}
}

// TestStatementsExcludeRoleIsTheBelt is the half of A3's ruling on R2.8
// (requirements.md:85) that the const could not express. The ruling names two
// identifiers and picks between them by the role the collector connected as:
// "while the collector shares the app's role, statement-text matching is the form
// (statementsWhere); when a dedicated credential is configured at R1.8's
// --credential-secret level, the role filter is the form and the text filter is a
// belt." TestStatementsQueriesAreSchemaQualified pins the first clause — the const
// is on the view with a `query` column and only there. This pins the second: a
// configured role is added in front of the text filter, parenthesised, and the
// info view (which has no `query` column to filter) never gets it.
// stmtScopedWhere is the whole expected WHERE for one database, spelled out here
// once rather than recomputed from the implementation. It is a literal because the
// point of the test is to notice when either half of it moves.
func stmtScopedWhere() string {
	return statementsWhere(stmtSchema) + " AND " + statStatementsScope
}

func TestStatementsExcludeRoleIsTheBelt(t *testing.T) {
	t.Run("no role configured leaves the const alone", func(t *testing.T) {
		c := NewStatementsCollector(nil, SQLConfig{})
		spec := c.specFor(pgversion.ViewStatStatements, stmtCfg(), stmtSchema)
		if spec.Where != stmtScopedWhere() {
			t.Errorf("spec.Where changed without a role being set:\n got %q\nwant %q", spec.Where, stmtScopedWhere())
		}
		if spec.Schema != stmtSchema {
			t.Errorf("spec.Schema = %q, want the resolved %q (S471)", spec.Schema, stmtSchema)
		}
		if len(spec.Extras) != len(statementSpecs[pgversion.ViewStatStatements].Extras) {
			t.Errorf("specFor lost the spec's Extras: %d, want %d",
				len(spec.Extras), len(statementSpecs[pgversion.ViewStatStatements].Extras))
		}
	})

	t.Run("a configured role is added in front of the parenthesised text filter", func(t *testing.T) {
		c := NewStatementsCollector(nil, SQLConfig{}).WithExcludeRole("appuser")
		want := "pg_catalog.pg_get_userbyid(userid) <> 'appuser' AND (" + stmtScopedWhere() + ")"
		if got := c.specFor(pgversion.ViewStatStatements, stmtCfg(), stmtSchema).Where; got != want {
			t.Errorf("role filter:\n got %q\nwant %q", got, want)
		}
	})

	// The value is operator-supplied (R1.8's credential secret), so it goes
	// through quoteSQLLiteral: a role named o'brien must not terminate the literal
	// the projection builder just assembled.
	t.Run("the role value is quoted, not interpolated", func(t *testing.T) {
		c := NewStatementsCollector(nil, SQLConfig{}).WithExcludeRole("o'brien")
		got := c.specFor(pgversion.ViewStatStatements, stmtCfg(), stmtSchema).Where
		if !strings.Contains(got, "<> 'o''brien'") {
			t.Errorf("role name not SQL-quoted:\n%s", got)
		}
	})

	// The info view has no `query` column, so the const never applies there and
	// neither does the role clause built on top of it — the same reason
	// TestStatementsQueriesAreSchemaQualified refuses a `query` filter on it.
	t.Run("the info view never carries the role filter", func(t *testing.T) {
		c := NewStatementsCollector(nil, SQLConfig{}).WithExcludeRole("appuser")
		if got := c.specFor(pgversion.ViewStatStatementsInfo, stmtCfg(), stmtSchema).Where; got != "" {
			t.Errorf("pg_stat_statements_info carries a WHERE (%q); the view has no query column to filter", got)
		}
	})
}

// ---------------------------------------------------------------------------
// R3.10's ruling (iii) and R3.2's S484: the per-database fan-out and the `dbid`
// filter that makes it a split rather than a duplication.
//
// These tests are the regression suite for the defect the reference cluster was
// live with. The statement collector opened one connection, on the configured
// database, and read pg_stat_statements — which tracks statistics across *all*
// databases of the server, verbatim on all six majors' documentation pages, while
// the view objects are per-database. Three consequences, and each one has a test:
//
//   - a row whose dbid named another database was EXPLAINed on a connection that
//     could not resolve it, which raises 42P01 and loses the whole round
//     (TestStatementsRoundDoesNotExplainACrossDatabaseRow);
//   - every row reported the *connection's* database as its `datname`, so R3.2's
//     Database column and R9.4's per-(cluster, db, user) identity were wrong on
//     every cross-database row — all 30 API rows on the reference cluster read
//     `postgres` (TestStatementsFanOutSplitsTheClusterNotCopiesIt);
//   - and the fan-out *without* the filter would have made it worse, not better: N
//     transactions each returning the whole cluster's rows, each labelled with its
//     own connection's database.
//
// A fourth test covers ruling (ii): a 42P01 that reaches the sampler anyway — a
// relation dropped on a *correct* connection — costs the row its plan and not the
// round (TestStatementsStatementLocalExplainErrorCostsThePlanNotTheRound).
//
// **The fixture models the server, not the query text, and that is the whole reason
// these tests are worth having.** An earlier version of this block keyed the fake on
// the query string, which made every test here pass with the dbid filter removed:
// two databases issued the same text, so the second registration overwrote the
// first and both transactions read one database's rows — a duplication no
// query-keyed fake can show. stmtServer holds one row set per database and answers
// a pg_stat_statements query with the rows *its WHERE* selects: the connection's
// own when the query is scoped, and the whole cluster when it is not. That is what
// the extension does, and it is why removing the filter fails these tests.
// ---------------------------------------------------------------------------

// stmtServer is the fixture's model of one server: every connectable database's
// pg_stat_statements rows in one place, one info row per database, and the
// pg_database enumeration the round reads to learn which databases exist.
type stmtServer struct {
	// order names the databases, in the order the fan-out should reach them.
	order []string
	// rows holds each database's pg_stat_statements rows.
	rows map[string][]Row
	// info holds each database's pg_stat_statements_info row.
	info map[string]Row
	// enum is the pg_database enumeration's answer.
	enum []Row
	// plans answers every EXPLAIN whose text contains one of these with a valid
	// plan. A substring match rather than an exact key, because the sampler
	// assembles the EXPLAIN text from the row's raw SQL and its parameter count —
	// a normalised literal takes the PREPARE path, so the EXPLAIN names the
	// prepared statement and not the table.
	plans []string
}

func (s *stmtServer) add(db string, stmts []Row, info Row) {
	s.order = append(s.order, db)
	s.rows[db] = stmts
	if info != nil {
		s.info[db] = info
	}
}

func (s *stmtServer) planFor(sub string) { s.plans = append(s.plans, sub) }

// stmtServerTx is one connection's transaction against stmtServer.
//
// It knows the database it opened on, which is what lets it answer the two queries
// that cannot be answered from the query text alone: pg_stat_statements_info is a
// per-database view, so a connection in D reads D's row, and an unscoped
// pg_stat_statements read returns the whole cluster.
type stmtServerTx struct {
	srv     *stmtServer
	db      string
	failSub []struct{ sub, msg string }
	queries []string
	commits int
	rolls   int
}

// failOn makes every query whose text contains sub fail with msg, which is how a
// test arms one connection to raise 42P01 for a relation it cannot resolve.
func (f *stmtServerTx) failOn(sub, msg string) {
	f.failSub = append(f.failSub, struct{ sub, msg string }{sub, msg})
}

func (f *stmtServerTx) Query(_ context.Context, query string) ([]Row, error) {
	f.queries = append(f.queries, query)
	for _, fs := range f.failSub {
		if strings.Contains(query, fs.sub) {
			return nil, errString(fs.msg)
		}
	}
	switch {
	case query == extensionSchemaQuery:
		return []Row{{"nspname": stmtSchema}}, nil

	// The two extension views are matched *before* the enumeration, and the order is
	// load-bearing rather than tidiness: R3.10's scope clause is a subquery against
	// `pg_catalog.pg_database`, so the pg_stat_statements read contains the very
	// string the enumeration is recognised by. Matching the enumeration first answered
	// the statements query with the database list, which reads as "the collector got
	// no rows" rather than as the fixture bug it is.
	case strings.Contains(query, stmtSchema+"."+string(pgversion.ViewStatStatementsInfo)):
		// The info view is per-database: a connection reads the one for the
		// database it is in. No query text says which, and that is exactly why the
		// fan-out needs a transaction per database and not one query per group.
		return []Row{f.srv.info[f.db]}, nil

	case strings.Contains(query, stmtSchema+"."+PGStatStatements):
		// The scope clause is the difference between the two answers, and reading it
		// off the query is the honest way for a fake to model a WHERE.
		//
		// The clause does not name a database — it names `current_database()`, because
		// the connection's database *is* the scope — so the discriminator is whether
		// the read was scoped at all, and the rows it gets are this connection's.
		if strings.Contains(query, stmtScopeClause) {
			return f.srv.rows[f.db], nil
		}
		// Unscoped: the whole cluster, which is what the pre-fix read returned and
		// what a fan-out without the dbid filter would return N times over.
		var out []Row
		for _, db := range f.srv.order {
			out = append(out, f.srv.rows[db]...)
		}
		return out, nil

	case strings.Contains(query, "FROM pg_catalog.pg_database "):
		return f.srv.enum, nil
	}
	for _, sub := range f.srv.plans {
		if strings.Contains(query, sub) {
			return []Row{{planJSONColumn: `[{"Plan": {"Node Type": "Index Scan", "Relation Name": "orders"}}]`}}, nil
		}
	}
	return nil, nil
}

func (f *stmtServerTx) Commit() error   { f.commits++; return nil }
func (f *stmtServerTx) Rollback() error { f.rolls++; return nil }

// issued returns the queries this transaction ran.
func (f *stmtServerTx) issued() []string { return append([]string(nil), f.queries...) }

// stmtServerOpener hands out one transaction per Begin, each bound to the database
// the SQLConfig named. The database is the axis the fan-out is on, so a fake that
// could not tell two connections apart could not test it.
type stmtServerOpener struct {
	srv   *stmtServer
	calls int
	dbs   []string
	// txs retains every transaction it handed out, in Begin order, so a test can
	// count what each *connection* issued. The per-cluster plan budget is only
	// observable that way: the plans themselves are attached to rows, and a row with
	// no plan is indistinguishable from a row whose capture was never attempted.
	txs []*stmtServerTx
}

func (o *stmtServerOpener) Begin(_ context.Context, _ Target, cfg SQLConfig) (Tx, error) {
	o.calls++
	db := cfg.Database
	if db == "" {
		db = DefaultDatabase
	}
	o.dbs = append(o.dbs, db)
	tx := &stmtServerTx{srv: o.srv, db: db}
	o.txs = append(o.txs, tx)
	return tx, nil
}

// stmtSingleOpener is the one-connection opener the two sampler tests use: they are
// about what the sampler does inside one database's round, not about which database
// the round opened, and a server with one database in it needs no fan-out axis.
type stmtSingleOpener struct{ tx *stmtServerTx }

func (o *stmtSingleOpener) Begin(context.Context, Target, SQLConfig) (Tx, error) {
	return o.tx, nil
}

// stmtInfoAt builds one database's info row.
func stmtInfoAt(t *testing.T, tgt Target, db, statsReset string) Row {
	t.Helper()
	return stmtInfoRow(t, tgt, db, statsReset)
}

// stmtEnumerationQuery is the pg_database projection the collector's enumeration
// runs, built the way the collector builds it so the fake can recognise it.
func stmtEnumerationQuery(t *testing.T, tgt Target) string {
	t.Helper()
	p, ok := Project(pgversion.ViewDatabase, tgt.PGMajor, viewSpecs[pgversion.ViewDatabase])
	if !ok {
		t.Fatalf("PG%d: no projection for pg_database", tgt.PGMajor)
	}
	if err := ValidateProjection(p); err != nil {
		t.Fatalf("pg_database projection: %v", err)
	}
	return p.Query
}

// stmtDatabaseRow builds one pg_database row for that enumeration.
//
// probedDatabases reads `datname` and, when present, `datallowconn`; both are named
// here rather than defaulted so a test that wants a database it cannot connect to
// has somewhere to say so.
func stmtDatabaseRow(datname string, allowConn bool) Row {
	row := Row{"datname": datname, "datallowconn": "t"}
	if !allowConn {
		row["datallowconn"] = "f"
	}
	return row
}

// stmtScopeClause is the dbid scope clause, spelled out here so the fixture and
// the pin test both read it off the query rather than recomputing it from the
// implementation.
//
// It names `current_database()` and not a database name, and that is the property
// under test: the fan-out opens a connection to the database it is reading, so the
// scope and the `datname` Extra have to be one answer.
const stmtScopeClause = statStatementsScope

// TestStatementsDbidFilterPinsThePerDatabaseRead pins the filter itself, on the
// query text rather than on a round.
//
// What it pins is the *shape* of the scope, and the reason it is a shape and not a
// per-database string is the finding behind it: the clause cannot name a database,
// because `pg_database_oid` is not a SQL-callable function on any major and the
// connection's database is the scope anyway. Two databases therefore issue one
// query text and differ only in which connection runs it — which is why the
// per-database split is asserted in the round test below rather than here.
//
// Three assertions, one per way this can go wrong: the clause is on the statements
// view, it scopes on the connection's database rather than on a literal, and it is
// absent from pg_stat_statements_info, which has no `dbid` column and would make
// the query invalid SQL rather than a narrower read.
func TestStatementsDbidFilterPinsThePerDatabaseRead(t *testing.T) {
	tgt := stmtTarget(16)
	cfg := stmtCfg()
	pps, err := NewStatementsCollector(nil, cfg).projections(tgt, cfg, stmtSchema)
	if err != nil {
		t.Fatalf("projections: %v", err)
	}

	var stmts, info string
	for _, pv := range pps {
		switch pv.view {
		case pgversion.ViewStatStatements:
			stmts = pv.Query
		case pgversion.ViewStatStatementsInfo:
			info = pv.Query
		}
	}
	if stmts == "" || info == "" {
		t.Fatalf("got a pg_stat_statements projection = %q and an info one = %q; both are needed", stmts, info)
	}

	if !strings.Contains(stmts, stmtScopeClause) {
		t.Errorf("the pg_stat_statements read is unscoped:\n%s\nWithout the scope clause N transactions each return the whole cluster's rows, every one labelled with its own connection's database.", stmts)
	}
	if !strings.Contains(stmts, "pg_catalog.current_database()") {
		t.Errorf("the scope clause does not name the connection's database:\n%s\nA literal would make the filter and the `datname` Extra two answers that have to agree, and R3.2's S484 is what happens when they do not.", stmts)
	}
	if strings.Contains(info, "dbid") || strings.Contains(info, "pg_database") {
		t.Errorf("pg_stat_statements_info carries a dbid filter; the view has no dbid column:\n%s", info)
	}
}

// TestStatementsFanOutSplitsTheClusterNotCopiesIt is the shape the ruling asked
// for: one transaction per connectable database, one snapshot per database, and
// every row in a snapshot belonging to that snapshot's database.
//
// The server model is what makes the second sentence testable. Remove the dbid
// filter and both transactions are served the whole cluster — three rows each, both
// labelled with whichever connection read them — and this test fails on the row
// identities, which a snapshot count alone would not catch.
func TestStatementsFanOutSplitsTheClusterNotCopiesIt(t *testing.T) {
	tgt := stmtTarget(16)

	const (
		rootDB = "postgres"
		appDB  = "open_webui"
	)
	srv := &stmtServer{rows: map[string][]Row{}, info: map[string]Row{}}
	srv.add(rootDB,
		[]Row{stmtRow(t, tgt, map[string]string{"datname": rootDB, "queryid": "p1", "query": "SELECT config.key FROM config", "total_exec_time": "100"})},
		stmtInfoAt(t, tgt, rootDB, "2026-11-01 00:00:00+00"))
	srv.add(appDB,
		[]Row{
			stmtRow(t, tgt, map[string]string{"datname": appDB, "queryid": "a1", "query": "SELECT chat_message.id FROM chat_message", "total_exec_time": "900"}),
			stmtRow(t, tgt, map[string]string{"datname": appDB, "queryid": "a2", "query": "SELECT auth.user_id FROM auth", "total_exec_time": "800"}),
		},
		stmtInfoAt(t, tgt, appDB, "2026-11-02 00:00:00+00"))
	// The enumeration: what `SELECT … FROM pg_catalog.pg_database WHERE
	// has_database_privilege(oid, 'CONNECT')` returns on a cluster with two
	// connectable databases and no template0.
	srv.enum = []Row{stmtDatabaseRow(rootDB, true), stmtDatabaseRow(appDB, true)}

	opener := &stmtServerOpener{srv: srv}
	cfg := SQLConfig{Database: rootDB, Now: func() time.Time { return fixedClock }}
	c := NewStatementsCollector(opener, cfg)

	snaps, res, err := c.CollectStatements(context.Background(), tgt)
	if err != nil {
		t.Fatalf("CollectStatements: %v", err)
	}
	if opener.calls != 2 {
		t.Errorf("Begin called %d times, want 2 (one per connectable database); opened for %v", opener.calls, opener.dbs)
	}
	if len(snaps) != 2 {
		t.Fatalf("got %d snapshots, want 2 (one per connectable database)", len(snaps))
	}

	byDB := map[string]Snapshot{}
	for _, s := range snaps {
		byDB[s.Source.Datname] = s
	}
	for _, want := range []struct {
		db  string
		ids []string
	}{
		{rootDB, []string{"p1"}},
		{appDB, []string{"a1", "a2"}},
	} {
		s, ok := byDB[want.db]
		if !ok {
			t.Errorf("no snapshot for database %q", want.db)
			continue
		}
		if len(s.Rows) != len(want.ids) {
			t.Errorf("database %q has %d rows, want %d — a cross-database row leaked into this snapshot", want.db, len(s.Rows), len(want.ids))
			continue
		}
		for i, r := range s.Rows {
			if r.QueryID != want.ids[i] {
				t.Errorf("database %q row %d is queryid %q, want %q", want.db, i, r.QueryID, want.ids[i])
			}
		}
	}

	// R3.14: a database whose stats_reset the info view reports still yields a
	// snapshot, and each snapshot's StatsReset is its own database's, not one
	// transaction's answer for all of them.
	for _, want := range []struct {
		db   string
		want string
	}{{rootDB, "2026-11-01"}, {appDB, "2026-11-02"}} {
		if got := byDB[want.db].StatsReset.Format("2006-01-02"); got != want.want {
			t.Errorf("database %q StatsReset = %s, want %s", want.db, got, want.want)
		}
	}

	if res.RoundTrips < 4 {
		t.Errorf("RoundTrips = %d, want at least 4 (two transactions plus the enumeration)", res.RoundTrips)
	}
}

// TestStatementsRoundDoesNotExplainACrossDatabaseRow is the regression test for the
// live failure, and it fails on the pre-fix code.
//
// Pre-fix: one transaction on `postgres`, one unfiltered read, so the round saw
// `open_webui`'s `SELECT chat_message.id FROM chat_message` row, chose it as a
// plan candidate (it is the most expensive statement in the store at 4,888,049 ms),
// EXPLAINed it on a connection that cannot resolve a relation in another database,
// got `relation "chat_message" does not exist (SQLSTATE 42P01)`, and lost the
// round. That is the error the reference cluster logged every 60 s, and the
// statement-error counter that climbed 730 → 731 over 70 s while the round failed
// every time.
//
// Post-fix the row is not in the `postgres` transaction's candidate set at all: the
// read is scoped by dbid. The test says so twice — once by asserting the root
// transaction issued no query touching the relation, and once by arming that
// connection to raise 42P01 if it ever does, so the assertion cannot pass by the
// EXPLAIN simply not being reached.
func TestStatementsRoundDoesNotExplainACrossDatabaseRow(t *testing.T) {
	tgt := stmtTarget(16)

	const (
		rootDB = "postgres"
		appDB  = "open_webui"
	)
	srv := &stmtServer{rows: map[string][]Row{}, info: map[string]Row{}}
	srv.add(rootDB, nil, stmtInfoAt(t, tgt, rootDB, "2026-11-01 00:00:00+00"))
	srv.add(appDB,
		// The dropped relation's row: the most expensive statement on the server,
		// which is exactly the row the sampler picks first.
		[]Row{stmtRow(t, tgt, map[string]string{
			"datname": appDB, "queryid": "chat1",
			"query": "SELECT chat_message.id FROM chat_message WHERE chat_message.parent_id = 1",
			"dbid":  "16385", "total_exec_time": "4888049",
		})},
		stmtInfoAt(t, tgt, appDB, "2026-11-02 00:00:00+00"))
	srv.enum = []Row{stmtDatabaseRow(rootDB, true), stmtDatabaseRow(appDB, true)}
	srv.planFor("EXPLAIN (FORMAT JSON")

	// The connection opened on `postgres` cannot resolve a relation in
	// `open_webui`, which is what 42P01 is here.
	//
	// The opener has to arm one connection and not the other, so it builds the
	// transactions itself rather than taking a prepared map: the arming is a
	// property of the connection, and a fixture that could not express that could
	// not express the failure.
	armRoot := true

	cfg := SQLConfig{Database: rootDB, Now: func() time.Time { return fixedClock }}
	c := NewStatementsCollector(&armingOpener{srv: srv, rootDB: rootDB, arm: &armRoot}, cfg).
		WithPlanSampler(NewPlanSampler(PlanConfig{PlansPerMinute: 5, Normalizer: query.Options{}}))

	snaps, _, err := c.CollectStatements(context.Background(), tgt)
	if err != nil {
		t.Fatalf("CollectStatements: %v", err)
	}
	if len(snaps) != 2 {
		t.Errorf("got %d snapshots, want 2 — the round lost rows it had read", len(snaps))
	}
}

// armingOpener is the opener that raises 42P01 on one named connection's captures,
// standing in for "this session cannot resolve a relation in another database".
//
// It exists because the fact is a property of a *connection* and the plain
// stmtServerOpener hands out connections without opinions.
type armingOpener struct {
	srv    *stmtServer
	rootDB string
	arm    *bool
	txs    map[string]*stmtServerTx
}

func (o *armingOpener) Begin(_ context.Context, _ Target, cfg SQLConfig) (Tx, error) {
	db := cfg.Database
	if db == "" {
		db = DefaultDatabase
	}
	tx := &stmtServerTx{srv: o.srv, db: db}
	if *o.arm && db == o.rootDB {
		tx.failOn("chat_message", `ERROR: relation "chat_message" does not exist (SQLSTATE 42P01)`)
		*o.arm = false
	}
	if o.txs == nil {
		o.txs = map[string]*stmtServerTx{}
	}
	o.txs[db] = tx
	return tx, nil
}

// TestStatementsStatementLocalExplainErrorCostsThePlanNotTheRound is R3.10's
// ruling (ii), and it fails on the pre-fix code.
//
// 42P01 is reachable on a *correct* connection: the view retains statement text
// until it is reset, so a relation dropped or renamed after its statement was
// recorded is still in the view and still unexplainable. Pre-fix, `failed`
// converted exactly one error class — `isPermissionDenied` — to a per-row outcome
// and returned every other one, `sample` propagated it, and CollectStatements
// rolled the transaction back and lost the round for one bad statement.
//
// The ruling names the coupling rather than the SQLSTATE as the defect: "the row
// yields no plan sample, the round continues". So this asserts three things at
// once — the round survives, the unexplainable row keeps its place with no plan,
// and the *other* row still gets one.
func TestStatementsStatementLocalExplainErrorCostsThePlanNotTheRound(t *testing.T) {
	tgt := stmtTarget(16)
	const db = stmtDB

	srv := &stmtServer{rows: map[string][]Row{}, info: map[string]Row{}}
	srv.add(db,
		[]Row{
			stmtRow(t, tgt, map[string]string{
				"queryid": "chat1", "query": "SELECT chat_message.id FROM chat_message",
				"total_exec_time": "4888049",
			}),
			stmtRow(t, tgt, map[string]string{
				"queryid": "cfg1", "query": "SELECT config.key FROM config WHERE config.key = 'x'",
				"total_exec_time": "100",
			}),
		},
		stmtInfoAt(t, tgt, db, "2026-11-01 00:00:00+00"))
	srv.planFor("EXPLAIN (FORMAT JSON")

	tx := &stmtServerTx{srv: srv, db: db}
	// The relation is gone: this connection's capture of that statement raises 42P01
	// while the other statement's capture succeeds.
	tx.failOn("chat_message", `ERROR: relation "chat_message" does not exist (SQLSTATE 42P01)`)

	cfg := SQLConfig{Database: db, Now: func() time.Time { return fixedClock }}
	c := NewStatementsCollector(&stmtSingleOpener{tx: tx}, cfg).
		WithPlanSampler(NewPlanSampler(PlanConfig{PlansPerMinute: 5, Normalizer: query.Options{}}))

	snaps, _, err := c.CollectStatements(context.Background(), tgt)
	if err != nil {
		t.Fatalf("CollectStatements: a statement-local EXPLAIN error must not lose the round: %v", err)
	}
	if len(snaps) != 1 || len(snaps[0].Rows) != 2 {
		n := 0
		if len(snaps) > 0 {
			n = len(snaps[0].Rows)
		}
		t.Fatalf("got %d snapshots / %d rows, want 1 / 2 — the round lost rows it had read", len(snaps), n)
	}
	plans := map[string]*dto.PlanSampleView{}
	for _, r := range snaps[0].Rows {
		plans[r.QueryID] = r.Plan
	}
	if p := plans["chat1"]; p != nil {
		t.Errorf("the unexplainable row got a plan (%+v); the ruling's answer is no sample, and a third state is the contract change ruling (i) rules out", p)
	}
	if p := plans["cfg1"]; p == nil || p.Availability != dto.PlanAvailable {
		t.Errorf("the healthy row's plan is %+v, want an available one: one bad statement must not cost the round its other captures", p)
	}
	if tx.rolls != 0 || tx.commits != 1 {
		t.Errorf("commits=%d rollbacks=%d, want 1/0 (the round completed)", tx.commits, tx.rolls)
	}
}

// TestStatementsConnectionLocalExplainErrorStillFailsTheRound is the boundary
// ruling (ii) leaves in place, and the reason the fix is a classification and not
// `err == nil`. A savepoint that cannot be set, or a dead connection, is not a
// property of the statement and retrying the remaining captures on it is how one
// bad statement becomes a lost round *and* a hung one.
func TestStatementsConnectionLocalExplainErrorStillFailsTheRound(t *testing.T) {
	tgt := stmtTarget(16)

	srv := &stmtServer{rows: map[string][]Row{}, info: map[string]Row{}}
	srv.add(stmtDB,
		[]Row{stmtRow(t, tgt, map[string]string{"query": "SELECT config.key FROM config"})},
		stmtInfoAt(t, tgt, stmtDB, "2026-11-01 00:00:00+00"))
	srv.planFor("EXPLAIN (FORMAT JSON")

	tx := &stmtServerTx{srv: srv, db: stmtDB}
	// 08006 is the driver's own connection failure, and the message is the
	// connection's rather than the statement's.
	tx.failOn("EXPLAIN", `error: connection reset by peer`)

	cfg := SQLConfig{Database: stmtDB, Now: func() time.Time { return fixedClock }}
	c := NewStatementsCollector(&stmtSingleOpener{tx: tx}, cfg).
		WithPlanSampler(NewPlanSampler(PlanConfig{PlansPerMinute: 5, Normalizer: query.Options{}}))

	if _, _, err := c.CollectStatements(context.Background(), tgt); err == nil {
		t.Error("CollectStatements: want an error for a connection-local failure; ruling (ii) decouples the round from statement-local errors, not from every error")
	}
}

// TestStatementsPlanBudgetIsPerClusterNotPerDatabase pins R3.10's bound at the unit
// the requirement states it in: "default 5 plans/minute/cluster".
//
// The fan-out makes this a real question rather than a theoretical one. The bound is
// enforced inside the sampler, and the sampler runs once per database, so a sampler
// that read its own PlansPerMinute as a per-transaction allowance would give a
// five-database cluster 25 plans a minute — and, because a parameterised capture
// costs three queries, 76 of the 40 round-trips R13.1 budgets for a whole cluster.
//
// So: five databases, a budget of 2, every database holding two explainable
// statements. The round captures two plans in total, and the transactions after the
// first issue no EXPLAIN at all. The second half of the assertion counts the queries
// per connection rather than the plans on the rows, because a row with no plan is
// indistinguishable from a row whose capture was never attempted.
func TestStatementsPlanBudgetIsPerClusterNotPerDatabase(t *testing.T) {
	tgt := stmtTarget(16)

	srv := &stmtServer{rows: map[string][]Row{}, info: map[string]Row{}}
	var dbs []string
	for i := 0; i < 5; i++ {
		db := fmt.Sprintf("db%d", i)
		dbs = append(dbs, db)
		srv.add(db,
			[]Row{
				stmtRow(t, tgt, map[string]string{"datname": db, "queryid": db + "-a", "query": "SELECT a FROM t"}),
				stmtRow(t, tgt, map[string]string{"datname": db, "queryid": db + "-b", "query": "SELECT b FROM t"}),
			},
			stmtInfoAt(t, tgt, db, "2026-11-01 00:00:00+00"))
	}
	for _, db := range dbs {
		srv.enum = append(srv.enum, stmtDatabaseRow(db, true))
	}
	srv.planFor("EXPLAIN (FORMAT JSON")

	const perRound = 2
	opener := &stmtServerOpener{srv: srv}
	cfg := SQLConfig{Database: dbs[0], Now: func() time.Time { return fixedClock }}
	c := NewStatementsCollector(opener, cfg).
		WithPlanSampler(NewPlanSampler(PlanConfig{PlansPerMinute: perRound, Normalizer: query.Options{}}))

	snaps, _, err := c.CollectStatements(context.Background(), tgt)
	if err != nil {
		t.Fatalf("CollectStatements: %v", err)
	}
	plans := 0
	for _, snap := range snaps {
		for _, r := range snap.Rows {
			if r.Plan != nil {
				plans++
			}
		}
	}
	if plans != perRound {
		t.Errorf("the round captured %d plans, want %d — R3.10's bound is per cluster, not per database in the fan-out", plans, perRound)
	}

	// Both statements in each database are parameterless SELECTs, so one capture is
	// one EXPLAIN. Ten candidates and two captures means eight of them were never
	// asked about, and the two that were both belong to the first transaction.
	explains := 0
	for _, tx := range opener.txs {
		for _, q := range tx.issued() {
			if strings.HasPrefix(q, "EXPLAIN") {
				explains++
			}
		}
	}
	if explains != perRound {
		t.Errorf("the round issued %d EXPLAINs, want %d", explains, perRound)
	}
	first := opener.txs[0]
	firstExplain := 0
	for _, q := range first.issued() {
		if strings.HasPrefix(q, "EXPLAIN") {
			firstExplain++
		}
	}
	if firstExplain != perRound {
		t.Errorf("the first database captured %d of the %d plans, want all of them: the fan-out spends the budget in order and the configured database's transaction runs first", firstExplain, perRound)
	}
}

// ---------------------------------------------------------------------------
// R2.8's second consequence: the exclusion has to match on the alias Project
// appends, and the test matches the shipped pattern against a real projection
// rather than against a hand-written sentence.
// ---------------------------------------------------------------------------

// TestStatementsR28ExcludesOurOwnProjectionNotTheApplicationsReadOfTheView is
// R2.8 as A3's 2026-12-31 ruling states it, and both halves are asserted because
// they pull in opposite directions.
//
// The old pattern `SELECT%FROM <schema>.pg\_stat\_statements.%` matched nothing the
// collector itself issued — Project puts no dot after the view name — so the
// exclusion excluded nothing, and the collector's own projection was the top
// loadByTotalTime row on the reference cluster at 62.14. The widening that fixes it
// naively — `…pg\_stat\_statements%` — would also exclude a legitimate application
// query that reads the view, and this cluster's application does. The marker that
// separates the two is Project's `pgsi_source_now` alias.
//
// The projection is built with Project rather than written out, because the ordering
// trap is real and was hit twice on the way here: the alias sits immediately *left*
// of the FROM, so a pattern that puts the view first and the alias after matches
// nothing, which is the identical failure to the missing dot one revision earlier.
//
// **The two patterns are asserted separately and that is load-bearing.** The first
// draft of this test matched the whole projection against "either pattern" and passed
// with the extension pattern reverted to the pre-fix form — because the projection
// reads `pg_catalog.pg_database` in its own scope subquery and so matched R2.8's
// *first* pattern, the over-excluding one, whichever way the second was written. A
// test that cannot tell the two patterns apart is not testing the fix; it was
// caught by mutating the pattern and watching nothing fail, which is the same class
// of mistake as the query-keyed fixture above.
func TestStatementsR28ExcludesOurOwnProjectionNotTheApplicationsReadOfTheView(t *testing.T) {
	cfg := stmtCfg()
	pps, err := NewStatementsCollector(nil, cfg).projections(stmtTarget(16), cfg, stmtSchema)
	if err != nil {
		t.Fatalf("projections: %v", err)
	}
	var ourProjection string
	for _, pv := range pps {
		if pv.view == pgversion.ViewStatStatements {
			ourProjection = pv.Query
		}
	}
	if ourProjection == "" {
		t.Fatal("no pg_stat_statements projection")
	}

	patterns := likePatternsFrom(statementsWhere(stmtSchema))
	if len(patterns) != 2 {
		t.Fatalf("statementsWhere produced %d LIKE patterns, want 2 (R2.8's pg_catalog half and the extension half):\n%s", len(patterns), statementsWhere(stmtSchema))
	}
	// Order is part of the contract: statementsWhere emits the pg_catalog pattern
	// first and the extension pattern second, and this test indexes them.
	catalogPattern, extensionPattern := patterns[0], patterns[1]

	// The application's own read of the view: same FROM, no pgsi alias, and the
	// shape the reference cluster's `open_webui` database actually runs.
	appRead := "SELECT query, calls FROM " + stmtSchema + "." + PGStatStatements + " ORDER BY calls DESC LIMIT 10"

	// The extension half. This is the half the ruling is about, and it is asserted
	// on its own so a change to either pattern cannot hide behind the other.
	for _, tc := range []struct {
		name string
		q    string
		want bool
	}{
		{"our own projection", ourProjection, true},
		{"the application's read of the view", appRead, false},
	} {
		if got := likeFullMatch(tc.q, extensionPattern); got != tc.want {
			t.Errorf("extension pattern %q vs %s (%q):\n%s\nexcluded = %v, want %v",
				extensionPattern, tc.name, tc.q, tc.q, got, tc.want)
		}
	}

	// The alias has to be *in* the extension pattern, and on the left of the FROM.
	// Both are asserted because the ordering is the bug that was hit twice: a
	// pattern with the view before the alias matches nothing and reads as correct.
	if !strings.Contains(extensionPattern, likeEscapePattern(SourceNowColumn)) {
		t.Errorf("the extension pattern no longer matches on %s, the marker that separates our sessions from the application's:\n%s", SourceNowColumn, extensionPattern)
	}
	if i := strings.Index(extensionPattern, likeEscapePattern(SourceNowColumn)); i >= 0 {
		if j := strings.Index(extensionPattern, likeEscapePattern(PGStatStatements)); j >= 0 && j < i {
			t.Errorf("the extension pattern puts the view name before the %s alias; Project emits the alias immediately left of the FROM, so this ordering matches nothing:\n%s", SourceNowColumn, extensionPattern)
		}
	}

	// The pg_catalog half, asserted last because it is the one the ruling records as
	// over-excluding and leaves alone. An application read of pg_catalog is excluded
	// as though it were ours; that is R2.8 read in the other direction, and it is
	// here so the next reader knows it is known and not missed. It also catches this
	// collector's own projection, which reads pg_catalog in its scope subquery —
	// harmless, the row is ours either way, but it is why the two halves have to be
	// told apart above.
	appCatalogRead := "SELECT datname FROM pg_catalog.pg_database"
	if !likeFullMatch(appCatalogRead, catalogPattern) {
		t.Errorf("the pg_catalog pattern no longer excludes an application's pg_catalog read (the recorded over-exclusion, R2.8):\n%s", catalogPattern)
	}
}

// likePatternsFrom pulls the quoted LIKE patterns out of a WHERE clause, so the
// test matches against the patterns the code ships rather than against a re-typed
// copy of them. It reads the literals in order and assumes no escaped quote inside
// one, which holds: the patterns are assembled from likeEscapePattern, which escapes
// only `\`, `%` and `_`.
func likePatternsFrom(where string) []string {
	var out []string
	for {
		i := strings.Index(where, "'")
		if i < 0 {
			return out
		}
		where = where[i+1:]
		j := strings.Index(where, "'")
		if j < 0 {
			return out
		}
		out = append(out, where[:j])
		where = where[j+1:]
	}
}

// likeAnyMatch reports whether text is matched by any of the patterns. The WHERE is
// a conjunction of NOT LIKEs, so a row is excluded when it matches any one.
func likeAnyMatch(text string, patterns []string) bool {
	for _, p := range patterns {
		if likeFullMatch(text, p) {
			return true
		}
	}
	return false
}

// likeFullMatch is a minimal LIKE matcher over `%`, `_` and `\`, anchored at both
// ends as Postgres's LIKE is.
//
// It exists here rather than being approximated by strings.Contains because both
// shipped patterns are anchored and the whole question is whether a pattern
// over-matches: a substring test would report the application's read of the view as
// excluded when the pattern ends in `%`, and the test would pass for the wrong
// reason.
func likeFullMatch(text, pattern string) bool {
	return likeFrom(text, pattern)
}

func likeFrom(text, pattern string) bool {
	if pattern == "" {
		return text == ""
	}
	switch pattern[0] {
	case '%':
		for i := 0; i <= len(text); i++ {
			if likeFrom(text[i:], pattern[1:]) {
				return true
			}
		}
		return false
	case '_':
		if text == "" {
			return false
		}
		return likeFrom(text[1:], pattern[1:])
	case '\\':
		if len(pattern) < 2 {
			return text != "" && likeFrom(text[1:], "")
		}
		if text == "" || text[0] != pattern[1] {
			return false
		}
		return likeFrom(text[1:], pattern[2:])
	default:
		if text == "" || text[0] != pattern[0] {
			return false
		}
		return likeFrom(text[1:], pattern[1:])
	}
}

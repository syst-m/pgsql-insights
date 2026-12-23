// database_guard_test.go is R5.4's test file: the database-count guard.
//
// The contracts under test are the four the file makes and the two knobs around
// them. The rule itself is a pure function over rows, so it is tested as one —
// collapseDatabaseRollups and foldDimensionRows, each with the boundaries the
// requirement's wording fixes ("**above** 500 databases", "only shows tuple_size
// **below** 50") — and then once through each of the two paths that call it,
// because a rule tested only as a function proves nothing about the gate that
// orders it. Finally the two numbers: the defaults, which are Cloud SQL's and are
// the only claim R5.4 makes about their value, and the configurability the
// requirement asks for.
//
// The fixture is deliberately small — four databases against a limit of three —
// rather than a thousand against five hundred. The guard's arithmetic does not
// care about the size and the small one fails the same way; the 500 is tested
// once, where the default is the subject, and nowhere else.
package store

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/syst-m/pgsql-insights/internal/api"
	"github.com/syst-m/pgsql-insights/internal/api/dto"
)

// guardRow is one database-dimension row: the shape every test below writes, so
// that a row collapsed by PutDimensionRollups and a row the fixture asserts on are
// the same row rather than two spellings of one.
func guardRow(ns, cluster string, bucket time.Time, db string, load DimensionLoad) DimensionRollup {
	return DimensionRollup{
		Dimensions: Dimensions{Kind: KindDatabase, Datname: db},
		Namespace:  ns,
		Cluster:    cluster,
		Bucket:     bucket,
		Load:       load,
	}
}

// guardNames is the list of database names a Databases read returned, in the
// order it returned them.
func guardNames(views []dto.DatabaseView) []string {
	out := make([]string, 0, len(views))
	for _, v := range views {
		out = append(out, v.Database)
	}
	return out
}

// TestCollapseDatabaseRollups is the rule on its own: which groups collapse, and
// what the collapsed row carries.
func TestCollapseDatabaseRollups(t *testing.T) {
	b0 := seriesNow.Add(-time.Hour).Truncate(time.Minute)
	b1 := seriesNow.Truncate(time.Minute)

	loads := []DimensionLoad{
		{Calls: 1, TotalExecMs: 10, CPUMs: 2, IOWaitMs: 1, RowsReturned: 4,
			SharedBlocksHit: 5, SharedBlocksRead: 6, LockWaitMs: 7},
		{Calls: 2, TotalExecMs: 20, CPUMs: 4, IOWaitMs: 2, RowsReturned: 8,
			SharedBlocksHit: 10, SharedBlocksRead: 12, LockWaitMs: 14},
		{Calls: 3, TotalExecMs: 30, CPUMs: 6, IOWaitMs: 3, RowsReturned: 12,
			SharedBlocksHit: 15, SharedBlocksRead: 18, LockWaitMs: 21},
		{Calls: 4, TotalExecMs: 40, CPUMs: 8, IOWaitMs: 4, RowsReturned: 16,
			SharedBlocksHit: 20, SharedBlocksRead: 24, LockWaitMs: 28},
	}

	dbs := []string{"db1", "db2", "db3", "db4"}
	rows := make([]DimensionRollup, 0, len(dbs))
	for i, db := range dbs {
		rows = append(rows, guardRow("prod", "pg", b0, db, loads[i]))
	}

	t.Run("at the limit is not above it", func(t *testing.T) {
		got := collapseDatabaseRollups(4, rows)
		if len(got) != len(rows) {
			t.Fatalf("collapse at limit 4 of 4 databases gave %d rows, want %d (R5.4 collapses *above* the limit)",
				len(got), len(rows))
		}
		for i := range got {
			if got[i].Datname != rows[i].Datname {
				t.Errorf("row %d = %q, want %q — a group at the limit must come back row-for-row",
					i, got[i].Datname, rows[i].Datname)
			}
		}
	})

	t.Run("one above the limit collapses the group", func(t *testing.T) {
		got := collapseDatabaseRollups(3, rows)
		if len(got) != 1 {
			t.Fatalf("collapse at limit 3 of 4 databases gave %d rows, want 1", len(got))
		}
		r := got[0]
		if r.Datname != AggregatedDatabase {
			t.Errorf("collapsed row's datname = %q, want %q", r.Datname, AggregatedDatabase)
		}
		if r.Namespace != "prod" || r.Cluster != "pg" || !r.Bucket.Equal(b0) {
			t.Errorf("collapsed row's scope = %s/%s@%v, want prod/pg@%v",
				r.Namespace, r.Cluster, r.Bucket, b0)
		}
		want := DimensionLoad{Calls: 10, TotalExecMs: 100, CPUMs: 20, IOWaitMs: 10,
			RowsReturned: 40, SharedBlocksHit: 50, SharedBlocksRead: 60, LockWaitMs: 70}
		if r.Load != want {
			t.Errorf("collapsed row's load = %+v, want the four rows' sums %+v", r.Load, want)
		}
	})

	t.Run("the other four kinds pass through", func(t *testing.T) {
		mixed := append([]DimensionRollup{
			{Dimensions: Dimensions{Kind: KindUser, Usename: "appuser"}, Namespace: "prod",
				Cluster: "pg", Bucket: b0, Load: DimensionLoad{Calls: 9}},
			{Dimensions: Dimensions{Kind: KindTag, Application: "checkout", Datname: "db1"},
				Namespace: "prod", Cluster: "pg", Bucket: b0, Load: DimensionLoad{Calls: 9}},
		}, rows...)
		got := collapseDatabaseRollups(3, mixed)
		if len(got) != 3 {
			t.Fatalf("mixed batch gave %d rows, want 3 (the two other-kind rows plus one collapsed database row)",
				len(got))
		}
		if got[0].Kind != KindUser || got[1].Kind != KindTag {
			t.Errorf("leading rows = %q, %q, want the user and tag rows kept in place", got[0].Kind, got[1].Kind)
		}
		if got[2].Datname != AggregatedDatabase {
			t.Errorf("trailing row = %q, want %q", got[2].Datname, AggregatedDatabase)
		}
	})

	t.Run("a second cluster is counted on its own", func(t *testing.T) {
		two := append([]DimensionRollup{}, rows...)
		two = append(two, guardRow("prod", "pg2", b0, "db1", loads[0]))
		got := collapseDatabaseRollups(3, two)
		if len(got) != 2 {
			t.Fatalf("two clusters gave %d rows, want 2", len(got))
		}
		if got[0].Cluster != "pg" || got[0].Datname != AggregatedDatabase {
			t.Errorf("first row = %s/%q, want prod/%q", got[0].Cluster, got[0].Datname, AggregatedDatabase)
		}
		if got[1].Cluster != "pg2" || got[1].Datname != "db1" {
			t.Errorf("second row = %s/%q, want pg2/db1 — one database in a cluster is never collapsed",
				got[1].Cluster, got[1].Datname)
		}
	})

	t.Run("a second bucket is counted on its own", func(t *testing.T) {
		two := append([]DimensionRollup{}, rows...)
		two = append(two, guardRow("prod", "pg", b1, "db1", loads[0]))
		got := collapseDatabaseRollups(3, two)
		if len(got) != 2 {
			t.Fatalf("two buckets gave %d rows, want 2", len(got))
		}
		if got[0].Datname != AggregatedDatabase || !got[0].Bucket.Equal(b0) {
			t.Errorf("first row = %q@%v, want %q@%v", got[0].Datname, got[0].Bucket, AggregatedDatabase, b0)
		}
		if got[1].Datname != "db1" || !got[1].Bucket.Equal(b1) {
			t.Errorf("second row = %q@%v, want db1@%v — a one-database minute is never collapsed",
				got[1].Datname, got[1].Bucket, b1)
		}
	})
}

// TestFoldDimensionRows is the read-path half of the rule, over the shape a SELECT
// returns rather than the shape a write takes. It is the group-by-pair case that
// differs from the write side: the rows arriving here carry no bucket, because
// dimensionSelectSQL has already summed the window away.
func TestFoldDimensionRows(t *testing.T) {
	rows := []dimensionRow{
		{key: "db1", namespace: "prod", cluster: "pg", calls: 1, totalExecMs: 10},
		{key: "db2", namespace: "prod", cluster: "pg", calls: 2, totalExecMs: 20},
		{key: "db3", namespace: "prod", cluster: "pg", calls: 3, totalExecMs: 30},
		{key: "db4", namespace: "prod", cluster: "pg", calls: 4, totalExecMs: 40},
		{key: "db1", namespace: "prod", cluster: "pg2", calls: 5, totalExecMs: 50},
	}

	got := foldDimensionRows(rows, 3)
	if len(got) != 2 {
		t.Fatalf("fold of 5 rows gave %d, want 2 (one collapsed row for pg, db1 for pg2)", len(got))
	}
	if got[0].key != AggregatedDatabase || got[0].namespace != "prod" || got[0].cluster != "pg" {
		t.Errorf("first row = %q/%s/%s, want %q/prod/pg", got[0].key, got[0].namespace, got[0].cluster, AggregatedDatabase)
	}
	if got[0].calls != 10 || got[0].totalExecMs != 100 {
		t.Errorf("folded row = %d calls / %v ms, want 10 / 100", got[0].calls, got[0].totalExecMs)
	}
	if got[1].key != "db1" || got[1].cluster != "pg2" {
		t.Errorf("second row = %q in %s, want db1 in pg2", got[1].key, got[1].cluster)
	}

	if single := foldDimensionRows(rows[:1], 3); len(single) != 1 || single[0].key != "db1" {
		t.Errorf("a one-database group folded to %+v, want db1 unchanged", single)
	}
}

// TestPutDimensionRollupsAppliesTheGuard is the write path: the gate has to run
// inside PutDimensionRollups, next to R3.13's, rather than at every call site.
func TestPutDimensionRollupsAppliesTheGuard(t *testing.T) {
	s, err := Open(Config{
		Now:                    func() time.Time { return seriesNow },
		DatabaseAggregateLimit: 3,
	})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })

	b0 := seriesNow.Truncate(time.Minute)
	rows := []DimensionRollup{
		guardRow("prod", "pg", b0, "db1", DimensionLoad{Calls: 1, TotalExecMs: 10}),
		guardRow("prod", "pg", b0, "db2", DimensionLoad{Calls: 2, TotalExecMs: 20}),
		guardRow("prod", "pg", b0, "db3", DimensionLoad{Calls: 3, TotalExecMs: 30}),
		guardRow("prod", "pg", b0, "db4", DimensionLoad{Calls: 4, TotalExecMs: 40}),
		{Dimensions: Dimensions{Kind: KindUser, Usename: "appuser"}, Namespace: "prod",
			Cluster: "pg", Bucket: b0, Load: DimensionLoad{Calls: 99, TotalExecMs: 990}},
	}
	if err := s.PutDimensionRollups(context.Background(), rows); err != nil {
		t.Fatalf("PutDimensionRollups: %v", err)
	}

	views, err := s.Databases(context.Background(), api.ListQuery{})
	if err != nil {
		t.Fatalf("Databases: %v", err)
	}
	if len(views) != 1 || views[0].Database != AggregatedDatabase {
		t.Fatalf("Databases = %v, want one row named %q", guardNames(views), AggregatedDatabase)
	}
	if got, want := views[0].TimesCalled, int64(10); got != want {
		t.Errorf("collapsed timesCalled = %d, want %d", got, want)
	}
	if got, want := views[0].TotalExecTimeMs, 100.0; got != want {
		t.Errorf("collapsed totalExecTimeMs = %v, want %v", got, want)
	}

	// The user row rode through the guard untouched: R5.4 names database metrics.
	users, err := s.Users(context.Background(), api.ListQuery{})
	if err != nil {
		t.Fatalf("Users: %v", err)
	}
	if len(users) != 1 || users[0].UserName != "appuser" {
		t.Errorf("Users = %d rows, want the one appuser row the fixture wrote", len(users))
	}
}

// TestDatabasesFoldsUnderALoweredLimit is the read path doing the job the write
// path cannot: a store written at the default limit and read at a lower one. The
// two handles are over one file, which is the shape the requirement's "configurable
// limit" sentence has in production — the number moved and the rows already written
// are still there.
func TestDatabasesFoldsUnderALoweredLimit(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "guard.sqlite")

	// Written under the defaults, so no guard fires and every database is its own
	// row. Now is pinned so the window both handles resolve covers the fixture.
	written, err := Open(Config{Now: func() time.Time { return seriesNow }, Path: path})
	if err != nil {
		t.Fatalf("Open for write: %v", err)
	}
	b0 := seriesNow.Truncate(time.Minute)
	for i, db := range []string{"db1", "db2", "db3", "db4"} {
		row := guardRow("prod", "pg", b0, db, DimensionLoad{Calls: int64(i + 1), TotalExecMs: float64(10 * (i + 1))})
		if err := written.PutDimensionRollups(ctx, []DimensionRollup{row}); err != nil {
			t.Fatalf("PutDimensionRollups(%s): %v", db, err)
		}
	}
	if err := written.Close(); err != nil {
		t.Fatalf("close writer: %v", err)
	}

	// The same file at a limit of two: every database row the first handle wrote is
	// now above it, and the read folds them without a row being rewritten.
	reread, err := Open(Config{
		Now:                    func() time.Time { return seriesNow },
		Path:                   path,
		DatabaseAggregateLimit: 2,
	})
	if err != nil {
		t.Fatalf("Open for read: %v", err)
	}
	t.Cleanup(func() { _ = reread.Close() })

	views, err := reread.Databases(ctx, api.ListQuery{})
	if err != nil {
		t.Fatalf("Databases: %v", err)
	}
	if len(views) != 1 || views[0].Database != AggregatedDatabase {
		t.Fatalf("Databases under limit 2 = %v, want one row named %q", guardNames(views), AggregatedDatabase)
	}
	if got, want := views[0].TotalExecTimeMs, 100.0; got != want {
		t.Errorf("folded totalExecTimeMs = %v, want %v", got, want)
	}

	// The rows on disk were not edited: the four database rows are still there for a
	// read that does not fold, which is the "aged rather than rewritten" half.
	var stored int
	if err := reread.DB().QueryRow(
		`SELECT COUNT(*) FROM dimension_rollup WHERE kind = 'database'`).Scan(&stored); err != nil {
		t.Fatalf("count stored rows: %v", err)
	}
	if stored != 4 {
		t.Errorf("dimension_rollup holds %d database rows after a lowered-limit read, want 4 — the read folds, it does not rewrite", stored)
	}
}

// TestDatabaseCounts is the count both thresholds are measured against: per pair,
// over the window, and with the sentinel counted separately from the databases.
func TestDatabaseCounts(t *testing.T) {
	ctx := context.Background()
	s, err := Open(Config{Now: func() time.Time { return seriesNow }})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })

	b0 := seriesNow.Truncate(time.Minute)
	b1 := seriesNow.Add(-72 * time.Hour).Truncate(time.Minute)
	for _, r := range []DimensionRollup{
		guardRow("prod", "pg", b0, "db1", DimensionLoad{}),
		guardRow("prod", "pg", b0, "db2", DimensionLoad{}),
		guardRow("prod", "pg", b0, AggregatedDatabase, DimensionLoad{}),
		guardRow("prod", "pg", b1, "db1", DimensionLoad{}),
		guardRow("prod", "pg2", b0, "db1", DimensionLoad{}),
		guardRow("staging", "pg2", b0, "db9", DimensionLoad{}),
	} {
		if err := s.PutDimensionRollups(ctx, []DimensionRollup{r}); err != nil {
			t.Fatalf("PutDimensionRollups: %v", err)
		}
	}

	all, err := s.DatabaseCounts(ctx, api.ListQuery{})
	if err != nil {
		t.Fatalf("DatabaseCounts: %v", err)
	}
	// prod/pg holds two databases and the sentinel; prod/pg2 and staging/pg2 hold
	// one each. The key is clusterKey's pair, so the two pg2 clusters are two
	// entries rather than one.
	for _, tt := range []struct {
		key  string
		want DatabaseCount
	}{
		{clusterKey("prod", "pg"), DatabaseCount{Databases: 2, Aggregated: true}},
		{clusterKey("prod", "pg2"), DatabaseCount{Databases: 1}},
		{clusterKey("staging", "pg2"), DatabaseCount{Databases: 1}},
	} {
		got, ok := all[tt.key]
		if !ok {
			t.Errorf("DatabaseCounts has no key %q (got %v)", tt.key, all)
			continue
		}
		if got != tt.want {
			t.Errorf("DatabaseCounts[%q] = %+v, want %+v", tt.key, got, tt.want)
		}
	}

	// The window narrows the count the way every other read's does: b1 is 72 h back
	// and outside the default 24 h memory window, so prod/pg's count over the whole
	// store is two and over the last hour is still two — the check that matters is
	// the pair filter, which drops the other two entries.
	one, err := s.DatabaseCounts(ctx, api.ListQuery{Cluster: "pg"})
	if err != nil {
		t.Fatalf("DatabaseCounts by cluster: %v", err)
	}
	if len(one) != 1 {
		t.Errorf("DatabaseCounts{Cluster: pg} = %v, want the single prod/pg entry", one)
	}
}

// TestTupleSizeReportable is R5.4's second threshold as a question the page half
// can ask: below the limit yes, at or above it no, and no for a cluster the guard
// has already collapsed.
func TestTupleSizeReportable(t *testing.T) {
	ctx := context.Background()
	b0 := seriesNow.Truncate(time.Minute)

	open := func(t *testing.T, limit int) *Store {
		t.Helper()
		s, err := Open(Config{Now: func() time.Time { return seriesNow }, TupleSizeDatabaseLimit: limit})
		if err != nil {
			t.Fatalf("Open: %v", err)
		}
		t.Cleanup(func() { _ = s.Close() })
		return s
	}

	t.Run("below the limit", func(t *testing.T) {
		s := open(t, 0) // the default: Cloud SQL's 50
		for _, db := range []string{"db1", "db2"} {
			if err := s.PutDimensionRollups(ctx, []DimensionRollup{guardRow("prod", "pg", b0, db, DimensionLoad{})}); err != nil {
				t.Fatalf("PutDimensionRollups: %v", err)
			}
		}
		got, err := s.TupleSizeReportable(ctx, "prod", "pg")
		if err != nil {
			t.Fatalf("TupleSizeReportable: %v", err)
		}
		if !got {
			t.Error("TupleSizeReportable = false for a two-database cluster at the default limit, want true")
		}
	})

	t.Run("at the limit", func(t *testing.T) {
		s := open(t, 2)
		for _, db := range []string{"db1", "db2"} {
			if err := s.PutDimensionRollups(ctx, []DimensionRollup{guardRow("prod", "pg", b0, db, DimensionLoad{})}); err != nil {
				t.Fatalf("PutDimensionRollups: %v", err)
			}
		}
		got, err := s.TupleSizeReportable(ctx, "prod", "pg")
		if err != nil {
			t.Fatalf("TupleSizeReportable: %v", err)
		}
		if got {
			t.Error(`TupleSizeReportable = true for two databases at a limit of 2, want false ("below 50" excludes 50)`)
		}
	})

	t.Run("a collapsed cluster is not reportable", func(t *testing.T) {
		// Aggregate limit 1, tuple limit 50: the store cannot name its databases and
		// the count alone would still answer "three, so yes". Aggregated is what
		// makes that answer false.
		s, err := Open(Config{
			Now:                    func() time.Time { return seriesNow },
			DatabaseAggregateLimit: 1,
			TupleSizeDatabaseLimit: 50,
		})
		if err != nil {
			t.Fatalf("Open: %v", err)
		}
		t.Cleanup(func() { _ = s.Close() })
		if err := s.PutDimensionRollups(ctx, []DimensionRollup{
			guardRow("prod", "pg", b0, "db1", DimensionLoad{}),
			guardRow("prod", "pg", b0, "db2", DimensionLoad{}),
			guardRow("prod", "pg", b0, "db3", DimensionLoad{}),
		}); err != nil {
			t.Fatalf("PutDimensionRollups: %v", err)
		}
		got, err := s.TupleSizeReportable(ctx, "prod", "pg")
		if err != nil {
			t.Fatalf("TupleSizeReportable: %v", err)
		}
		if got {
			t.Error(`TupleSizeReportable = true for a cluster collapsed by a limit of 1, want false`)
		}
	})

	t.Run("an unknown cluster", func(t *testing.T) {
		s := open(t, 0)
		got, err := s.TupleSizeReportable(ctx, "prod", "nowhere")
		if err != nil {
			t.Fatalf("TupleSizeReportable: %v", err)
		}
		if !got {
			t.Error("TupleSizeReportable = false for a cluster with no rows, want the zero-database reading")
		}
	})
}

// TestDatabaseGuardConfig is the pair of knobs as configuration: zero means
// Cloud SQL's numbers and a negative is rejected at Open rather than read as
// "unlimited" or as "no databases".
func TestDatabaseGuardConfig(t *testing.T) {
	for _, tt := range []struct {
		name string
		cfg  Config
	}{
		{"negative aggregate limit", Config{DatabaseAggregateLimit: -1}},
		{"negative tuple-size limit", Config{TupleSizeDatabaseLimit: -1}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := Open(tt.cfg); err == nil {
				t.Errorf("Open(%+v) = nil error, want a rejection", tt.cfg)
			}
		})
	}

	// And the default is Cloud SQL's 500, which is the only claim R5.4 makes about
	// the number: 500 databases do not collapse and 501 do.
	s, err := Open(Config{Now: func() time.Time { return seriesNow }})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })

	b0 := seriesNow.Truncate(time.Minute)
	fifty := make([]DimensionRollup, 0, DefaultDatabaseAggregateLimit)
	for i := range DefaultDatabaseAggregateLimit {
		fifty = append(fifty, guardRow("prod", "pg", b0, fmt.Sprintf("db%d", i), DimensionLoad{Calls: 1}))
	}
	if err := s.PutDimensionRollups(context.Background(), fifty); err != nil {
		t.Fatalf("PutDimensionRollups(%d databases): %v", DefaultDatabaseAggregateLimit, err)
	}
	counts, err := s.DatabaseCounts(context.Background(), api.ListQuery{})
	if err != nil {
		t.Fatalf("DatabaseCounts: %v", err)
	}
	c := counts[clusterKey("prod", "pg")]
	if c.Databases != DefaultDatabaseAggregateLimit || c.Aggregated {
		t.Fatalf("after %d databases the count is %+v, want %d databases uncollapsed",
			DefaultDatabaseAggregateLimit, c, DefaultDatabaseAggregateLimit)
	}
	if err := s.PutDimensionRollups(context.Background(),
		[]DimensionRollup{guardRow("prod", "pg", b0, "one-too-many", DimensionLoad{Calls: 1})}); err != nil {
		t.Fatalf("PutDimensionRollups(one too many): %v", err)
	}
	views, err := s.Databases(context.Background(), api.ListQuery{})
	if err != nil {
		t.Fatalf("Databases: %v", err)
	}
	if len(views) != 1 || views[0].Database != AggregatedDatabase {
		t.Fatalf("at %d databases the read gave %v, want one row named %q",
			DefaultDatabaseAggregateLimit+1, guardNames(views), AggregatedDatabase)
	}
}

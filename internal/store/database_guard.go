// database_guard.go is R5.4's store half: the database-count guard.
//
// requirements.md:128 is the whole requirement and it is two numbers and a reason:
//
//	Database-count guard: Cloud SQL collapses to a single aggregated value above
//	500 databases and only shows `tuple_size` below 50. Adopt both thresholds as
//	configurable limits, because a 1000-database cluster would otherwise explode
//	both our store and our UI.
//
// # Why the rule lives here and not in the route
//
// docs/implementation/phases/phase-7.md's R5.4 row calls it "a page and store
// rule" and notes that "the route carries no threshold": SystemQuery is the
// shared api.ListQuery and gained nothing for it. That is not an omission, it is
// where the requirement puts the mechanism — the explosion it names is one of
// *storage* and one of *presentation*, and the store is the only one of the two
// that has a write path. A route that took a `maxDatabases` parameter would be
// answering a question about how a page renders; the threshold has to be a
// property of the data, because both halves read the data.
//
// # Which table, and why no new one
//
// dimension_rollup. R3.7's database dimension is the per-database row set —
// schema.go lists the table as `R3.7:311  the per-dimension rollups` — and
// dimension_rollup.datname is the column R9.4's aggregate label set names
// (`namespace,cluster,pod,instance_role,datname,usename`), which
// docs/requirements/cardinality.md sizes as "~databases × users, capped by the
// R5.4 500-database guard". The requirement's own cardinality budget already
// assumes the cap; the guard is what makes the assumption true rather than
// measured.
//
// The statement tables are deliberately outside it. A 1000-database cluster does
// write query_source rows per (fingerprint, database), but those are bounded by
// R9.5's top-N rather than by the database count — the per-query family has its
// own ceiling and R5.4 does not name it. Guarding both would be two thresholds
// for one explosion.
//
// # Two points, one rule
//
// The rule is applied at the write path and again at the read path, and the two
// are not a duplication of each other's job:
//
//   - The **write path** (PutDimensionRollups, through collapseDatabaseRollups)
//     is where the file stops growing. It is the half the requirement's first
//     noun — "our store" — needs: a batch that carries more distinct databases
//     than the limit writes one summed row instead of N.
//   - The **read path** (Databases, through foldDimensionRows) is what makes the
//     limit mean something on a store written under a *different* limit. The
//     guard is a configuration and requirements.md:568 makes a config change a
//     legitimate operation ("30 d is one config change", the sentence R5.8's own
//     retention knob rests on); raising the limit makes per-database rows appear
//     again and lowering it does not rewrite the ones already written. A rule
//     applied only at write time would let a deployment that changed the number
//     serve a per-database table that no longer answers to it.
//
// Neither rewrite is silent about history: retention ages the rows out, and a row
// written under the old limit is not edited, it is aged.
//
// # The sentinel, and the tuple-size half
//
// The collapsed row has to carry something in datname, because the column is
// NOT NULL and dim_hash is computed from the dimension set. AggregatedDatabase is
// that something: a spelled token rather than the empty string, for the same
// reason R3.12's unknown application name is `Unknown` in Cloud SQL's own
// vocabulary rather than "" — "" is what an absent label looks like everywhere
// else in this schema, datname being declared NOT NULL with an empty default —
// and a row whose database is unknown is a different statement from a row whose
// database is every database. A real database named `*` would be indented into
// the same row; that is the one collision the shape accepts, and the count below
// is taken over distinct names precisely so it cannot be inflated by however many
// rows share the token.
//
// The second threshold has no metric of its own yet. R5.4 says the product shows
// `tuple_size` only below 50 databases; Cloud SQL's is `postgresql/tuple_size`,
// labelled by `tuple_state`, and nothing in this tree publishes a per-database
// tuple-size family — the same shape R5.10's card value had before R5.1 named a
// carrier for it. So the store half ships the **rule** — TupleSizeReportable
// answers whether the reading should be served for a cluster — and the producer
// of the reading is whoever adds it. That is the same division phase-7.md's own
// table records for the row: a page and a store rule, with the page half open.
package store

import (
	"context"
	"fmt"
	"time"

	"github.com/syst-m/pgsql-insights/internal/api"
)

// R5.4's two thresholds, as named constants for the reason DefaultSystemRetention
// and DefaultMaxFileBytes are: a config layer (R11.8) has to be able to name the
// default it is overriding, and the requirement states both numbers in prose
// rather than as settings.
const (
	// DefaultDatabaseAggregateLimit is Cloud SQL's 500: "collapses to a single
	// aggregated value above 500 databases". A cluster holding **more than** this
	// many databases gets one aggregated database row per bucket instead of one
	// per database; exactly 500 is not collapsed, which is the requirement's own
	// boundary read literally ("above 500").
	DefaultDatabaseAggregateLimit = 500

	// DefaultTupleSizeDatabaseLimit is Cloud SQL's 50: `tuple_size` is reported
	// "below 50" databases. A cluster holding **fewer than** this many gets the
	// per-database tuple-state reading; 50 exactly does not, which is the other
	// half of the same literal reading.
	//
	// The two numbers are independent knobs and not one limit with two ranges:
	// R5.4 adopts them as two configurable limits, and a deployment that sets the
	// aggregate limit below the tuple-size limit is a deployment that collapsed
	// databases it could still have enumerated. TupleSizeReportable resolves that
	// shape the honest way — a collapsed cluster is a cluster whose databases the
	// store cannot name, so the reading is not reportable there whatever the
	// count says (see DatabaseCount.Aggregated).
	DefaultTupleSizeDatabaseLimit = 50

	// AggregatedDatabase is the database name R5.4's collapsed row carries: the
	// single aggregated value the requirement says Cloud SQL reports above the
	// aggregate limit. See the header for why it is a token and not the empty
	// string.
	AggregatedDatabase = "*"
)

// DatabaseCount is R5.4's count for one (namespace, cluster) pair: how many
// databases the store can name, and whether it has stopped being able to.
//
// It is a struct rather than an int because the collapse destroys the count. Once
// the write path has folded a 1000-database cluster into one row, the store holds
// one database-shaped row and a bare count reads as **one database** — the exact
// inversion the guard exists to prevent, arriving as a false "definitely below 50"
// from the very table the guard wrote. Aggregated says so: a pair holding the
// sentinel has more databases than the aggregate limit, without the store needing
// to remember which.
type DatabaseCount struct {
	// Databases is the number of distinct databases the store can name for the
	// pair, excluding AggregatedDatabase itself.
	Databases int

	// Aggregated reports whether the pair holds at least one row named
	// AggregatedDatabase, which is the store's own statement that the count
	// passed the aggregate limit at some point in the window.
	Aggregated bool
}

// reportable answers R5.4's second threshold for this count: the tuple-size
// reading is served below DefaultTupleSizeDatabaseLimit databases and not at or
// above it — unless the store has collapsed the cluster, in which case the
// databases cannot be enumerated and there is no per-database reading to serve.
func (c DatabaseCount) reportable(limit int) bool {
	return !c.Aggregated && c.Databases < limit
}

// DatabaseCounts is R5.4's count per (namespace, cluster) pair over q's window,
// keyed the way clusterLoad's totals are.
//
// Per pair and not one count over the query, which is the shape that would make
// the guard never fire: datname is the same string in two clusters, so two
// 400-database instances counted together would answer 400 distinct databases
// rather than 800 rows, and a threshold of 500 would see a cluster half its size.
// q.Namespace and q.Cluster narrow the pairs the map holds; q.From/q.To are the
// window the count is taken over and default to the store's retention window the
// way every other read in this package does.
//
// The count is of the databases the store can name, so it grows as rows are
// written and shrinks as retention ages them out. It is not the cluster's
// database count as `pg_database` would answer it; it is the count the *store*
// holds load for, which is the only one of the two the guard can be computed
// from and the one the requirement's explosion is made of.
func (s *Store) DatabaseCounts(ctx context.Context, q api.ListQuery) (map[string]DatabaseCount, error) {
	from, to := s.window(q.From, q.To)

	w := newWhere()
	w.eq("d.kind", KindDatabase)
	w.raw("d.bucket_kind = 'minute'")
	w.raw("d.bucket >= ? AND d.bucket <= ?", unix(from), unix(to))
	if q.Namespace != "" {
		w.eq("d.namespace", q.Namespace)
	}
	if q.Cluster != "" {
		w.eq("d.cluster", q.Cluster)
	}

	// One query for both numbers, because the two are answers about the same rows
	// and a second round trip would let the two halves disagree about the window.
	// COUNT(DISTINCT CASE …) skips the sentinel; the SUM counts it. The bind order
	// follows the text: the two sentinel placeholders sit in the SELECT list, so
	// they go first and the WHERE clause's own three follow.
	args := make([]any, 0, 2+len(w.Args()))
	args = append(args, AggregatedDatabase, AggregatedDatabase)
	args = append(args, w.Args()...)
	rows, err := s.db.QueryContext(ctx, `
SELECT d.namespace, d.cluster,
       COUNT(DISTINCT CASE WHEN d.datname <> ? THEN d.datname END) AS named,
       COALESCE(SUM(CASE WHEN d.datname = ? THEN 1 ELSE 0 END), 0) AS aggregated
FROM dimension_rollup d
`+w.String()+`
GROUP BY d.namespace, d.cluster`,
		args...)
	if err != nil {
		return nil, fmt.Errorf("store: database counts: %w", err)
	}
	defer rows.Close()

	out := make(map[string]DatabaseCount)
	for rows.Next() {
		var (
			ns, cl            string
			named, aggregated int
		)
		if err := rows.Scan(&ns, &cl, &named, &aggregated); err != nil {
			return nil, fmt.Errorf("store: database counts scan: %w", err)
		}
		out[clusterKey(ns, cl)] = DatabaseCount{Databases: named, Aggregated: aggregated > 0}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: database counts rows: %w", err)
	}
	return out, nil
}

// TupleSizeReportable answers R5.4's second threshold for one cluster: whether
// the per-database tuple-size reading is served at all.
//
// It takes the pair explicitly rather than an api.ListQuery the way the three
// rollup reads do, and that is a difference of kind rather than of style: those
// three are list routes and their query is a request, while this is a rule about
// one cluster and its pair is the cluster's identity. A caller that wants the
// count rather than the answer takes DatabaseCounts.
//
// An unknown pair reads as zero databases and is therefore reportable, which is
// the requirement's own answer for the empty case read the same way it reads for
// a one-database cluster. What a page does with "not reportable" — hides the
// column, hides the chart, or renders the note R5.3 makes mandatory for a family
// with no source — is R5.4's page half's question, not this method's.
func (s *Store) TupleSizeReportable(ctx context.Context, namespace, cluster string) (bool, error) {
	counts, err := s.DatabaseCounts(ctx, api.ListQuery{Namespace: namespace, Cluster: cluster})
	if err != nil {
		return false, err
	}
	c := counts[clusterKey(namespace, cluster)]
	return c.reportable(s.cfg.TupleSizeDatabaseLimit), nil
}

// rollupGroup is the (namespace, cluster, bucket) triple collapseDatabaseRollups
// counts databases within. The bucket is stored as the schema stores it —
// unix(r.Bucket) — rather than as the time.Time the row carries, so two rows
// written from the same minute group together whatever reading the clock took on
// the way there.
type rollupGroup struct {
	ns, cluster string
	bucket      int64
}

// collapseDatabaseRollups applies R5.4's aggregate rule to a batch on its way
// into dimension_rollup: within each (namespace, cluster, bucket), a group whose
// distinct database names exceed the limit becomes one row named
// AggregatedDatabase carrying the summed load.
//
// Per bucket rather than per batch. A collector round is one bucket, so the two
// are the same in production; the key is the bucket anyway because
// PutDimensionRollups takes rows as data and a batch is not guaranteed to be one
// round — and a grouping that spanned two minutes would collapse each minute's
// databases against the other's, which is the count-inflation error
// DatabaseCounts documents from the other direction.
//
// The other four kinds pass through untouched. R5.4 names *database* metrics, and
// a KindTag row is a tag that happens to carry a datname key, not a database;
// folding those would make the tag dimension answer to a threshold about size.
//
// Order is preserved by emitting the collapsed row at the position of the first
// database row of its group and dropping the rest. The write path inserts in the
// order it is given, so a batch that mixes clusters and kinds comes out in the
// same shape with N rows replaced by one — which is what makes the row count the
// guard changes observable in a test.
func collapseDatabaseRollups(limit int, rows []DimensionRollup) []DimensionRollup {
	if limit <= 0 {
		limit = DefaultDatabaseAggregateLimit
	}
	out := make([]DimensionRollup, 0, len(rows))

	// The count is taken before anything is summed, so a group that does not
	// exceed the limit is returned row-for-row and no load column is touched.
	named := map[rollupGroup]map[string]struct{}{}
	for _, r := range rows {
		if r.Kind != KindDatabase || r.Datname == AggregatedDatabase {
			continue
		}
		k := rollupGroup{r.Namespace, r.Cluster, unix(r.Bucket)}
		if named[k] == nil {
			named[k] = map[string]struct{}{}
		}
		named[k][r.Datname] = struct{}{}
	}
	collapse := map[rollupGroup]bool{}
	for k, dbs := range named {
		if len(dbs) > limit {
			collapse[k] = true
		}
	}
	if len(collapse) == 0 {
		return rows
	}

	emitted := map[rollupGroup]bool{}
	for _, r := range rows {
		k := rollupGroup{r.Namespace, r.Cluster, unix(r.Bucket)}
		if r.Kind != KindDatabase || !collapse[k] {
			out = append(out, r)
			continue
		}
		if emitted[k] {
			continue
		}
		emitted[k] = true
		out = append(out, sumDatabaseRollups(rows, k))
	}
	return out
}

// sumDatabaseRollups is the aggregated row a collapsing group becomes: one
// DimensionRollup named AggregatedDatabase whose eight load columns are the sums
// of every database row the group holds — including any row the group already
// carried, which is what a store written under a different limit looks like.
//
// Summing rather than averaging is what the requirement's "a single aggregated
// value" means for a load column: Cloud SQL's aggregated per-database metric is
// the instance's total, and a mean would make the number fall as databases were
// added while doing nothing. The dimension fields other than the name are the
// empty string: the collapsed row is a database dimension of one database with no
// name, and Dimensions.validate's exclusivity rule rejects every field the kind
// does not own — of which the name is the only one it owns.
func sumDatabaseRollups(rows []DimensionRollup, k rollupGroup) DimensionRollup {
	total := DimensionRollup{}
	for _, r := range rows {
		if r.Kind != KindDatabase || unix(r.Bucket) != k.bucket {
			continue
		}
		if r.Namespace != k.ns || r.Cluster != k.cluster {
			continue
		}
		l := r.Load
		total.Load.Calls += l.Calls
		total.Load.TotalExecMs += l.TotalExecMs
		total.Load.CPUMs += l.CPUMs
		total.Load.IOWaitMs += l.IOWaitMs
		total.Load.RowsReturned += l.RowsReturned
		total.Load.SharedBlocksHit += l.SharedBlocksHit
		total.Load.SharedBlocksRead += l.SharedBlocksRead
		total.Load.LockWaitMs += l.LockWaitMs
	}
	total.Dimensions = Dimensions{Kind: KindDatabase, Datname: AggregatedDatabase}
	total.Namespace, total.Cluster = k.ns, k.cluster
	// The collapsed row carries the first contributing row's pod. The fold's key
	// (rollupGroup) has no pod member, so a batch that mixed pods collapses
	// across them and no single pod is *the* pod; the first row's is as
	// representative as any, deterministic given the batch order, and the reads
	// are pod-transparent either way (dimensionRows sums over pods). In
	// production the batch is one PutSnapshots call — one pod's round — so the
	// member is constant and this is a formality.
	total.Pod = firstPod(rows, k)
	total.Bucket = time.Unix(k.bucket, 0).UTC()
	return total
}

// firstPod is the pod of the first row belonging to group k, or "" when the
// group has none — sumDatabaseRollups' carrier for the collapsed row's PK
// member, defined as a lookup so the fold loop above stays a sum.
func firstPod(rows []DimensionRollup, k rollupGroup) string {
	for _, r := range rows {
		if r.Kind != KindDatabase || unix(r.Bucket) != k.bucket {
			continue
		}
		if r.Namespace != k.ns || r.Cluster != k.cluster {
			continue
		}
		return r.Pod
	}
	return ""
}

// foldDimensionRows is the read-path half of the rule: the same fold over the
// rows a SELECT returned, so Databases answers to R5.4's limit whatever limit the
// store was written under.
//
// The grouping is the pair alone and not the pair plus a bucket, which is the
// read path's shape rather than a second rule: dimensionSelectSQL GROUPs BY the
// key, the namespace and the cluster, so the rows arriving here have already been
// summed across the window and carry no bucket. The count is therefore over the
// window's distinct names, the same count DatabaseCounts takes — which is why the
// write path and this agree on one threshold rather than on two.
//
// A group with a single named database is returned as it came: one database is
// below every limit the two knobs can take, and folding it would put a starred
// row in a table with one database in it.
func foldDimensionRows(rows []dimensionRow, limit int) []dimensionRow {
	if limit <= 0 {
		limit = DefaultDatabaseAggregateLimit
	}
	out := make([]dimensionRow, 0, len(rows))

	named := map[string]map[string]struct{}{}
	for _, r := range rows {
		if r.key == AggregatedDatabase {
			continue
		}
		g := r.namespace + "\x00" + r.cluster
		if named[g] == nil {
			named[g] = map[string]struct{}{}
		}
		named[g][r.key] = struct{}{}
	}

	emitted := map[string]bool{}
	for _, r := range rows {
		g := r.namespace + "\x00" + r.cluster
		if len(named[g]) <= limit {
			out = append(out, r)
			continue
		}
		if emitted[g] {
			continue
		}
		emitted[g] = true
		out = append(out, sumDimensionRows(rows, g))
	}
	return out
}

// sumDimensionRows is the read-path aggregate row: the eight columns summed over
// every row of one pair whose distinct names exceed the limit. The arithmetic is
// the same eight additions sumDatabaseRollups performs over the write side's row
// type, and it is repeated rather than shared because the two shapes are the
// table read two ways — []DimensionRollup as written and []dimensionRow as
// scanned — and a generic fold over them would be a third spelling of the eight
// columns the schema already names.
func sumDimensionRows(rows []dimensionRow, group string) dimensionRow {
	var total dimensionRow
	for _, r := range rows {
		if r.namespace+"\x00"+r.cluster != group {
			continue
		}
		total.calls += r.calls
		total.totalExecMs += r.totalExecMs
		total.cpuMs += r.cpuMs
		total.ioWaitMs += r.ioWaitMs
		total.rowsReturned += r.rowsReturned
		total.sharedHit += r.sharedHit
		total.sharedRead += r.sharedRead
		total.lockWaitMs += r.lockWaitMs
	}
	total.key = AggregatedDatabase
	parts := splitClusterKey(group)
	total.namespace, total.cluster = parts[0], parts[1]
	return total
}

// splitClusterKey is clusterKey's inverse: topn.go joins the pair with a NUL, so
// the split is on that byte and not on the empty string.
func splitClusterKey(k string) [2]string {
	for i := 0; i < len(k); i++ {
		if k[i] == 0 {
			return [2]string{k[:i], k[i+1:]}
		}
	}
	return [2]string{k, ""}
}

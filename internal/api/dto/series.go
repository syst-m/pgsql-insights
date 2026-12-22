// R8.11's batched-series response types (GET /api/v1/insights/queries/series).
//
// These two structs live here, not in internal/api, because of who has to
// produce them. `internal/api.QuerySeriesSource` — the read interface the batch
// route depends on — has `QuerySeries(...) ([]QuerySeries, error)` in its
// method set, so the Phase 3 store that implements it would have to import
// internal/api, its own consumer, to name its own return type. The dto package
// is the leaf every consumer can import: internal/api already does, and
// internal/store will. The same argument put QuerySeriesEnvelope here a month
// earlier (it is `dto.Envelope[QuerySeries]`, aliased in series.go), and the
// one A5 raised in dto/queries.go's header — "moving the series types into dto
// is a change to A2's file and is flagged as such rather than made here" — is
// the change this file makes.
//
// internal/api keeps both names as aliases (series.go), so every existing
// `api.QuerySeries` spelling — the interface, the empty source, the tests, the
// OpenAPI annotation table's `Go:` fields — keeps compiling and keeps naming the
// one definition. That is the alias half of the pattern, not a compatibility
// shim: an alias creates no second type, so there is nothing for the two names
// to disagree about.

package dto

import "time"

// QuerySeriesPoint is one minute of one fingerprint's series. Six of its seven
// values are R9.4's aggregate family members, named from the member list in
// promql_catalogue.go rather than re-invented here: execution_time, rows,
// shared_blocks_hit, shared_blocks_read, lock_time, io_time. The seventh is
// Calls, and it is not one of them — R9.4's list has no call-count member and
// promql_catalogue.go carries no such entry. It is here because this type is
// the per-minute form of the row R3.2 labels `Times called` (queries.go's
// TimesCalled), and the store has always had the number — query_rollup.calls,
// selected by seriesSQL and scanned into seriesRow.calls — with no field to
// put it in.
//
// Carrying all seven per point is what lets one response serve both R10.6's row
// sparkline and R10.7's Query Detail chart, and it is why the route takes no
// `metric=` parameter — R8.11's signature does not name one, and a per-metric
// request would need seven requests per page to fill one table of sparklines,
// which is the R10.14 budget spent on the wrong thing.
//
// io_time is the member the requirements.md ruling at 5668cb3 admitted to the
// list — the second admission after lock_time — and it is the one value here
// with no metric of its own: its catalogue entry is derived, the sum of the two
// block-time counters, which is the same derivation R3.2's Load by IO wait
// column publishes as `loadByIOWaitMs` on a list row. The store keeps the
// number in milliseconds (`query.io_wait_ms`, `query_rollup.io_wait_ms`), so
// the value here is that column over `msPerSecond`, the way
// ExecutionTimeSeconds is `total_exec_ms` over the same constant. The store's
// batched read now selects the column: internal/store/series.go's `seriesSQL`
// carries all seven value columns as of A5's 9a16c71, so the value here is the
// column's and not the zero the type used to supply. Until that commit this
// paragraph said the select had not landed — it was written against the
// six-column read and outlived it by one commit, which is the whole cost of
// describing a sibling file in prose no tool checks: the file moved, the
// description did not, and nothing went red.
//
// float64 for the four that always have a value, because that is the type the R9.4
// metric family carries (a Prometheus sample value); a per-minute delta derived
// from a counter is not necessarily integral even when the underlying count is.
// R8.3's ruling at 7cecc49 makes the two whose source can be absent —
// LockTimeSeconds and IOTimeSeconds — `*float64`: the wire says "no value" with
// `null`, not with a sentinel number, and the document says `nullable: true` on
// both. The store's -1 lock-wait code is what the pointer is for —
// internal/store/series.go's `point` now leaves the field nil rather than minting
// a seconds value out of a code, which is also the end of the "-0.001 is the code
// divided by a unit conversion" problem the field used to carry. IOTimeSeconds is
// never nil in practice (its column is NOT NULL with no code, per the store's
// seriesSQL doc), so its pointer is the contract's, not the data's.
type QuerySeriesPoint struct {
	// Timestamp is the start of the minute, RFC 3339 in UTC (R10.21: every
	// timestamp the API emits is RFC 3339 UTC, and R8.4's meta.generatedAt is
	// the same type for the same reason).
	Timestamp time.Time `json:"timestamp"`

	ExecutionTimeSeconds float64  `json:"executionTimeSeconds"`
	Rows                 float64  `json:"rows"`
	SharedBlocksHit      float64  `json:"sharedBlocksHit"`
	SharedBlocksRead     float64  `json:"sharedBlocksRead"`
	LockTimeSeconds      *float64 `json:"lockTimeSeconds"`
	IOTimeSeconds        *float64 `json:"ioTimeSeconds"`

	// Calls is the minute's execution count: query_rollup.calls, the per-minute
	// counterpart of QueryView.TimesCalled (R3.2's `Times called`). int64 and not
	// *float64 — the column is INTEGER NOT NULL with no sentinel to encode, which
	// is the same reason Rows is a plain float64 and not one of the *float64 that
	// R8.3's ruling at 7cecc49 reserves for the two fields whose source can be
	// absent. A count has no "no value" to spell, so a pointer here would carry
	// nothing the type does not already carry.
	Calls int64 `json:"calls"`
}

// QuerySeries is one requested fingerprint's answer.
//
// The label set is R9.3's contract. namespace and cluster are always present
// because the request is scoped to them. pod and instanceRole are present only
// when the answer is a single instance's — R5.7's compare-up-to-5 needs the
// (namespace, cluster, pod) triple to label a per-instance series — and empty
// when the points aggregate across the cluster's instances, which is what
// R10.6's table row asks for and why one entry per fingerprint is possible at
// all. datname and usename are R9.3's database/user additions and the other
// half of R9.4's row identity (per cluster, db, user). queryid is R9.5b's
// secondary, informational identifier: R3.4 is why it is optional and why it is
// never the key — `fingerprint` is.
//
// Points is `[]`, never null, for a fingerprint the store has never seen: an
// absent array and an empty one mean the same thing to the UI, and R8.3's house
// rule (and clusters_test.go's TestEmptyFleetRendersArrayNotNull) is that the
// API says "none" with `[]`.
type QuerySeries struct {
	Fingerprint  string `json:"fingerprint"`
	QueryID      string `json:"queryid,omitempty"`
	Namespace    string `json:"namespace"`
	Cluster      string `json:"cluster"`
	Pod          string `json:"pod,omitempty"`
	InstanceRole string `json:"instanceRole,omitempty"`
	Datname      string `json:"datname,omitempty"`
	Usename      string `json:"usename,omitempty"`

	Points []QuerySeriesPoint `json:"points"`
}

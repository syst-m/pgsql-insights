// R4.3's wait-event analysis — the bodies of GET /api/v1/insights/wait-events
// and GET /api/v1/insights/wait-event-types.
//
// Three types, one per thing the two requirements ask the API to produce:
//
//   - WaitEventBucketView — one `wait_event_type` × `wait_event` cell of R4.3's
//     live rollup, plus the sessions currently in it (R10.9's drill)
//   - WaitEventsResponse  — the first route's body: those buckets, the session
//     rows they name, and R8.4's meta
//   - WaitEventTypeView   — one row of the windowed per-type rollup R4.3's
//     "Wait event types" tab carries (parity row G12), served by the second
//     route as `dto.Envelope[dto.WaitEventTypeView]`
//
// They share one file because the package groups by resource rather than by route,
// and because the three are one subject: WaitEventBucketView and WaitEventTypeView
// are keyed by the same pg_stat_activity column and answer different questions
// about it (an instant, and a window), which is why the file says so at the type
// rather than leaving a reader to guess. WaitEventTypesEnvelope is *not* here —
// the envelope aliases live beside the handler that encodes them, the way
// ClientAddressesEnvelope lives beside its route.
//
// WHY A NAMED STRUCT AND NOT `Envelope[WaitEventBucketView]`. R8.4 states the
// envelope once as `dto.Envelope[T]` (clusters.go:21 is its `Meta`), and the
// reason this route is not the generic is the same one `ActiveQueriesResponse`
// (sessions.go:286) gives for itself: the generic has exactly two keys — `data`
// and `meta` — and R10.9's page needs two payload sections, the buckets and the
// rows the buckets reference. Putting the sessions in `meta` is not an option
// either: R8.4 reserves meta for paging and R10.22's partial-render contract, and
// a per-route payload field in a shared meta is the second-copy mistake in the
// other direction. So this is a named struct with the generic's two keys plus
// R10.9's one, and the document will publish it as such — the third named body
// that is not the generic, after sessions.go:286 and sessions.go:321.
//
// WHY THE FIELD LIST IS NOT INVENTED HERE. Every field is the projection of a
// field on `collector.WaitEventCount` (internal/collector/activity.go:624), the
// type `WaitEventRollup` (activity.go:690) builds from a session set, and whose
// own docblock calls it "one cell of R4.3's `wait_event_type` × `wait_event`
// counts" (activity.go:623). The requirement's rollup is therefore not re-derived
// from the requirement text here; it is read off the struct that was written
// against that requirement, tested against the live clusters, and already sorted
// the way the page sorts it (activity.go:713: count desc, then type, then event).
// That is the difference between importing a contract and restating it — and the
// restatement is what broke the UI's types once already.
//
// THE ROUTE'S STATUS. The path is `fe56084:api/x-planned-paths.yaml:146`'s, listed as
// `R4.3, R10.9 (was: R4, R10.7)`, and it leaves that manifest in the same commit
// as the handler that serves it — the rule the file states for its own entries
// ("so this commit deletes the entry rather than marking it",
// api/x-planned-paths.yaml:120). The handler is A2's `internal/api/wait_events.go`
// and imports this file; the DTO lands first so the handler's import resolves the
// moment it is written, and neither slot commits a reference to a type that does
// not exist yet.
//
// THE CONSUMER TODAY, AND WHY THIS COMMIT EXISTS. The page already renders:
// `web/src/components/WaitEventsChart.tsx` draws R10.9's bars from
// `ActiveQueriesResponse`, and its header (WaitEventsChart.tsx:20-23) records the
// ruling that made it do so — "there is no `/insights/wait-events` DTO and the
// page renders from `ActiveQueriesResponse`". That sentence is what this struct
// reverses, and the reversal removes a second copy of a contract in the process:
// the chart's own docblock says its "grouping rules mirror the Go rollup instead
// of inventing a client-side one", and then mirrors it by hand-copying the
// algorithm — group by the pair, sort count desc → type → event — in TypeScript.
// With this response the chart reads buckets instead of recomputing them.
//
// One divergence between the two is settled here rather than carried. The Go
// rollup skips a session with no wait event (activity.go:697), because a session
// that is not waiting has nothing to roll up; the chart keeps those as their own
// bucket so the bars sum to the header's session count "instead of silently
// falling short of it" (WaitEventsChart.tsx:28). The requirement is on the Go
// side — R4.3's tabs list wait events, and "no wait event" is not one — so the
// response follows activity.go:697 and the header number comes from `meta.total`,
// which is R8.4's pre-cut count and is what lets the page say "12 of 19 backends
// are waiting" instead of making the bars reconcile themselves. The chart's
// bucket is A4's file to change; this file only states which rule wins.
package dto

// WaitEventBucketView is one cell of R4.3's `wait_event_type` × `wait_event`
// rollup — one bar of R10.9's chart, and the row its "Wait events" tab lists.
//
// It is the API projection of collector.WaitEventCount (activity.go:624), field
// for field, with one addition and one change of spelling:
//
//   - the addition is `sessionPids`, because R10.9's third clause ("the sessions
//     currently in each") is a property of the cell, not of the page: the drill
//     belongs to the event, so the event names its sessions.
//   - the spelling is `unknownWaitEvent`, not the collector's `Unknown`/`Unknown`.
//     The concept already has a wire spelling in this package —
//     `SessionView.UnknownWaitEvent`, sessions.go:95 — and a second spelling of
//     one concept in a second file is the second copy R16.8 exists to prevent, the
//     same way sessions.go:122 spells a query id `queryid` to match QueryView
//     rather than `queryId` to match Go's usual camelCase.
type WaitEventBucketView struct {
	// WaitEventType is pg_stat_activity.wait_event_type — the first half of the
	// pair R4.3 groups on, spelled as sessions.go:86 spells it on a session row.
	WaitEventType string `json:"waitEventType"`

	// WaitEvent is pg_stat_activity.wait_event, the second half of the pair.
	WaitEvent string `json:"waitEvent"`

	// Count is the number of backends in this cell — R4.3's "counts", and the
	// value the bar's length and the tab's count column both render.
	//
	// It is carried rather than computed by the UI from `sessionPids` for the
	// reason R4.1 carries ScorecardView.Total (sessions.go:212) beside its own
	// list: the collector counts over the whole session set while the list is
	// capped at collector.MaxSessions (activity.go:111, R4.1's top-50), so a cell
	// can legitimately report 12 and name 9 of them. A count the UI derived from
	// the rows it happened to receive would change when the list was truncated,
	// which is the contradiction activity.go:599 records.
	Count int `json:"count"`

	// UnknownWaitEvent is R4.3's validation verdict for this cell: the pair is
	// absent from the `pg_wait_events` catalogue the collector validated it
	// against. Its meaning is "absent from a catalogue that exists", so it is
	// false on PG13–PG16 by construction — the collector's field doc at
	// activity.go:200 is the argument, and the cell carries it rather than
	// dropping it because a rollup that labels event names has to say which of
	// its labels it could not verify.
	UnknownWaitEvent bool `json:"unknownWaitEvent"`

	// SessionPids are the backends in this cell, by the same integer
	// `SessionView.Pid` (sessions.go:54) carries and R4.5's terminate route
	// addresses.
	//
	// Pids rather than nested SessionViews, for the reason sessions.go:252 gives
	// for BlockingChainView's shape in the opposite direction: a session appears
	// in exactly one cell (a backend has one wait event at a time), so nesting the
	// rows inside the cell would put each row in the response twice — once as a
	// row and once as somebody's bucket-mate — with nothing guaranteeing the two
	// copies agree. The rows live once in `WaitEventsResponse.Sessions` and the
	// cells point at them, which is what makes the fixture's arithmetic test
	// (wait_events_test.go's TestWaitEventBucketArithmeticMatchesRows) a check
	// rather than a formality.
	//
	// Empty array, never null, for the usual dto reason.
	SessionPids []int `json:"sessionPids"`
}

// WaitEventsResponse is the body of GET /api/v1/insights/wait-events: R4.3's
// rollup, the session rows its cells name, and R8.4's envelope metadata.
//
// The three keys are the three things R10.9's page shows — the bars, the rows
// behind them, and the partial-render state — and the reason they are three keys
// rather than one nested tree is on WaitEventBucketView: the buckets reference
// the rows, so the rows appear once.
//
// The source returns this type with `meta` left zero and the handler fills it in,
// which is the division sessions.go:281 documents for the active-queries route:
// `generatedAt` is a property of the response, not of the round that produced the
// rows, and a source that stamped it would be answering "when was this page
// served" from inside the data.
type WaitEventsResponse struct {
	// Buckets is R4.3's rollup in the order the collector produces it: count
	// desc, then type, then event (activity.go:713). Never null — an empty rollup
	// marshals to [], which is the answer for a cluster where every backend is
	// idle and is not the same answer as a missing key.
	Buckets []WaitEventBucketView `json:"buckets"`

	// Sessions is the rows the buckets' pids name, projected from the same
	// session set the rollup was computed over — so a cell's pid always resolves
	// here unless R4.1's top-50 cut removed the row, which is the asymmetry
	// Count documents.
	//
	// It is the same SessionView the active-queries route serves (sessions.go:50),
	// not a wait-events-shaped row: R10.9's drill shows sessions, and a second
	// projection of the same session in the same package is the mistake this
	// package's docblock exists to stop.
	Sessions []SessionView `json:"sessions"`

	// Meta is R8.4's envelope metadata, identical in shape to every other list
	// route's. `total` is `len(sessions)` — the rows served, not the count the
	// rollup was computed over; that count is PreCutSessions, the field below.
	Meta Meta `json:"meta"`

	// PreCutSessions is the session count the rollup in `buckets` was computed
	// over. R4.1's top-50 cut (collector.TopSessions, activity.go:801) caps
	// `sessions` at 50 rows while the buckets count every backend, so above 50
	// backends `meta.total` is not that number and this is. ActiveQueriesResponse
	// answers the same question with `scorecard.total` (active_queries.go:243-247);
	// this route has no scorecard, so the count gets its own field. The projection
	// sets it and the handler passes it through — unlike `meta`, which the source
	// leaves zero for the handler to stamp (the docblock above).
	PreCutSessions int `json:"preCutSessions"`
}

// WaitEventTypeView is one row of GET /api/v1/insights/wait-event-types: the
// wait-event-type rollup Cloud SQL's Enterprise-Plus "Wait event types" tab
// carries, and the fourth rollup row web/src/components/RollupTable.tsx renders
// — the table behind WaitEventsChart.tsx's bars, which drew bars with no table
// behind them until this type existed (parity row G12).
//
// # Why this is not WaitEventBucketView
//
// Both types are keyed by the same pg_stat_activity column and both carry a count,
// so the difference has to be stated rather than assumed. The bucket is a *live
// snapshot*: Count is the number of backends waiting in the cell right now, which
// is the set R4.1's top-50 list shows and R10.9's drill opens. This row is a
// *windowed rollup*: Count is the number of waits of this type the window
// counted, and the two columns beside it — avg and total time in wait — are the
// quantities a snapshot cannot answer at all. Cloud SQL's tab carries exactly
// those three plus percent load, and that set is what this struct carries.
//
// Neither is derived from the other. A snapshot taken at one instant says nothing
// about how long anything waited over a window, and a window total says nothing
// about who is waiting now — so the two routes are separate payloads rather than
// one route with a mode flag.
//
// # The four columns, and why LoadColumns is not embedded
//
// R3.7's three rollups (dto/dimensions.go) each embed LoadColumns anonymously,
// because R3.7 states "the same load columns as R3.2" of all four of the
// dimensions it names — and wait_event_type is not one of R3.7's four. This row
// belongs to R4.3 and its tab, and the parity row that asked for it names the
// columns it carries: avg time in wait, total time in wait, wait event type count
// and percent load. So R3.2's eight load columns are absent by the row's own
// wording rather than by omission, and WaitEventTypeView is deliberately outside
// TestLoadColumnsAreSharedByEveryRollup's list (dto/queries_test.go) — that test
// enforces R3.7's clause and R3.7 does not name this dimension. A later ruling
// that adds the load columns to this row would be an addition, not a repair.
//
// Namespace and Cluster are the pair R8.4's third amendment makes mandatory on
// every row whose route can return rows from more than one cluster, exactly as
// they are on the three dimensions.go rows: this route takes only R8.4's
// ListQuery, whose namespace and cluster are optional filters, so an unfiltered
// call spans the fleet and the row has to name the cluster its waits were
// measured in.
type WaitEventTypeView struct {
	// WaitEventType is pg_stat_activity.wait_event_type — `Lock`, `BufferIO`,
	// `IPC`, `Activity`, `WAITS` and the rest of the catalogue — and the same
	// field WaitEventBucketView leads with, spelled the same way on the wire
	// (`waitEventType`) rather than as a second name for one column. R16.8's
	// one-copy rule applies to the vocabulary of a type's own key.
	WaitEventType string `json:"waitEventType"`

	// Namespace and Cluster name the cluster this row's waits were measured in.
	// Neither carries omitempty: the pair is a required identity, and an omitted
	// key would be a different answer from an empty one.
	Namespace string `json:"namespace"`
	Cluster   string `json:"cluster"`

	// AvgTimeInWaitMs is the tab's `Avg time in wait`: TotalTimeInWaitMs over
	// Count, or 0 when Count is 0. It is a mean over a window the way
	// LoadColumns.AvgExecTimeMs is — the two are different quantities, this one
	// averaging waits and that one averaging executions — and a float64 rather
	// than an int, because a mean of milliseconds is 18.4 ms and rounding it to
	// 18 would hide the difference between two clusters that both wait.
	AvgTimeInWaitMs float64 `json:"avgTimeInWaitMs"`

	// TotalTimeInWaitMs is the tab's `Total time in wait`: the window's summed
	// time in wait attributed to this type. It is this row's load column — the
	// column the table sorts by by default and the denominator `pctLoad` is
	// measured against — where LoadByTotalTime is R3.7's three's load column.
	TotalTimeInWaitMs float64 `json:"totalTimeInWaitMs"`

	// Count is the tab's wait event type count over the window: how many waits of
	// this type the rollup counted. int64 rather than WaitEventBucketView.Count's
	// `int`, for the reason LoadColumns.TimesCalled is: this is a count over a
	// window and grows with the window, where a snapshot's count is bounded by
	// the number of backends and never grows at all.
	Count int64 `json:"count"`

	// PctLoad is the tab's `percent load` column: this type's share of the
	// window's total wait time, as a percentage. The rows of one cluster's page
	// sum to 100 across the types the rollup counted, up to the rounding of one
	// decimal place — the arithmetic test in wait_event_types_test.go is the
	// check on the fixture. Spelled `pctLoad` and not `pctLoadByQueries`
	// because the denominator is wait time and not the queries category.
	PctLoad float64 `json:"pctLoad"`
}

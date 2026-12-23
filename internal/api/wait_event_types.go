// G12's wait-event-type rollup — GET /api/v1/insights/wait-event-types.
//
// # Which requirements ask for this
//
// R4.3 names the surface: its rollup covers Cloud SQL's "Wait event types" and
// "Wait events" tabs, and this route serves the first of the two. R10.9 names the
// page — a donut/bar by `wait_event_type` with a drill to per-event counts — and
// the bars are WaitEventsChart.tsx; the table that sits behind them is the missing
// half parity row G12 records, the table RollupTable.tsx serves for the Database,
// User and ClientAddress views and had no fourth view.
//
// R8.4 supplies the parameter set and R8.10 the cursor, because the route is a
// list route like the three it stands beside; R16.8 supplies the shape of the row,
// which is why dto.WaitEventTypeView is declared beside dto.WaitEventBucketView
// rather than in a file of its own and why `count` and `waitEventType` are spelled
// as WaitEventBucketView spells them.
//
// # The path string
//
// `/api/v1/insights/wait-event-types`, plural — the form the three rollup routes
// already set (`/insights/databases`, `/insights/users`,
// `/insights/client-addresses`) and the form a paged list route takes rather than a
// singular one. It is a distinct path from `/insights/wait-events`, not a mode of
// it: one answers "who is waiting right now" and the other answers "how much did
// each kind wait over this window", and dto/wait_events.go gives the argument for
// the two being separate payloads.
//
// Unlike the three above it was never an entry in api/x-planned-paths.yaml — R8.2's
// catalogue lists the twenty endpoints the requirement names and a per-type rollup
// tab is not one of them — so it arrives under `paths` in api/openapi.yaml directly,
// and the manifest's disjointness invariant (R8.1c) is untouched.
//
// # Sort keys
//
// Five, one per json tag on the row: `waitEventType`, `avgTimeInWaitMs`,
// `totalTimeInWaitMs`, `count` and `pctLoad`. A sort key is the field's wire
// spelling and not a second name for it — the rule every route in this package
// follows — so the five consts below are the five tags and nothing else. The
// default is `-totalTimeInWaitMs` descending, which is this row's load column and
// the analogue of the three siblings' `-loadByTotalTime`.
//
// # Who produces the rows
//
// The store. This is a windowed rollup rather than a live read, so it is the
// dimension-rollup family's job and not the collector's, and the source interface
// below is the store-shaped one ClientAddressesSource is: the handler hands the
// parsed query down and the implementation answers with the rows that match it,
// because the handler pages them and that is what makes `meta.total` mean R8.4's
// "matching objects before the page was cut". The store method that implements it
// is A5's; until it lands, `emptyWaitEventTypesSource` answers and the route
// serves `[]` with `total: 0`, which is a true answer for a process with no store
// and not the 404 R14.7 forbids.
package api

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/syst-m/pgsql-insights/internal/api/dto"
)

// WaitEventTypesPath is G12's route, named once so server.go's registration, this
// handler, wait_event_types_test.go and api/openapi.yaml all spell it identically
// — the ClientAddressPath pattern (client_addresses.go). The const is singular
// because the Go identifier names the dimension and the route is the plural, the
// same asymmetry ClientAddressPath and ClientAddressView make.
const WaitEventTypesPath = "/api/v1/insights/wait-event-types"

// WaitEventTypesEnvelope is the response body of GET /api/v1/insights/wait-event-types:
// an alias over R8.4's one generic, named so the document has something to `$ref`
// without creating a second envelope. It is declared here rather than in the dto
// because the envelope aliases live beside the handler that encodes them —
// ClientAddressesEnvelope in client_addresses.go, TagsEnvelope in tags.go — while
// the *row* lives beside the resource it describes.
type WaitEventTypesEnvelope = dto.Envelope[dto.WaitEventTypeView]

// The five sort keys. Each is its json tag exactly, per the rule in the header.
const (
	SortWaitEventType     = "waitEventType"
	SortAvgTimeInWaitMs   = "avgTimeInWaitMs"
	SortTotalTimeInWaitMs = "totalTimeInWaitMs"
	SortCount             = "count"
	SortPctLoad           = "pctLoad"
)

// waitEventTypesListQuerySpec is this route's sort vocabulary: the five keys above,
// and the default is the load column descending. It is the sibling of
// clientAddressesListQuerySpec with a dimension's own columns in place of the load
// columns R3.7 gives.
var waitEventTypesListQuerySpec = QuerySpec{
	Sorts: []string{
		SortWaitEventType, SortAvgTimeInWaitMs, SortTotalTimeInWaitMs,
		SortCount, SortPctLoad,
	},
	Default:     SortTotalTimeInWaitMs,
	DefaultDesc: true,
}

// WaitEventTypesQuery is the parsed query string of this route: R8.4's parameter
// set plus R8.10's cursor, aliased to ListQuery because R8.4 states it once for
// every list route.
type WaitEventTypesQuery = ListQuery

// parseWaitEventTypesQuery validates this route's parameters through the shared
// parser. No parameter is required; the route answers fleet-wide when `namespace`
// and `cluster` are absent, which is why the row carries both.
func parseWaitEventTypesQuery(q url.Values) (WaitEventTypesQuery, error) {
	return parseListQuery(q, waitEventTypesListQuerySpec)
}

// waitEventTypeIdentity is a row's unique key: R8.4's (namespace, cluster) pair,
// then the wait event type. The pair is the part R8.4's third amendment settled for
// every rollup row, and it matters most here: one wait event type is one category
// and the same type appearing under two clusters is the common case rather than an
// artefact of two clusters sharing a name, so the single-field key would collapse
// two rows into one cursor.
func waitEventTypeIdentity(v dto.WaitEventTypeView) string {
	return v.Namespace + "/" + v.Cluster + "/" + v.WaitEventType
}

// waitEventTypeSortKey sorts a row on one key, the identity appended as the
// tiebreaker. The milliseconds and percentage columns go through sortableFloat and
// the count through the same padded `%09d` LoadColumns.TimesCalled uses.
//
// Every key in waitEventTypesListQuerySpec has a case here, because a key the
// parser accepts but the switch omits compiles fine and silently sorts on the
// identity alone — the failure wait_event_types_test.go's per-key table exists to
// catch.
func waitEventTypeSortKey(v dto.WaitEventTypeView, key string) string {
	primary := v.WaitEventType
	switch key {
	case SortAvgTimeInWaitMs:
		primary = sortableFloat(v.AvgTimeInWaitMs)
	case SortTotalTimeInWaitMs:
		primary = sortableFloat(v.TotalTimeInWaitMs)
	case SortCount:
		primary = fmt.Sprintf("%09d", v.Count)
	case SortPctLoad:
		primary = sortableFloat(v.PctLoad)
	}
	return primary + "|" + waitEventTypeIdentity(v)
}

// sortWaitEventTypes orders rows by one key and direction — the named instantiation
// of the shared sortRowsBy, kept so a test can call it directly per key.
func sortWaitEventTypes(rows []dto.WaitEventTypeView, key string, desc bool) {
	sortRowsBy(rows, waitEventTypeSortKey, key, desc)
}

// pageWaitEventTypes pages a set of rows into R8.4's envelope.
func pageWaitEventTypes(rows []dto.WaitEventTypeView, q WaitEventTypesQuery, now time.Time) WaitEventTypesEnvelope {
	return pageRows(rows, q, waitEventTypeSortKey, dto.Meta{GeneratedAt: now})
}

// WaitEventTypesSource is the read side of the wait-event-type rollup as this route
// needs it: given a parsed query, every wait event type with waits in its scope and
// window. The contract on an implementation is the one QueryList states and
// rollups.go follows — return the rows that match q's scope, not a page, because
// the handler pages them and that is what makes `meta.total` mean R8.4's "matching
// objects before the page was cut".
//
// The store method that implements it is internal/store's (A5's pathspec), as
// ClientAddressesSource's is — the `var _ api.WaitEventTypesSource = (*Store)(nil)`
// assertion belongs on the implementing side for the import-cycle reason tags.go
// gives for the same shape.
type WaitEventTypesSource interface {
	WaitEventTypes(ctx context.Context, q ListQuery) ([]dto.WaitEventTypeView, error)
}

// emptyWaitEventTypesSource is the default, and it returns nil rows: pageRows turns
// that into `data: []` with total 0 and truncated false — the true answer for a
// process running without a store, which a 500 would falsify by implying the data
// is unreadable rather than absent.
type emptyWaitEventTypesSource struct{}

// WaitEventTypes implements WaitEventTypesSource by reporting no rows for any
// scope; the scope is not validated here for the reason emptyTagsSource gives.
func (emptyWaitEventTypesSource) WaitEventTypes(context.Context, ListQuery) ([]dto.WaitEventTypeView, error) {
	return nil, nil
}

// waitEventTypesSource is cfg.WaitEventTypes with the default applied, so a Config
// that sets nothing still serves the documented route and New needs no change. The
// field is read at request time, so assigning a source after New takes effect
// without rebuilding the server; the shared typed-nil caveat (2b63f1e) applies in
// its usual form.
func (s *Server) waitEventTypesSource() WaitEventTypesSource {
	if s.cfg.WaitEventTypes == nil {
		return emptyWaitEventTypesSource{}
	}
	return s.cfg.WaitEventTypes
}

// handleWaitEventTypes is G12's route, with the same three checks in the same order
// every list route uses: parameters, then readiness, then the rows paged. The
// ordering argument is client_addresses.go's and is not restated.
func (s *Server) handleWaitEventTypes(w http.ResponseWriter, r *http.Request) {
	q, err := parseWaitEventTypesQuery(r.URL.Query())
	if err != nil {
		writeErrorBody(w, http.StatusBadRequest, dto.NewError(dto.ErrInvalidRequest, err.Error()))
		return
	}
	if !s.readiness.Ready() {
		writeErrorBody(w, http.StatusServiceUnavailable,
			dto.NewError(dto.ErrNotReady, "discovery has not completed its first sync"))
		return
	}
	rows, err := s.waitEventTypesSource().WaitEventTypes(r.Context(), q)
	if err != nil {
		writeErrorBody(w, http.StatusServiceUnavailable,
			dto.NewError(dto.ErrUnavailable, fmt.Sprintf("wait event types are not readable: %v", err)))
		return
	}
	env := pageWaitEventTypes(rows, q, time.Now().UTC())
	s.logDebug("wait event types served",
		"route", WaitEventTypesPath,
		"namespace", q.Namespace,
		"cluster", q.Cluster,
		"sort", q.Sort,
		"rows", len(env.Data),
		"total", env.Meta.Total,
	)
	writeJSON(w, http.StatusOK, env)
}

// Tests for G12's wait-event-type rollup — GET /api/v1/insights/wait-event-types.
//
// The file repeats the shape client_addresses_test.go, databases_test.go and
// users_test.go establish for a rollup route, and the reasons those files give are
// theirs rather than restated here: R8.4's paging contract, R14.7's doc pairing, and
// the per-key sort table that is the only instrument for a switch which cannot fail
// to compile. As in all four, the fixture-canonicality test does *not* live here —
// dto/wait_event_types_test.go already byte-compares testdata/api/wait-event-types.json
// against the DTO's own marshalling — and the one fixture-derived assertion this file
// keeps is the one only this package can make: that the rows the *handler* emits are
// byte-identical to the fixture's.
//
// What this route's own shape costs the tests is one case. wait_event_types.go's
// header explains that the rows are a windowed rollup rather than a live read, so
// the source produces them and the handler never inspects `waitEventType` — which
// is the same exemption client_addresses_test.go records for `--pooler-attribution`.
// Nothing here tests the window itself; the handler's only job with the numbers is
// to page on them.
//
// The fixture's four rows are chosen so the five sort keys give four different
// answers rather than one. The three time/count columns disagree by construction —
// `avgTimeInWaitMs` puts BufferIO first, `count` puts IPC first, `totalTimeInWaitMs`
// and `pctLoad` put Activity first — and that is what makes TestWaitEventTypesSortKeys
// a check on the switch rather than a formality: the classic `sort=avgTimeInWaitMs`
// that silently sorts on `totalTimeInWaitMs` reorders the rows the other two keys
// agree on and would otherwise be invisible. `totalTimeInWaitMs` and `pctLoad` agree
// with each other for the same reason the sibling's loadByTotalTime and
// pctLoadByQueries do (dto/dimensions_test.go's TestDimensionFixtureLoadArithmetic):
// one is the window's partition and the other is that partition expressed as a
// percentage.
//
// Four rows is also the smallest set that makes the cursor walk interesting at the
// limit the tests use: at limit=2 the walk is two pages, the second of which is
// exactly full, which is the page shape a `truncated`/`nextCursor` disagreement shows
// up on — the sibling's three rows end on a short page instead.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	openapi "github.com/syst-m/pgsql-insights/api"
	"github.com/syst-m/pgsql-insights/internal/api/dto"
)

// ---------------------------------------------------------------------------
// helpers
// ---------------------------------------------------------------------------

// waitEventTypesFixturePath is R16.8's named location for this route's contract
// (repo-root testdata/api/wait-event-types.json), reached from this package's
// directory. The same file is the SPA's import and the subject of
// dto.TestWaitEventTypesFixtureIsCanonical; this is the third consumer.
const waitEventTypesFixturePath = "../../testdata/api/wait-event-types.json"

// loadWaitEventTypeFixture returns the frozen wait-event-type rows.
func loadWaitEventTypeFixture(t *testing.T) []dto.WaitEventTypeView {
	t.Helper()
	raw, err := os.ReadFile(waitEventTypesFixturePath)
	if err != nil {
		t.Fatalf("read %s: %v", waitEventTypesFixturePath, err)
	}
	var env WaitEventTypesEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatalf("parse %s: %v", waitEventTypesFixturePath, err)
	}
	if len(env.Data) == 0 {
		t.Fatalf("%s has no rows", waitEventTypesFixturePath)
	}
	return env.Data
}

// stubWaitEventTypes is a WaitEventTypesSource that returns a fixed answer and records
// the query it was asked, so the tests can assert the handler passed the *parsed*
// query through rather than the raw query string.
type stubWaitEventTypes struct {
	rows []dto.WaitEventTypeView
	err  error

	called int
	last   ListQuery
}

func (st *stubWaitEventTypes) WaitEventTypes(_ context.Context, q ListQuery) ([]dto.WaitEventTypeView, error) {
	st.called++
	st.last = q
	// The stub hands back a copy: pageRows sorts the slice it is given in place, and a
	// source that let the caller sort its own backing array would corrupt the next
	// request's order.
	rows := make([]dto.WaitEventTypeView, len(st.rows))
	copy(rows, st.rows)
	return rows, st.err
}

// newWaitEventTypesServer builds a ready Server whose only subsystem is G12's source.
// As for the three siblings, a process with no Fleet is ready once it is listening
// (R8.7(ii)), which is what makes the 200 paths reachable without a discovery stub.
func newWaitEventTypesServer(t *testing.T, src WaitEventTypesSource) *Server {
	t.Helper()
	s := New(Config{Listen: "127.0.0.1:0", WaitEventTypes: src})
	s.readiness.SetListening(true)
	return s
}

// getWaitEventTypes performs the request and decodes the 200 body, failing the test on
// either step, so a body that stops being valid JSON fails once with the body quoted.
func getWaitEventTypes(t *testing.T, s *Server, target string) WaitEventTypesEnvelope {
	t.Helper()
	rec := do(t, s, http.MethodGet, target)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s = %d, want 200\nbody: %s", target, rec.Code, rec.Body.String())
	}
	var env WaitEventTypesEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("GET %s: decode body: %v\nbody: %s", target, err, rec.Body.String())
	}
	return env
}

// ---------------------------------------------------------------------------
// route
// ---------------------------------------------------------------------------

func TestWaitEventTypesRouteRegistered(t *testing.T) {
	// The registration itself. server_test.go asserts the same URL answers something;
	// this asserts it is *this* handler, by decoding the body into
	// WaitEventTypesEnvelope and requiring the fixture's four `waitEventType` values
	// back. A response from the wait-events route (`/insights/wait-events`, the live
	// snapshot) has the keys `buckets`, `sessions`, `meta` and `preCutSessions`, so it
	// decodes to an empty Data here and the length check distinguishes the two.
	rows := loadWaitEventTypeFixture(t)
	env := getWaitEventTypes(t,
		newWaitEventTypesServer(t, &stubWaitEventTypes{rows: rows}), WaitEventTypesPath)

	if len(env.Data) != len(rows) {
		t.Fatalf("data has %d rows, want %d", len(env.Data), len(rows))
	}
	if env.Meta.Total != len(rows) {
		t.Errorf("meta.total = %d, want %d (R8.4: rows matching before the page was cut)",
			env.Meta.Total, len(rows))
	}
	if env.Meta.Truncated {
		t.Errorf("meta.truncated = true for %d rows at the default limit of %d",
			len(rows), DefaultLimit)
	}
	if env.Meta.NextCursor != "" {
		t.Errorf("meta.nextCursor = %q, want empty when the whole set fits in one page",
			env.Meta.NextCursor)
	}
}

// TestWaitEventTypeRowJSONMatchesFixture is the cross-check only this package can make:
// the rows the handler emits are byte-identical to the fixture's rows. dto's test
// proves the struct marshals to the fixture; this proves the *route* serves them — a
// handler that rebuilt the row from the live session set, dropped one of the tab's four
// columns, or emitted `null` where the envelope wants `[]` fails here and nowhere else.
func TestWaitEventTypeRowJSONMatchesFixture(t *testing.T) {
	rows := loadWaitEventTypeFixture(t)
	env := getWaitEventTypes(t,
		newWaitEventTypesServer(t, &stubWaitEventTypes{rows: rows}), WaitEventTypesPath)

	if len(env.Data) != len(rows) {
		t.Fatalf("served %d rows, fixture has %d", len(env.Data), len(rows))
	}
	// Compare as a set keyed by the row identity: the handler sorts, the file does not,
	// and pairing by index would test the sort rather than the projection.
	byType := map[string]dto.WaitEventTypeView{}
	for _, r := range env.Data {
		byType[r.WaitEventType] = r
	}
	for _, want := range rows {
		got, ok := byType[want.WaitEventType]
		if !ok {
			t.Errorf("waitEventType %q missing from the response", want.WaitEventType)
			continue
		}
		if d := canonical(t, got); d != canonical(t, want) {
			t.Errorf("row %q differs from the fixture:\n%s", want.WaitEventType, d)
		}
	}
}

// TestWaitEventTypesDefaultSourceIsAnEmptyPage covers the state the route ships in
// today: no store assigned, so the empty source answers. The three meta fields have to
// agree with each other — `data: []`, total 0, truncated false — because an empty
// `data` beside a non-zero total is the bug D18 exists to prevent.
func TestWaitEventTypesDefaultSourceIsAnEmptyPage(t *testing.T) {
	s := New(Config{Listen: "127.0.0.1:0"})
	s.readiness.SetListening(true)

	rec := do(t, s, http.MethodGet, WaitEventTypesPath)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s = %d, want 200\nbody: %s", WaitEventTypesPath, rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, `"data":[]`) {
		t.Errorf("body = %s, want `data` to be [] (not null) — R8.4's envelope always emits an array", body)
	}
	var env WaitEventTypesEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode: %v\nbody: %s", err, body)
	}
	if env.Meta.Total != 0 || env.Meta.Truncated {
		t.Errorf("meta = %+v, want total 0 and truncated false for an empty store", env.Meta)
	}
	if strings.Contains(body, "nextCursor") {
		t.Errorf("body carries a nextCursor for an empty page: %s", body)
	}
}

// TestWaitEventTypesPassesTheParsedQueryToTheSource is the reason the stub records its
// argument. A handler that parsed the query string, validated it, and then asked the
// source for *everything* would pass every other test in this file. Here it is the
// load-bearing case rather than one of several: the window is the route's whole
// subject, `from`/`to` are the only way a caller narrows it, and a source that ignored
// them would serve one window forever while every row still looked plausible.
func TestWaitEventTypesPassesTheParsedQueryToTheSource(t *testing.T) {
	st := &stubWaitEventTypes{rows: loadWaitEventTypeFixture(t)}
	s := newWaitEventTypesServer(t, st)

	const when = "2026-11-20T09:12:00Z"
	env := getWaitEventTypes(t, s, WaitEventTypesPath+
		"?namespace=open-webui&cluster=open-webui-pg"+
		"&sort=-pctLoad&limit=1&from="+when+"&to="+when)

	want := ListQuery{
		Namespace: "open-webui",
		Cluster:   "open-webui-pg",
		Sort:      "pctLoad",
		Desc:      true,
		Limit:     1,
		From:      time.Date(2026, 11, 20, 9, 12, 0, 0, time.UTC),
		To:        time.Date(2026, 11, 20, 9, 12, 0, 0, time.UTC),
	}
	if st.called != 1 {
		t.Fatalf("source called %d times, want 1", st.called)
	}
	// cursor is unexported and empty here (no cursor in the request), so a struct
	// comparison covers every field including it.
	if st.last != want {
		t.Errorf("source got %+v\n           want %+v", st.last, want)
	}
	// The limit was honoured by the pager, not just parsed: one row back, four still
	// matching. This is also the assertion that the source did not honour `limit`
	// itself — a source that returned one row would report total 1.
	if len(env.Data) != 1 {
		t.Errorf("data has %d rows, want 1 (limit=1)", len(env.Data))
	}
	if env.Meta.Total != len(st.rows) {
		t.Errorf("meta.total = %d, want %d — the limit cuts the page, not the count",
			env.Meta.Total, len(st.rows))
	}
}

func TestWaitEventTypesNotReady(t *testing.T) {
	// R8.7's rule applied to this route: 503 NotReady, not a 200 whose empty `data`
	// looks like a fleet with no waits. The second half is the ordering — the source
	// must not be read at all.
	st := &stubWaitEventTypes{rows: loadWaitEventTypeFixture(t)}
	s := New(Config{Listen: "127.0.0.1:0", WaitEventTypes: st})
	rec := do(t, s, http.MethodGet, WaitEventTypesPath)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("GET %s before start = %d, want 503", WaitEventTypesPath, rec.Code)
	}
	var body dto.ErrorBody
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.Error.Code != dto.ErrNotReady {
		t.Errorf("error code = %q, want %q", body.Error.Code, dto.ErrNotReady)
	}
	if st.called != 0 {
		t.Errorf("source was read %d times while not ready, want 0", st.called)
	}
}

func TestWaitEventTypesSourceErrorIsUnavailable(t *testing.T) {
	// The store's failure mode. R8.5's Unavailable, and the message carries the
	// underlying error so an operator sees *why*.
	boom := errors.New("sqlite: no such table: wait_event_type_rollup")
	rec := do(t, newWaitEventTypesServer(t, &stubWaitEventTypes{err: boom}),
		http.MethodGet, WaitEventTypesPath)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("GET %s = %d, want 503\nbody: %s", WaitEventTypesPath, rec.Code, rec.Body.String())
	}
	var body dto.ErrorBody
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.Error.Code != dto.ErrUnavailable {
		t.Errorf("error code = %q, want %q", body.Error.Code, dto.ErrUnavailable)
	}
	if !strings.Contains(body.Error.Message, boom.Error()) {
		t.Errorf("message %q does not carry the source error %q", body.Error.Message, boom)
	}
}

// ---------------------------------------------------------------------------
// parameter validation
// ---------------------------------------------------------------------------

// TestWaitEventTypesQueryValidation is R8.4's parameter set for this route. The
// messages are the ones openapi.yaml documents, so the documented and the emitted
// bodies agree, and the supported-sort list in the message is generated from the
// route's real vocabulary — which makes this the test that fails if a sort key is added
// to waitEventTypesListQuerySpec without being added to the document.
func TestWaitEventTypesQueryValidation(t *testing.T) {
	const sorts = "waitEventType, avgTimeInWaitMs, totalTimeInWaitMs, count, pctLoad"

	tests := []struct {
		target string
		want   string
	}{
		{WaitEventTypesPath + "?limit=0", "invalid limit: 0 is below the minimum of 1"},
		{WaitEventTypesPath + "?limit=5000", "invalid limit: 5000 exceeds the maximum of 500"},
		{WaitEventTypesPath + "?limit=abc", `invalid limit: "abc" is not an integer`},
		{WaitEventTypesPath + "?sort=bogus", `invalid sort: "bogus" (supported: ` + sorts + `; prefix "-" for descending)`},
		{WaitEventTypesPath + "?sort=-bogus", `invalid sort: "-bogus" (supported: ` + sorts + `; prefix "-" for descending)`},
		{WaitEventTypesPath + "?from=yesterday", `invalid from: "yesterday" is not RFC 3339`},
		{WaitEventTypesPath + "?to=2026-13-40", `invalid to: "2026-13-40" is not RFC 3339`},
		{WaitEventTypesPath + "?cursor=not-a-cursor", `invalid cursor: "not-a-cursor" is not a pgsi cursor`},
	}
	st := &stubWaitEventTypes{rows: loadWaitEventTypeFixture(t)}
	s := newWaitEventTypesServer(t, st)
	for _, tt := range tests {
		rec := do(t, s, http.MethodGet, tt.target)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("GET %s = %d, want 400\nbody: %s", tt.target, rec.Code, rec.Body.String())
			continue
		}
		var body dto.ErrorBody
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Errorf("GET %s: decode: %v", tt.target, err)
			continue
		}
		if body.Error.Code != dto.ErrInvalidRequest || body.Error.Message != tt.want {
			t.Errorf("GET %s\n got %+v\nwant InvalidRequest %q", tt.target, body.Error, tt.want)
		}
	}
	// The ordering guarantee: a malformed request on a *ready* server must not reach the
	// source either. Answering 400 requires the parse to run first.
	if st.called != 0 {
		t.Errorf("source was read %d times for eight malformed requests, want 0", st.called)
	}
}

// TestWaitEventTypesQueryAccepts is the other half: the values that must not be
// rejected. Every declared sort key parses, the route takes the shared parameter set
// with none inlined as required, and the default sort is the load column descending —
// this route's load column rather than R3.7's, because the row's denominator is wait
// time and not the queries category.
func TestWaitEventTypesQueryAccepts(t *testing.T) {
	q, err := parseWaitEventTypesQuery(url.Values{})
	if err != nil {
		t.Fatalf("empty query string: %v", err)
	}
	if q.Sort != SortTotalTimeInWaitMs || !q.Desc {
		t.Errorf("default sort = %q desc=%v, want %q desc=true", q.Sort, q.Desc, SortTotalTimeInWaitMs)
	}
	if q.Limit != DefaultLimit {
		t.Errorf("default limit = %d, want %d (R8.4's shared default)", q.Limit, DefaultLimit)
	}

	// Every declared key parses, and every one of them has a case in
	// waitEventTypeSortKey. The second half is why the const set is exhaustive rather
	// than curated: a key the parser accepts but the switch omits silently sorts on the
	// identity alone, and no compiler can see it. A row whose key for key X equals its
	// identity is only correct when X *is* the identity — which here is SortWaitEventType
	// itself, the one key excluded below.
	rows := loadWaitEventTypeFixture(t)
	row := rows[0]
	for _, key := range waitEventTypesListQuerySpec.Sorts {
		got, err := parseWaitEventTypesQuery(url.Values{"sort": {key}})
		if err != nil {
			t.Errorf("sort=%q rejected: %v", key, err)
			continue
		}
		if got.Sort != key || got.Desc {
			t.Errorf("sort=%q parsed as %+v, want Sort=%q Desc=false", key, got, key)
		}
		if k := waitEventTypeSortKey(row, key); key != SortWaitEventType &&
			k == waitEventTypeIdentity(row)+"|"+waitEventTypeIdentity(row) {
			t.Errorf("waitEventTypeSortKey(_, %q) = %q, the no-case rendering — the switch has no "+
				"case for it, so the route would page by its key while claiming to sort by it", key, k)
		}
	}
}

// ---------------------------------------------------------------------------
// paging and sorting
// ---------------------------------------------------------------------------

// TestWaitEventTypesPagination walks every cursor and requires every row exactly once.
// The expectation is written out rather than computed from sortWaitEventTypes: a test
// that derives its expectation by calling the function under test can only fail on a
// crash.
func TestWaitEventTypesPagination(t *testing.T) {
	rows := loadWaitEventTypeFixture(t)
	st := &stubWaitEventTypes{rows: rows}
	s := newWaitEventTypesServer(t, st)

	// Order is totalTimeInWaitMs descending (the route's default): 1290000, 552000,
	// 152000, 108000 — four distinct values, so the order is fully determined and no
	// page boundary depends on the tiebreaker.
	want := []string{"Lock", "BufferIO", "IPC", "Activity"}

	// Every page carries limit=2, including the first: a walk that requests the first
	// page without a limit gets all four rows and then a single page that happens to
	// look like a correct walk.
	target := WaitEventTypesPath + "?limit=2"
	var got []string
	pages := 0
	for {
		env := getWaitEventTypes(t, s, target)
		pages++
		if pages > 10 {
			t.Fatalf("walked %d pages without terminating; cursor loop is not converging", pages)
		}
		if env.Meta.Total != len(rows) {
			t.Fatalf("page %d: meta.total = %d, want %d (the count is pre-cut)", pages, env.Meta.Total, len(rows))
		}
		wantSize := 2
		if remaining := len(rows) - (pages-1)*2; remaining < wantSize {
			wantSize = remaining
		}
		if len(env.Data) != wantSize {
			t.Fatalf("page %d: %d rows, want %d", pages, len(env.Data), wantSize)
		}
		for _, r := range env.Data {
			got = append(got, r.WaitEventType)
		}
		if env.Meta.NextCursor == "" {
			if env.Meta.Truncated {
				t.Errorf("page %d: truncated=true but nextCursor is empty", pages)
			}
			break
		}
		if !env.Meta.Truncated {
			t.Errorf("page %d: nextCursor set but truncated=false", pages)
		}
		target = WaitEventTypesPath + "?limit=2&cursor=" + url.QueryEscape(env.Meta.NextCursor)
	}

	if pages != 2 {
		t.Errorf("walked %d pages, want 2 (4 rows at limit=2)", pages)
	}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("walked order != the documented order\ngot:\n  %s\nwant:\n  %s",
			strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
}

// TestWaitEventTypesSortKeys pins the row that sorts first, ascending and descending,
// for every key the route declares — all five, which is what makes it a check on the
// switch's coverage rather than a spot check. The values come from the fixture and the
// expectations are written out.
//
// The file header carries the fixture-design note this test depends on: the three
// numeric columns disagree with each other, so a key that reads the wrong field is
// visible here. Note also that `waitEventType` sorts in *string* order and the rest in
// numeric order — the same mixed rule the sibling's clientAddress column makes.
func TestWaitEventTypesSortKeys(t *testing.T) {
	tests := []struct {
		key      string
		wantAsc  string // waitEventType of the first row ascending
		wantDesc string // …descending
	}{
		// The dimension key itself: primary and identity are the same string, so the
		// order is the plain lexicographic one — Activity, BufferIO, IPC, Lock.
		{SortWaitEventType, "Activity", "Lock"},
		// avgTimeInWaitMs: 4.6 (BufferIO), 12 (Activity), 21.5 (Lock), 76 (IPC).
		// This is the row that makes the table bite: it disagrees with both time
		// columns, so a key wired to either of them fails here.
		{SortAvgTimeInWaitMs, "BufferIO", "IPC"},
		// totalTimeInWaitMs and pctLoad: the window's partition and that partition as a
		// percentage. 108000 … 1290000, ascending and descending.
		{SortTotalTimeInWaitMs, "Activity", "Lock"},
		{SortPctLoad, "Activity", "Lock"},
		// count: 2000 (IPC), 9000 (Activity), 60000 (Lock), 120000 (BufferIO). A third
		// order of the four, and the one the tab's "wait event type count" column shows.
		{SortCount, "IPC", "BufferIO"},
	}
	for _, tt := range tests {
		for _, desc := range []bool{false, true} {
			rows := loadWaitEventTypeFixture(t)
			sortWaitEventTypes(rows, tt.key, desc)
			want := tt.wantAsc
			if desc {
				want = tt.wantDesc
			}
			if len(rows) == 0 {
				t.Fatalf("sortWaitEventTypes(%q) returned no rows", tt.key)
			}
			if rows[0].WaitEventType != want {
				t.Errorf("sort=%q desc=%v: first row is %q, want %q", tt.key, desc, rows[0].WaitEventType, want)
			}
			// The tiebreaker rule: sorting twice must produce an identical order, which
			// is what stops two rows with equal values swapping between pages (sort.Slice
			// is not stable without a total order).
			again := loadWaitEventTypeFixture(t)
			sortWaitEventTypes(again, tt.key, desc)
			if canonical(t, again) != canonical(t, rows) {
				t.Errorf("sort=%q desc=%v is not deterministic across two calls", tt.key, desc)
			}
		}
	}
}

// ---------------------------------------------------------------------------
// document pairing (R14.7)
// ---------------------------------------------------------------------------

// TestWaitEventTypesRouteIsDocumented is the R14.7 pairing: the path must be under
// `paths` with x-status implemented and $ref the envelope the handler serves, and it
// must not be present in x-planned-paths. A route in code and absent from the doc is a
// defect, and so is one in both lists — the two lists are disjoint by construction.
//
// This is the case the sibling's version of the test makes stronger for this route than
// for the other three: G12's row never went through api/x-planned-paths.yaml, because
// R8.2's catalogue lists the twenty endpoints the requirement names and a per-type
// rollup tab is not one of them. The route arrives under `paths` directly, so the
// manifest half of the check is what proves it did not arrive by way of the manifest
// and then get left there.
func TestWaitEventTypesRouteIsDocumented(t *testing.T) {
	raw, err := openapi.OpenAPIDocument()
	if err != nil {
		t.Fatal(err)
	}
	doc := string(raw)
	const key = "  " + WaitEventTypesPath + ":\n"
	pathsAt := strings.Index(doc, "\npaths:\n")
	plannedAt := strings.Index(doc, "\nx-planned-paths:\n")
	if pathsAt < 0 || plannedAt < 0 {
		t.Fatal("document has no paths: or x-planned-paths: section")
	}
	paths, planned := doc[pathsAt:plannedAt], doc[plannedAt:]

	if at := strings.Index(paths, key); at < 0 {
		t.Fatalf("%s is not under paths: — the handler is registered, so R14.7 requires it documented",
			WaitEventTypesPath)
	} else {
		item := paths[at:]
		if next := strings.Index(item[2:], "\n  /"); next >= 0 {
			item = item[:next+2]
		}
		if !strings.Contains(item, "x-status: implemented") {
			t.Errorf("%s has no `x-status: implemented`", WaitEventTypesPath)
		}
		// The 200 body must be the envelope the handler serves. WaitEventTypesEnvelope is
		// an alias over dto.Envelope[dto.WaitEventTypeView], so the name the doc refs and
		// the name Go declares cannot drift silently — the R16.8 argument applied to the
		// response type.
		if !strings.Contains(item, "$ref: '#/components/schemas/WaitEventTypesEnvelope'") {
			t.Errorf("%s's responses do not $ref WaitEventTypesEnvelope", WaitEventTypesPath)
		}
	}
	for _, line := range strings.Split(planned, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "- ") {
			continue
		}
		fields := strings.Fields(line[2:])
		if len(fields) > 0 && fields[0] == WaitEventTypesPath {
			t.Errorf("%s is listed in x-planned-paths: as well as paths:, "+
				"and the two lists must be disjoint (R14.7)", WaitEventTypesPath)
		}
	}
}

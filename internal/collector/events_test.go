package collector

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/frankellis/pgsql-insights/internal/collector/pgversion"
)

// The compile-time half of the contract: the events collector is a Collector,
// checked by the compiler rather than by a test that has to remember to call it.
var _ Collector = (*EventsCollector)(nil)

// eventsNow is the clock every events assertion here is measured against.
//
// It is a file-local clock rather than the package's shared fixedClock
// (database_test.go:77, 2026-11-22T12:30Z) for a reason specific to this
// collector. fixedClock exists so Sample.IngestTime — a field the collector
// *fills* — is a constant the golden assertions can name. Here Now is not a
// stamp, it is the origin the window is measured back from, so it is coupled to
// the fixture's own dates in a way IngestTime never is: the capture below is
// dated 2026-12-10, eighteen days after fixedClock, and a window measured from
// fixedClock would put every captured event in the future. Pinning a clock that
// is one hour after the newest captured event makes "in window" and "out of
// window" both assertable from one fixture.
var eventsNow = time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)

// eventsCfg is the config every events test uses: the clock above, and the
// shipped defaults for everything else, so the tests exercise the defaults
// rather than a config of their own.
var eventsCfg = EventsConfig{Now: func() time.Time { return eventsNow }}

// eventsFixtureDir holds the recorded `events` API responses the collector is
// measured against, one file per namespace.
//
// The path is relative to this package and mirrors pooler_test.go:29's
// poolerFixture const. The fixtures live at the repo root so one copy serves
// every package, and the set follows R16.3's rule for this class of artefact
// (requirements.md:303): "The parser is tested against real output rather than a
// hand-written sample, and regressions are detectable offline." These three are
// captured from the reference environment with
// `kubectl get --raw /api/v1/namespaces/<ns>/events`, one per reference
// namespace, and the file is the API's own bytes — not a prettified or reordered
// copy — because the thing under test is this package's decode of that body.
const eventsFixtureDir = "../../testdata/k8s-events"

// eventsFixtureNamespaces is the set the fixture test iterates. It is a list
// rather than an os.ReadDir so a fourth capture has to be added to the test on
// purpose: a directory-scan test silently widens its own coverage, and the
// count of fixtures is then a fact about the filesystem that no assertion owns.
var eventsFixtureNamespaces = []struct {
	ns      string
	cluster string
}{
	{"ai-api-gateway", "rev-proxy-pg"},
	{"cookbook", "cookbook-pg"},
	{"open-webui", "open-webui-pg"},
}

// stubEventsFetch is the EventsFetch seam filled with a canned response.
//
// A struct with a method rather than a closure so the calls it received are
// assertable, for pooler_test.go:53-57's reason: "the seam's contract is not
// only what it returns but what it was asked for, and Target.Address is the only
// place a [non-SQL] collector can learn the URL. A collector that fetched a
// hardcoded [endpoint] instead of tgt.Address would pass a return-value-only
// test."
type stubEventsFetch struct {
	status int
	body   string
	err    error

	calls int
	urls  []string
}

func (s *stubEventsFetch) fetch(_ context.Context, url string) (int, []byte, error) {
	s.calls++
	s.urls = append(s.urls, url)
	return s.status, []byte(s.body), s.err
}

// eventsFixtureBody reads one namespace's recorded response and fails loudly
// rather than skipping: a missing fixture means the collector has no measured
// input, which is the failure the test exists to notice.
func eventsFixtureBody(t *testing.T, ns string) string {
	t.Helper()
	b, err := os.ReadFile(eventsFixtureDir + "/" + ns + ".json")
	if err != nil {
		t.Fatalf("read fixture %s/%s.json: %v", eventsFixtureDir, ns, err)
	}
	return string(b)
}

// eventsTarget builds the S11 target whose Address is the API-server URL for one
// namespace's events — the value collectTargets builds and Collect fetches.
func eventsTarget(ns, cluster string) Target {
	return Target{
		Namespace: ns,
		Cluster:   cluster,
		Address:   "https://10.0.0.1:6443/api/v1/namespaces/" + ns + "/events",
		Source:    SourceK8sEvents,
		PGMajor:   16,
	}
}

// mustEventsCollector builds a collector over a stub and fails instead of
// returning a half-built one, so the tests below never assert against a nil.
func mustEventsCollector(t *testing.T, s *stubEventsFetch, cfg EventsConfig) *EventsCollector {
	t.Helper()
	c, err := NewEventsCollector(s.fetch, cfg)
	if err != nil {
		t.Fatalf("NewEventsCollector: %v", err)
	}
	if c == nil {
		t.Fatal("NewEventsCollector returned a nil collector with a nil error")
	}
	return c
}

func TestNewEventsCollectorRejectsNilFetch(t *testing.T) {
	// The constructor refuses rather than defaulting, for events.go:151-153's
	// reason: there is nothing to default it to, and returning a collector with a
	// nil error would move a start-up failure to a run-time one.
	c, err := NewEventsCollector(nil, eventsCfg)
	if err == nil {
		t.Fatal("NewEventsCollector(nil, ...) error = nil, want one")
	}
	if c != nil {
		t.Errorf("NewEventsCollector(nil, ...) = %v, want nil alongside the error", c)
	}
	// The message names the collector, because this error surfaces in a scheduler
	// log line alongside thirteen other constructors' failures.
	if !strings.Contains(err.Error(), CollectorK8sEvents) {
		t.Errorf("error %q does not name collector %q", err, CollectorK8sEvents)
	}
}

func TestEventsDescriptor(t *testing.T) {
	c := mustEventsCollector(t, &stubEventsFetch{status: http.StatusOK, body: `{"items":[]}`}, EventsConfig{})
	d := c.Descriptor()

	if err := d.Validate(); err != nil {
		t.Fatalf("Descriptor.Validate: %v", err)
	}
	if d.Name != CollectorK8sEvents {
		t.Errorf("Name = %q, want %q (§3.3's row name, and the R2.2 `collector` label)", d.Name, CollectorK8sEvents)
	}
	if d.Interval != K8sEventsInterval {
		t.Errorf("Interval = %s, want %s (DefaultInterval: §3.3's interval column for this row reads \"watch\", not a duration)",
			d.Interval, K8sEventsInterval)
	}
	if d.Source != SourceK8sEvents {
		t.Errorf("Source = %s, want %q (the id requirements.md:349 ruled and collector.go:150 mints)",
			d.Source, SourceK8sEvents)
	}
	if d.Cost != CostCheap {
		t.Errorf("Cost = %s, want %s (a watch costs no SQL round-trip, collector.go:239)", d.Cost, CostCheap)
	}
	// Empty by design. collector.go's rule is that a non-SQL collector leaves
	// ViewGroups empty, "which is how the framework tells 'no transactions' from
	// 'one empty one'".
	if len(d.ViewGroups) != 0 {
		t.Errorf("ViewGroups = %v, want empty (no SQL, so no view group to wrap in a transaction)", d.ViewGroups)
	}
	if d.Timeout != 0 {
		t.Errorf("Timeout = %s, want 0 (R2.1's 10 s default; a cheap collector does not set a shorter one)", d.Timeout)
	}
	// nil AppliesTo is the framework's "no opinion about versions": Kubernetes
	// events do not vary by PostgreSQL major.
	if d.AppliesTo != nil {
		t.Errorf("AppliesTo = non-nil, want nil (AllMajors: this source does not vary by PG major)")
	}
	for _, major := range pgversion.Majors() {
		if !d.Applies(major) {
			t.Errorf("Applies(%d) = false, want true (nil AppliesTo is AllMajors)", major)
		}
	}
}

func TestEventsDescriptorIsStable(t *testing.T) {
	// R2.1: "It must be side-effect-free and return the same value every call."
	// The noFunc dance is pooler_test.go:190-196's, for the reason that file
	// states: reflect.DeepEqual says two non-nil Func values are not deeply equal,
	// so a whole-struct comparison fails printing two identical values.
	c := mustEventsCollector(t, &stubEventsFetch{status: http.StatusOK, body: `{"items":[]}`}, EventsConfig{})
	first := c.Descriptor()
	second := c.Descriptor()

	noFunc := func(d Descriptor) Descriptor { d.AppliesTo = nil; return d }
	if !reflect.DeepEqual(noFunc(first), noFunc(second)) {
		t.Errorf("Descriptor() differs between calls:\n first  = %+v\n second = %+v", noFunc(first), noFunc(second))
	}
	for _, major := range []int{11, 12, 15, 16, 17, 18, 19, 20} {
		if first.Applies(major) != second.Applies(major) {
			t.Errorf("Applies(%d) differs between calls: first %v, second %v",
				major, first.Applies(major), second.Applies(major))
		}
	}
}

func TestEventsConfigWithDefaults(t *testing.T) {
	got := EventsConfig{}.withDefaults()
	if got.Now == nil {
		t.Fatal("withDefaults left Now nil, want time.Now")
	}
	if got.Now().IsZero() {
		t.Error("withDefaults produced a Now that returns the zero time")
	}
	if got.Window != DefaultEventsWindow {
		t.Errorf("Window = %s, want %s (DefaultEventsWindow; events.go:60-73 makes this constant the collector's own)",
			got.Window, DefaultEventsWindow)
	}
	if got.MaxEvents != DefaultMaxEvents {
		t.Errorf("MaxEvents = %d, want %d (DefaultMaxEvents)", got.MaxEvents, DefaultMaxEvents)
	}

	// Set values survive: the defaults are a floor, not an override.
	set := EventsConfig{Now: eventsCfg.Now, Window: 90 * time.Minute, MaxEvents: 7}
	if got := set.withDefaults(); got.Window != 90*time.Minute || got.MaxEvents != 7 {
		t.Errorf("withDefaults overrode set values: %+v", got)
	}
	// A negative is treated as unset, not as "no window" or "no cap": both fields
	// are durations/counts with no meaningful negative, and the alternative is a
	// negative window that admits nothing and a negative cap that slices to a
	// panic.
	neg := EventsConfig{Now: eventsCfg.Now, Window: -time.Minute, MaxEvents: -1}
	if got := neg.withDefaults(); got.Window != DefaultEventsWindow || got.MaxEvents != DefaultMaxEvents {
		t.Errorf("withDefaults kept negative values: %+v", got)
	}
}

func TestEventsCollectWrapsFetchError(t *testing.T) {
	s := &stubEventsFetch{err: errors.New("dial tcp: connection refused")}
	c := mustEventsCollector(t, s, eventsCfg)

	got, err := c.Collect(context.Background(), eventsTarget("cookbook", "cookbook-pg"))
	if err == nil {
		t.Fatalf("Collect error = nil, want one (a fetch that failed is not an empty round)")
	}
	if got.Events != nil || got.RoundTrips != 0 {
		t.Errorf("Collect returned %+v alongside an error, want the zero Result", got)
	}
	// The message names the collector and the URL fetched, because this is the
	// line a scheduler log carries and it has to say which target failed.
	msg := err.Error()
	if !strings.Contains(msg, CollectorK8sEvents) || !strings.Contains(msg, s.urls[0]) {
		t.Errorf("error %q does not name both the collector and the fetched URL %q", msg, s.urls[0])
	}
	if !strings.Contains(msg, "connection refused") {
		t.Errorf("error %q does not wrap the fetch failure", msg)
	}
}

func TestEventsCollectRejectsNon200(t *testing.T) {
	// A 401 is the shape this collector will actually meet in a cluster until
	// kube's authenticated GET exists (events.go:101-111), and it is the shape
	// pooler.go:195-198 refuses to turn into an empty round.
	for _, status := range []int{http.StatusUnauthorized, http.StatusInternalServerError, http.StatusNotFound} {
		s := &stubEventsFetch{status: status, body: `{"items":[]}`}
		c := mustEventsCollector(t, s, eventsCfg)

		got, err := c.Collect(context.Background(), eventsTarget("cookbook", "cookbook-pg"))
		if err == nil {
			t.Fatalf("Collect status %d error = nil, want one", status)
		}
		if got.Events != nil {
			t.Errorf("Collect status %d returned %+v alongside an error, want the zero Result", status, got)
		}
		// The number, not http.StatusText(status): events.go:216 formats the status
		// with %d, and asserting the reason phrase would fail on a correct error.
		// Asserting the whole "status %d, want %d" pair is the form that notices a
		// collector that checks the status but reports the wrong expectation.
		if want := fmt.Sprintf("status %d, want %d", status, http.StatusOK); !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not contain %q", err, want)
		}
	}
}

func TestEventsCollectRejectsUnparseableBody(t *testing.T) {
	// A 200 whose body is not an EventList is an error, not an empty timeline:
	// the alternative is a gateway's HTML error page decoding into "no events".
	s := &stubEventsFetch{status: http.StatusOK, body: "<html>not json</html>"}
	c := mustEventsCollector(t, s, eventsCfg)

	if _, err := c.Collect(context.Background(), eventsTarget("cookbook", "cookbook-pg")); err == nil {
		t.Fatal("Collect error = nil for an unparseable body, want one")
	} else if !strings.Contains(err.Error(), "decode") {
		t.Errorf("error %q does not name the decode step", err)
	}
}

// TestEventsCollectFixtures is the golden test: for each recorded namespace
// response, the exact Event set Collect must produce.
//
// The expectations are written out rather than derived from the JSON, for
// pooler_test.go:33-38's reason — "a derived assertion is a tautology: a test
// that compares [the output] against whatever the [decoder] returned still passes
// if the [decoder] loses a field. The absolute count is the one that notices."
func TestEventsCollectFixtures(t *testing.T) {
	ts := time.Date // shorthand for the fixture timestamps below

	tests := []struct {
		ns      string
		cluster string
		want    []Event
	}{
		{
			ns:      "ai-api-gateway",
			cluster: "rev-proxy-pg",
			want: []Event{
				{
					Class:   EventK8sEvent,
					At:      ts(2026, 12, 10, 8, 20, 35, 0, time.UTC),
					Reason:  "FailedGetResourceMetric",
					Subject: "apikey-mgr-deployment",
					Detail:  "failed to get cpu utilization: missing request for cpu in container apikey-mgr of Pod apikey-mgr-deployment-59b4fd5985-8dcrr",
				},
				{
					Class:   EventK8sEvent,
					At:      ts(2026, 12, 10, 8, 17, 54, 0, time.UTC),
					Reason:  "nodeAssigned",
					Subject: "apikey-mgr-service",
					Detail:  `announcing from node "um760-1" with protocol "layer2"`,
				},
				{
					Class:   EventK8sEvent,
					At:      ts(2026, 12, 10, 8, 0, 31, 0, time.UTC),
					Reason:  "FailedGetResourceMetric",
					Subject: "apikey-mgr-deployment",
					Detail:  "failed to get cpu utilization: missing request for cpu in container apikey-mgr of Pod apikey-mgr-deployment-59b4fd5985-kf9v7",
				},
			},
		},
		{
			// The empty namespace. An EventList with no items is a valid answer and
			// must produce a nil Events slice, not an error and not a zero-length
			// non-nil one.
			ns:      "cookbook",
			cluster: "cookbook-pg",
			want:    nil,
		},
		{
			ns:      "open-webui",
			cluster: "open-webui-pg",
			want: []Event{
				{
					Class:   EventK8sEvent,
					At:      ts(2026, 12, 10, 8, 17, 54, 0, time.UTC),
					Reason:  "nodeAssigned",
					Subject: "searxng",
					Detail:  `announcing from node "um760-1" with protocol "layer2"`,
				},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.ns, func(t *testing.T) {
			tgt := eventsTarget(tc.ns, tc.cluster)
			s := &stubEventsFetch{status: http.StatusOK, body: eventsFixtureBody(t, tc.ns)}
			c := mustEventsCollector(t, s, eventsCfg)

			got, err := c.Collect(context.Background(), tgt)
			if err != nil {
				t.Fatalf("Collect: %v", err)
			}
			// The one and only fetch went to the target's Address. Everything the
			// projection knows comes from that URL, so a collector that fetched a
			// hardcoded endpoint would pass every other assertion here and fail
			// this one.
			if s.calls != 1 || len(s.urls) != 1 || s.urls[0] != tgt.Address {
				t.Errorf("fetch calls = %d urls = %v, want one call to %q", s.calls, s.urls, tgt.Address)
			}
			if got.RoundTrips != 0 {
				t.Errorf("RoundTrips = %d, want 0 (a non-SQL collector reports 0)", got.RoundTrips)
			}
			if !eventsEqual(got.Events, tc.want) {
				t.Errorf("Events =\n %+v\nwant\n %+v", got.Events, tc.want)
			}
		})
	}
}

func TestEventTimePrecedence(t *testing.T) {
	// The three-field fallback events.go:301-323 implements, asserted on
	// hand-built events because no single fixture carries all four shapes: the
	// captured ones all have eventTime null and a lastTimestamp, which is the
	// second row of this table.
	a := time.Date(2026, 12, 1, 1, 0, 0, 0, time.UTC)
	b := time.Date(2026, 12, 2, 2, 0, 0, 0, time.UTC)
	d := time.Date(2026, 12, 3, 3, 0, 0, 0, time.UTC)

	micro := func(t time.Time) metav1.MicroTime { return metav1.MicroTime{Time: t} }
	plain := func(t time.Time) metav1.Time { return metav1.Time{Time: t} }

	tests := []struct {
		name string
		ev   corev1.Event
		want time.Time
		ok   bool
	}{
		{
			name: "eventTime wins when set",
			ev:   corev1.Event{EventTime: micro(a), LastTimestamp: plain(b), FirstTimestamp: plain(d)},
			want: a, ok: true,
		},
		{
			name: "lastTimestamp when eventTime is empty (the captured shape)",
			ev:   corev1.Event{LastTimestamp: plain(b), FirstTimestamp: plain(d)},
			want: b, ok: true,
		},
		{
			name: "firstTimestamp when both above are empty",
			ev:   corev1.Event{FirstTimestamp: plain(d)},
			want: d, ok: true,
		},
		{
			// sink.go:217-219's rule: a zero At sorts the entry to the Unix epoch
			// rather than to now, so the collector omits the event instead of
			// stamping it. ok=false is how it learns to.
			name: "all three empty is not ok",
			ev:   corev1.Event{Reason: "Whatever", Message: "text"},
			want: time.Time{}, ok: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := eventTime(tc.ev)
			if ok != tc.ok {
				t.Fatalf("ok = %v, want %v", ok, tc.ok)
			}
			if !got.Equal(tc.want) {
				t.Errorf("time = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestEventsWindowFiltersOldEvents(t *testing.T) {
	// One event per side of the cutoff, plus one exactly on it. The boundary is
	// inclusive: cutoff is Now().Add(-Window) and the filter is
	// !at.Before(cutoff), so an event exactly one window old is in. An exclusive
	// comparison would drop it, and the difference is invisible until a fixture
	// puts an event on the line — which is what the 08:00:31 one does for the
	// default window and a 09:00:31 clock.
	cutoff := eventsNow.Add(-time.Hour)
	tests := []struct {
		name string
		at   time.Time
		want bool
	}{
		{"one second inside the window", cutoff.Add(time.Second), true},
		{"exactly on the cutoff", cutoff, true},
		{"one second outside the window", cutoff.Add(-time.Second), false},
		{"a day outside the window", cutoff.Add(-24 * time.Hour), false},
		{"in the future", eventsNow.Add(time.Minute), true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			body := eventListJSON(t, corev1.Event{
				ObjectMeta:    metav1.ObjectMeta{Name: "x.1", Namespace: "cookbook"},
				Reason:        "TestEvent",
				Message:       "one event",
				LastTimestamp: metav1.Time{Time: tc.at},
			})
			s := &stubEventsFetch{status: http.StatusOK, body: body}
			c := mustEventsCollector(t, s, eventsCfg)

			got, err := c.Collect(context.Background(), eventsTarget("cookbook", "cookbook-pg"))
			if err != nil {
				t.Fatalf("Collect: %v", err)
			}
			if tc.want && len(got.Events) != 1 {
				t.Errorf("Events = %+v, want the one in-window event", got.Events)
			}
			if !tc.want && len(got.Events) != 0 {
				t.Errorf("Events = %+v, want none (the event is outside the window)", got.Events)
			}
		})
	}
}

func TestEventsCapKeepsNewest(t *testing.T) {
	// Five in-window events, MaxEvents 2. The two kept must be the two newest —
	// which is only true if the sort happens before the cap (events.go:287-294).
	// Capping an unsorted slice and sorting the survivors keeps an arbitrary two.
	base := eventsNow.Add(-30 * time.Minute)
	var items []corev1.Event
	for i := 0; i < 5; i++ {
		items = append(items, corev1.Event{
			ObjectMeta:    metav1.ObjectMeta{Name: "pod." + string(rune('a'+i)), Namespace: "cookbook"},
			Reason:        "E" + string(rune('0'+i)),
			Message:       "event",
			LastTimestamp: metav1.Time{Time: base.Add(time.Duration(i) * time.Minute)},
		})
	}

	s := &stubEventsFetch{status: http.StatusOK, body: eventListJSON(t, items...)}
	c := mustEventsCollector(t, s, EventsConfig{Now: eventsCfg.Now, MaxEvents: 2})

	got, err := c.Collect(context.Background(), eventsTarget("cookbook", "cookbook-pg"))
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}
	if len(got.Events) != 2 {
		t.Fatalf("len(Events) = %d, want 2 (MaxEvents)", len(got.Events))
	}
	// The newest two are E4 (base+4m) and E3 (base+3m), newest first.
	want := []string{"E4", "E3"}
	for i, reason := range want {
		if got.Events[i].Reason != reason {
			t.Errorf("Events[%d].Reason = %q, want %q (the cap must cost the oldest, not an arbitrary subset)",
				i, got.Events[i].Reason, reason)
		}
	}
}

func TestEventsSkipsEventWithNoContent(t *testing.T) {
	// An event with neither a reason nor a message has nothing to render and
	// nothing to filter on — the two fields Event exists to carry (sink.go:205-212).
	// The not-known rule the same block states for At applies to the content.
	s := &stubEventsFetch{status: http.StatusOK, body: eventListJSON(t,
		corev1.Event{
			ObjectMeta:    metav1.ObjectMeta{Name: "empty.1", Namespace: "cookbook"},
			LastTimestamp: metav1.Time{Time: eventsNow.Add(-time.Minute)},
		},
		corev1.Event{
			ObjectMeta:    metav1.ObjectMeta{Name: "real.1", Namespace: "cookbook"},
			Reason:        "Real",
			Message:       "a real event",
			LastTimestamp: metav1.Time{Time: eventsNow.Add(-2 * time.Minute)},
		},
	)}
	c := mustEventsCollector(t, s, eventsCfg)

	got, err := c.Collect(context.Background(), eventsTarget("cookbook", "cookbook-pg"))
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}
	if len(got.Events) != 1 {
		t.Fatalf("len(Events) = %d, want 1 (the contentless event is dropped, not published with an empty Reason)",
			len(got.Events))
	}
	if got.Events[0].Reason != "Real" {
		t.Errorf("Events[0].Reason = %q, want %q", got.Events[0].Reason, "Real")
	}
}

func TestEventsCollectUsesInjectedClock(t *testing.T) {
	// The fixture's newest event is 2026-12-10T08:20:35Z. A clock one hour later
	// has it inside the default window; a clock two hours later does not. Same
	// bytes, same collector shape, different clock, different answer — which is
	// the only way to prove the clock is read at all.
	body := eventsFixtureBody(t, "open-webui")

	inWindow := mustEventsCollector(t, &stubEventsFetch{status: http.StatusOK, body: body},
		EventsConfig{Now: func() time.Time { return eventsNow }})
	got, err := inWindow.Collect(context.Background(), eventsTarget("open-webui", "open-webui-pg"))
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}
	if len(got.Events) != 1 {
		t.Fatalf("len(Events) = %d with a clock 1 h after the event, want 1", len(got.Events))
	}

	outOfWork := mustEventsCollector(t, &stubEventsFetch{status: http.StatusOK, body: body},
		EventsConfig{Now: func() time.Time { return eventsNow.Add(time.Hour) }})
	got, err = outOfWork.Collect(context.Background(), eventsTarget("open-webui", "open-webui-pg"))
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}
	if len(got.Events) != 0 {
		t.Errorf("len(Events) = %d with a clock 2 h after the event, want 0 (the window is measured from Now)",
			len(got.Events))
	}
}

// eventsEqual compares two Event sets element by element.
//
// reflect.DeepEqual is the wrong instrument for an Event because of At. A
// time.Time carries a location, and the one metav1.Time's UnmarshalJSON produces
// from a "…Z" string is not the one time.Date(…, time.UTC) produces — same
// instant, different *Location, and DeepEqual compares the pointer. The fixture
// run failed on exactly that before this helper existed: `At:2026-12-10
// 00:20:35 -0800 PST` versus the expected `At:2026-12-10 08:20:35 +0000 UTC`,
// which are the same moment. pooler_test.go:372 is the package's existing answer
// (`if !sm.IngestTime.Equal(fixedClock)`); this is that rule lifted to a slice.
func eventsEqual(got, want []Event) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i].Class != want[i].Class || got[i].Reason != want[i].Reason ||
			got[i].Subject != want[i].Subject || got[i].Detail != want[i].Detail {
			return false
		}
		if !got[i].At.Equal(want[i].At) {
			return false
		}
	}
	return true
}

// eventListJSON marshals items into a minimal EventList body.
//
// It goes through encoding/json rather than a hand-written string so the bytes
// the collector decodes are the bytes the API's own shape produces — the same
// reason the fixtures are captured rather than typed (R16.3's rule at
// requirements.md:303).
func eventListJSON(t *testing.T, items ...corev1.Event) string {
	t.Helper()
	b, err := json.Marshal(corev1.EventList{
		TypeMeta: metav1.TypeMeta{Kind: "EventList", APIVersion: "v1"},
		Items:    items,
	})
	if err != nil {
		t.Fatalf("marshal EventList: %v", err)
	}
	return string(b)
}

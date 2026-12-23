package dto

import (
	"math"
	"reflect"
	"slices"
	"testing"
)

// The fixture for the shape wait_events.go's third type declares, and the one
// parity row G12 asked for: R4.3's "Wait event types" tab, whose four columns —
// avg time in wait, total time in wait, wait event type count, percent load — are
// the four fields on WaitEventTypeView and nothing else.
//
// The same three tests wait_events_test.go runs on wait-events.json — canonical,
// wire keys, arithmetic — and the argument each of the first two carries is in
// those two files rather than restated here: R16.8's one-fixture-per-endpoint rule
// (wait_events_test.go:1-29) and what `assertCanonical` guarantees (queries_test.go).
//
// What this file has to say for itself is the arithmetic, and it differs from the
// wait-events fixture's because the two fixtures answer different questions.
// wait-events.json's arithmetic test recomputes its buckets from the session rows
// in the same file, because every bucket field is derivable from them. This file
// has no second payload to derive from: there are no session rows here, only a
// windowed rollup. So the checks are the two identities the rollup satisfies on its
// own terms — avg × count = total per row, and pctLoad summing to 100 across the
// rows — which are the same two identities TestDimensionFixtureLoadArithmetic and
// TestDimensionFixturesPartitionLoad run on the three dimensions.go fixtures. The
// reason they are worth writing for a fourth rollup is the same reason those two
// exist: a fixture whose numbers disagree is a fixture that documents a bug while
// its canonical test stays green, and the canonical test only checks bytes.
const waitEventTypesPath = "../../../testdata/api/wait-event-types.json"

func TestWaitEventTypesFixtureIsCanonical(t *testing.T) {
	var env Envelope[WaitEventTypeView]
	readFixture(t, waitEventTypesPath, &env)
	assertCanonical(t, waitEventTypesPath, env)
}

// TestWaitEventTypeViewWireKeys is the reflect-side half: the key set is the one
// the struct declares, and the field types are the three the docblocks claim.
//
// The types are the interesting part. `count` is int64 and not
// WaitEventBucketView.Count's `int`, because one is a count over a window and the
// other a snapshot bounded by the number of backends — a change of either type is
// invisible to every test that only reads the fixture, and a client casting
// `data[].count` to a number gets the same JSON but a different answer above 2^31
// waits. `avgTimeInWaitMs`, `totalTimeInWaitMs` and `pctLoad` are float64 for the
// same reason LoadColumns' ms columns are: a mean of milliseconds is 18.4.
func TestWaitEventTypeViewWireKeys(t *testing.T) {
	got := jsonKeys(reflect.TypeOf(WaitEventTypeView{}))
	want := []string{
		"avgTimeInWaitMs", "cluster", "count", "namespace",
		"pctLoad", "totalTimeInWaitMs", "waitEventType",
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(want, got) {
		t.Errorf("WaitEventTypeView's wire properties.\n got %v\nwant %v", got, want)
	}

	rt := reflect.TypeOf(WaitEventTypeView{})
	for _, tc := range []struct{ field, want string }{
		{"WaitEventType", "string"},
		{"Namespace", "string"},
		{"Cluster", "string"},
		{"AvgTimeInWaitMs", "float64"},
		{"TotalTimeInWaitMs", "float64"},
		{"Count", "int64"},
		{"PctLoad", "float64"},
	} {
		f, ok := rt.FieldByName(tc.field)
		if !ok {
			t.Errorf("WaitEventTypeView has no %s field", tc.field)
			continue
		}
		if typ := f.Type.String(); typ != tc.want {
			t.Errorf("WaitEventTypeView.%s is %s, want %s", tc.field, typ, tc.want)
		}
	}

	// No key carries `omitempty`, which is the check the two load-bearing tags get
	// rather than a formality over all seven. `namespace` and `cluster` are the
	// pair R8.4's third amendment makes mandatory on every row a route can return
	// from more than one cluster, and this route takes only R8.4's optional
	// filters, so an unfiltered call spans the fleet and every row names its
	// cluster: an omitted key there would be a different answer from an empty one.
	// `pctLoad` is the other, because a type with 0% of the window's wait time is
	// the real reading rather than an absent one.
	for _, tc := range []struct{ field, tag string }{
		{"Namespace", "namespace"},
		{"Cluster", "cluster"},
		{"PctLoad", "pctLoad"},
	} {
		f, ok := rt.FieldByName(tc.field)
		if !ok {
			t.Fatalf("WaitEventTypeView has no %s field", tc.field)
		}
		if got := f.Tag.Get("json"); got != tc.tag {
			t.Errorf("WaitEventTypeView.%s json tag is %q, want %q with no omitempty",
				tc.field, got, tc.tag)
		}
	}
}

// TestWaitEventTypeFixtureArithmetic is the two identities the rollup satisfies:
// the mean is the total over the count (R3.3's window-mean rule applied to wait
// time rather than execution time), and the percentages partition the window's
// total wait time.
//
// The partition half is the one that catches a hand-authored fixture. This row set
// is the four largest types of one window, not the whole catalogue — a real rollup
// has twenty — so the four rows summing to exactly 100 is only true because the
// fixture's counts were chosen so their wait times do, and a row added or edited
// without recomputing the others breaks the sum the way tags.json's does not
// (TestDimensionFixturesPartitionLoad's own caveat). The tolerance is the rounding
// of one decimal place across four rows: 4 × 0.05.
func TestWaitEventTypeFixtureArithmetic(t *testing.T) {
	var env Envelope[WaitEventTypeView]
	readFixture(t, waitEventTypesPath, &env)

	var pctSum float64
	for _, r := range env.Data {
		t.Run(r.WaitEventType, func(t *testing.T) {
			if r.Count > 0 {
				want := r.TotalTimeInWaitMs / float64(r.Count)
				if math.Abs(want-r.AvgTimeInWaitMs) > 0.05 {
					t.Errorf("avgTimeInWaitMs = %v, but totalTimeInWaitMs/count = %.4f",
						r.AvgTimeInWaitMs, want)
				}
			}
			if r.PctLoad < 0 || r.PctLoad > 100 {
				t.Errorf("pctLoad = %v, outside 0..100", r.PctLoad)
			}
			pctSum += r.PctLoad
		})
	}
	if math.Abs(pctSum-100) > 0.2 {
		t.Errorf("pctLoad sums to %.2f across %d rows, want 100 within the rounding "+
			"of one decimal place per row: the tab's percent-load column partitions "+
			"the window's total wait time", pctSum, len(env.Data))
	}
}

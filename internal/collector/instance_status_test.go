package collector

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

// instanceStatusFixtureDir holds the captured /pg/status documents the collector
// is measured against, one file per pod.
//
// The path is relative to this package and follows events_test.go's
// eventsFixtureDir const: the fixtures live at the repo root so one copy serves
// every package, and the set is R16.3's rule for this class of artefact — the
// parser is tested against real output rather than a hand-written sample. These
// three are the live-probe captures (docs/research/live-probe.md §4, added with
// it in 87b7896), the API's own bytes, not a prettified copy, because the thing
// under test is this package's decode of that body. They are the set that
// brackets the projection: the two-primary-pod documents carry a lastFailedWAL
// anomaly, and the single-instance document carries neither the key nor a
// parseable time — the shape a single-instance cluster reports "nothing failed"
// as, which SystemInsights.tsx's docblock records as the key's absence rather
// than an empty value on the wire.
const instanceStatusFixtureDir = "../../testdata/pg-status"

// instanceStatusFixtures is the set the fixture test iterates. A list rather
// than an os.ReadDir for events_test.go's reason: a directory-scan test silently
// widens its own coverage, and a fourth capture has to be added to the test on
// purpose. The want sets are the projection's expected output per document,
// derived from the capture's own fields rather than from the decode code, so a
// decode that invents a field reads as a failure here.
var instanceStatusFixtures = []struct {
	file    string
	cluster string
	pod     string
	// wantEvents is the expected Event set for the document: nil for the
	// no-anomaly capture, one EventBackup for the two that carry one.
	wantEvents []Event
}{
	{
		// The capture live-probe.md §4 names: a live archiving anomaly on a
		// cluster whose CR reports healthy.
		file:    "ai-api-gateway__rev-proxy-pg-2__8000.json",
		cluster: "rev-proxy-pg",
		pod:     "rev-proxy-pg-2",
		wantEvents: []Event{{
			Class:   EventBackup,
			At:      time.Date(2026, 11, 17, 11, 35, 42, 640151000, time.UTC),
			Reason:  reasonLastFailedWAL,
			Subject: "rev-proxy-pg-2",
			Detail:  "Instance rev-proxy-pg-2 of cluster rev-proxy-pg reports lastFailedWAL 00000004.history, last failed at 2026-11-17T11:35:42.640151Z",
		}},
	},
	{
		// The single-instance capture: no lastFailedWAL key, and
		// lastFailedWALTime "-infinity" — the honest answer is no event, and
		// the round is not an error.
		file:       "cookbook__cookbook-pg-1__8000.json",
		cluster:    "cookbook-pg",
		pod:        "cookbook-pg-1",
		wantEvents: nil,
	},
	{
		file:    "open-webui__open-webui-pg-2__8000.json",
		cluster: "open-webui-pg",
		pod:     "open-webui-pg-2",
		wantEvents: []Event{{
			Class:   EventBackup,
			At:      time.Date(2026, 11, 15, 8, 3, 46, 541717000, time.UTC),
			Reason:  reasonLastFailedWAL,
			Subject: "open-webui-pg-2",
			Detail:  "Instance open-webui-pg-2 of cluster open-webui-pg reports lastFailedWAL 00000004.history, last failed at 2026-11-15T08:03:46.541717Z",
		}},
	},
}

// stubInstanceStatusFetch is the InstanceStatusFetch seam filled with a canned
// response.
//
// A struct with a method rather than a closure so the calls it received are
// assertable, for events_test.go's reason: the seam's contract is not only what
// it returns but what it was asked for. The seam takes the whole Target — the
// production adapter over kube.Client.Get reads Namespace and Pod out of it to
// build the pods/proxy path a pod IP cannot verify (instance_status.go's
// InstanceStatusFetch docblock) — so the stub records the whole Target and the
// fixture test asserts the pod identity travels with it, not only the URL.
type stubInstanceStatusFetch struct {
	status int
	body   string
	err    error

	calls   int
	targets []Target
}

func (s *stubInstanceStatusFetch) fetch(_ context.Context, tgt Target) (int, []byte, error) {
	s.calls++
	s.targets = append(s.targets, tgt)
	return s.status, []byte(s.body), s.err
}

// TestInstanceStatusFetchCarriesPodIdentity is the seam-level guard for the
// S4 wiring defect: the fetch receives the whole Target — Namespace and Pod
// included — because the verified transport for :8000 is pods/proxy, and
// pods/proxy is addressed by namespace+pod, not by the pod-IP URL alone.
//
// The bug this guards against is not hypothetical and shipped: the seam used to
// carry a URL and nothing else, the wiring used kube.Client.GetDirect (no
// pods/proxy fallback), and a CNPG instance certificate carries no IP SANs, so
// every S4 round failed on the certificate error on every cluster. A return-
// value-only test could not see it; this test asserts the identity reaches the
// seam, which is the half a URL-only seam structurally cannot carry.
func TestInstanceStatusFetchCarriesPodIdentity(t *testing.T) {
	stub := &stubInstanceStatusFetch{status: 200, body: "{}"}
	c, err := NewInstanceStatusCollector(stub.fetch)
	if err != nil {
		t.Fatalf("NewInstanceStatusCollector: %v", err)
	}
	tgt := instanceStatusTarget("db", "pg", "pg-1", "10.42.1.11")
	if _, err := c.Collect(context.Background(), tgt); err != nil {
		t.Fatalf("Collect: %v", err)
	}
	if stub.calls != 1 {
		t.Fatalf("fetch calls = %d, want 1", stub.calls)
	}
	got := stub.targets[0]
	if got.Namespace != "db" {
		t.Errorf("fetch target Namespace = %q, want %q", got.Namespace, "db")
	}
	if got.Pod != "pg-1" {
		t.Errorf("fetch target Pod = %q, want %q", got.Pod, "pg-1")
	}
	if got.Address != tgt.Address {
		t.Errorf("fetch target Address = %q, want %q", got.Address, tgt.Address)
	}
	if got.Source != SourceInstanceStatus {
		t.Errorf("fetch target Source = %q, want %q (S4)", got.Source, SourceInstanceStatus)
	}
}

// TestInstanceStatusCollectClassifiesUnreachableVsStatus pins the distinction
// the error paths have to keep after the Get wiring: an unreachable instance
// surfaces as a fetch error (kube.Client.Get's direct-failed-and-proxy-failed
// shape, which wraps both attempts), while an instance that answers is a status
// error naming the code. A refactor that collapsed the two into one message —
// or, worse, turned a non-200 into an empty successful round — fails here.
func TestInstanceStatusCollectClassifiesUnreachableVsStatus(t *testing.T) {
	t.Run("unreachable is a fetch error", func(t *testing.T) {
		// The shape kube.Client.Get produces when both transports fail: the
		// pods/proxy attempt's error, with the direct attempt's quoted inside.
		stub := &stubInstanceStatusFetch{err: errString(`GET /api/v1/namespaces/db/pods/https:pg-1:8000/proxy/pg/status via pods/proxy (direct: "tls: failed to verify certificate for 10.42.1.11 because it doesn't contain any IP SANs"): upstream failed`)}
		c, err := NewInstanceStatusCollector(stub.fetch)
		if err != nil {
			t.Fatalf("NewInstanceStatusCollector: %v", err)
		}
		_, err = c.Collect(context.Background(), instanceStatusTarget("db", "pg", "pg-1", "10.42.1.11"))
		if err == nil {
			t.Fatal("Collect = nil error, want the fetch error")
		}
		if !strings.Contains(err.Error(), "fetch") {
			t.Errorf("error = %q, want it classified as a fetch failure", err.Error())
		}
		if !strings.Contains(err.Error(), "pods/proxy") {
			t.Errorf("error = %q, want it to carry the pods/proxy context Get wrapped", err.Error())
		}
	})

	t.Run("an answered non-200 is a status error, not a fetch error", func(t *testing.T) {
		stub := &stubInstanceStatusFetch{status: 503, body: "instance starting up"}
		c, err := NewInstanceStatusCollector(stub.fetch)
		if err != nil {
			t.Fatalf("NewInstanceStatusCollector: %v", err)
		}
		_, err = c.Collect(context.Background(), instanceStatusTarget("db", "pg", "pg-1", "10.42.1.11"))
		if err == nil {
			t.Fatal("Collect = nil error, want the status error")
		}
		// The two shapes share the "fetch <url>:" prefix (the URL labels which
		// target failed in both cases); what separates them is the wrapped
		// cause — the status arm names the answered code, the transport arm
		// wraps the fetch error itself.
		if !strings.Contains(err.Error(), "status 503, want 200") {
			t.Errorf("error = %q, want the \"status 503, want 200\" shape", err.Error())
		}
	})
}

// instanceStatusTarget builds the S4 target whose Address is the pod's
// /pg/status URL — the value collectTargets builds and Collect fetches.
func instanceStatusTarget(ns, cluster, pod, ip string) Target {
	return Target{
		Namespace: ns,
		Cluster:   cluster,
		Pod:       pod,
		Role:      "primary",
		Address:   "https://" + ip + ":8000/pg/status",
		Source:    SourceInstanceStatus,
	}
}

func TestNewInstanceStatusCollectorRefusesNilFetch(t *testing.T) {
	if _, err := NewInstanceStatusCollector(nil); err == nil {
		t.Fatal("NewInstanceStatusCollector(nil) = nil error, want the pooler.go nil-fetch error")
	}
}

func TestInstanceStatusDescriptor(t *testing.T) {
	c, err := NewInstanceStatusCollector((&stubInstanceStatusFetch{status: 200, body: "{}"}).fetch)
	if err != nil {
		t.Fatalf("NewInstanceStatusCollector: %v", err)
	}
	d := c.Descriptor()
	if d.Name != CollectorInstanceStatus {
		t.Errorf("Descriptor.Name = %q, want %q", d.Name, CollectorInstanceStatus)
	}
	if d.Source != SourceInstanceStatus {
		t.Errorf("Descriptor.Source = %q, want %q (S4)", d.Source, SourceInstanceStatus)
	}
	if d.Cost != CostCheap {
		t.Errorf("Descriptor.Cost = %q, want %q (the class enumerates S4)", d.Cost, CostCheap)
	}
	if d.Interval != InstanceStatusInterval || InstanceStatusInterval != 60*time.Second {
		t.Errorf("Descriptor.Interval = %v, want %v (DefaultInterval)", d.Interval, InstanceStatusInterval)
	}
	if len(d.ViewGroups) != 0 {
		t.Errorf("Descriptor.ViewGroups = %v, want empty (no transaction)", d.ViewGroups)
	}
	if err := d.Validate(); err != nil {
		t.Errorf("Descriptor.Validate: %v", err)
	}
}

// TestInstanceStatusCollectFixtures runs the decode against every captured
// document and asserts the projection field-for-field, including the no-event
// answer for the capture that carries no anomaly.
func TestInstanceStatusCollectFixtures(t *testing.T) {
	for _, fx := range instanceStatusFixtures {
		t.Run(fx.file, func(t *testing.T) {
			b, err := os.ReadFile(instanceStatusFixtureDir + "/" + fx.file)
			if err != nil {
				t.Fatalf("read fixture %s/%s: %v", instanceStatusFixtureDir, fx.file, err)
			}
			stub := &stubInstanceStatusFetch{status: 200, body: string(b)}
			c, err := NewInstanceStatusCollector(stub.fetch)
			if err != nil {
				t.Fatalf("NewInstanceStatusCollector: %v", err)
			}

			tgt := instanceStatusTarget("db", fx.cluster, fx.pod, "10.42.1.11")
			res, err := c.Collect(context.Background(), tgt)
			if err != nil {
				t.Fatalf("Collect: %v", err)
			}
			if res.RoundTrips != 0 {
				t.Errorf("RoundTrips = %d, want 0 (a non-SQL collector reports 0)", res.RoundTrips)
			}
			if len(res.Samples) != 0 {
				t.Errorf("Samples = %d, want 0 (the payload's other fields are not a metric family)", len(res.Samples))
			}
			if stub.calls != 1 || stub.targets[0] != tgt {
				t.Errorf("fetch calls = %d targets = %+v, want one call carrying %+v", stub.calls, stub.targets, tgt)
			}
			// The pod identity is asserted field-by-field as well as by equality:
			// the seam exists because the production fetch needs Namespace and Pod
			// for the pods/proxy path, and a future Target shape that drops either
			// must fail here by name, not as an opaque struct inequality.
			if stub.targets[0].Namespace != "db" || stub.targets[0].Pod != fx.pod {
				t.Errorf("fetch target identity = %q/%q, want %q/%q (pods/proxy needs both)",
					stub.targets[0].Namespace, stub.targets[0].Pod, "db", fx.pod)
			}
			if !sameEvents(res.Events, fx.wantEvents) {
				t.Errorf("Events =\n %+v\nwant\n %+v", res.Events, fx.wantEvents)
			}
		})
	}
}

// sameEvents compares two Event sets ignoring nil-vs-empty, the shape the
// projection's contract allows: an empty answer is nil, and a test that pinned
// the nil-ness of the empty case would be pinning this file's return statement
// rather than the rule.
func sameEvents(got, want []Event) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

// TestInstanceStatusCollectNotKnownRules pins the two omissions the projection
// makes on a hand-built document: an anomaly with no parseable time, and a time
// with no anomaly. Both answers are an empty round with no error — the
// not-known rule applied to the fields, not a failure.
func TestInstanceStatusCollectNotKnownRules(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{
			// A time with no anomaly: the cookbook capture's shape, where the
			// time is "-infinity" — Go's zero time on the wire.
			name: "no anomaly, infinity time",
			body: `{"pod":{"metadata":{"name":"pg-1"}},"lastFailedWALTime":"-infinity"}`,
		},
		{
			// An anomaly with no time at all: omitted rather than stamped, the
			// sink.go rule verbatim.
			name: "anomaly, no time",
			body: `{"pod":{"metadata":{"name":"pg-1"}},"lastFailedWAL":"00000004.history"}`,
		},
		{
			// An anomaly with an unparseable time: same rule, and the value is
			// not RFC3339.
			name: "anomaly, unparseable time",
			body: `{"pod":{"metadata":{"name":"pg-1"}},"lastFailedWAL":"00000004.history","lastFailedWALTime":"yesterday"}`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			stub := &stubInstanceStatusFetch{status: 200, body: tc.body}
			c, err := NewInstanceStatusCollector(stub.fetch)
			if err != nil {
				t.Fatalf("NewInstanceStatusCollector: %v", err)
			}
			res, err := c.Collect(context.Background(), instanceStatusTarget("db", "pg", "pg-1", "10.42.1.11"))
			if err != nil {
				t.Fatalf("Collect: %v", err)
			}
			if len(res.Events) != 0 {
				t.Errorf("Events = %+v, want empty (not-known rule)", res.Events)
			}
		})
	}
}

// TestInstanceStatusCollectSubjectFallback pins the one rule the fixture set
// cannot reach: a document that parses but carries no pod name gets the target's
// Pod as Subject, because an empty Subject would read as a cluster-level event
// (sink.go's clause on the field) and this is a per-instance event.
func TestInstanceStatusCollectSubjectFallback(t *testing.T) {
	body := `{"lastFailedWAL":"00000004.history","lastFailedWALTime":"2026-11-17T11:35:42.640151Z"}`
	stub := &stubInstanceStatusFetch{status: 200, body: body}
	c, err := NewInstanceStatusCollector(stub.fetch)
	if err != nil {
		t.Fatalf("NewInstanceStatusCollector: %v", err)
	}
	res, err := c.Collect(context.Background(), instanceStatusTarget("db", "pg", "pg-1", "10.42.1.11"))
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}
	if len(res.Events) != 1 {
		t.Fatalf("len(Events) = %d, want 1", len(res.Events))
	}
	if res.Events[0].Subject != "pg-1" {
		t.Errorf("Subject = %q, want %q (the target's Pod, the payload's fallback)", res.Events[0].Subject, "pg-1")
	}
}

// TestInstanceStatusCollectErrors pins the three failure paths: the fetch
// failing, a non-200, and a body that does not decode. A non-200 is an error
// and not an empty round for pooler.go's reason, and an undecodable body is the
// same rule applied to the decode step — neither may publish a half-answer.
func TestInstanceStatusCollectErrors(t *testing.T) {
	fetchErr := errString("dial tcp 10.42.1.11:8000: connect: connection refused")
	cases := []struct {
		name string
		stub *stubInstanceStatusFetch
		want string
	}{
		{"fetch error", &stubInstanceStatusFetch{err: fetchErr}, "fetch"},
		{"non-200", &stubInstanceStatusFetch{status: 500, body: "boom"}, "status 500"},
		{"undecodable body", &stubInstanceStatusFetch{status: 200, body: "<html>"}, "decode"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c, err := NewInstanceStatusCollector(tc.stub.fetch)
			if err != nil {
				t.Fatalf("NewInstanceStatusCollector: %v", err)
			}
			res, err := c.Collect(context.Background(), instanceStatusTarget("db", "pg", "pg-1", "10.42.1.11"))
			if err == nil {
				t.Fatalf("Collect = %+v, nil error, want an error", res)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error = %q, want it to name %q", err.Error(), tc.want)
			}
			if res.RoundTrips != 0 {
				t.Errorf("RoundTrips = %d on the error path, want 0", res.RoundTrips)
			}
		})
	}
}

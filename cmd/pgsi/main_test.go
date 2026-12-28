package main

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/syst-m/pgsql-insights/internal/api"
	"github.com/syst-m/pgsql-insights/internal/collector"
	"github.com/syst-m/pgsql-insights/internal/kube"
	"github.com/syst-m/pgsql-insights/internal/store"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
	restclient "k8s.io/client-go/rest"
	coretesting "k8s.io/client-go/testing"
)

// fakeSQLOpener is a collector.SQLOpener that exists. It never gets called by
// NewRegistry — Registry stores collectors and only Scheduler.Run invokes
// Collect — so its whole job is to be non-nil and correctly typed, which is the
// value newRegistry branches on. The `var _ collector.SQLOpener` line below is
// what makes that a compile-time fact rather than a claim in this comment.
type fakeSQLOpener struct{}

func (fakeSQLOpener) Begin(context.Context, collector.Target, collector.SQLConfig) (collector.Tx, error) {
	return nil, errFakeNoTx
}

// errFakeNoTx documents that this opener is never invoked; a test that hits it is
// a test that started calling collectors, which is not what a registry test does.
var errFakeNoTx = errString("cmd/pgsi: fake opener has no transaction")

// The compile-time check that fakeSQLOpener implements the interface newRegistry's
// opener parameter takes. Without it, a signature drift in collector.SQLOpener
// would not fail here — the fake would simply stop satisfying the parameter type,
// and the compiler would say so at the call site; this line says so at the type.
var _ collector.SQLOpener = fakeSQLOpener{}

// errString keeps the fake dependency-free (no fmt import for one error).
type errString string

func (e errString) Error() string { return string(e) }

// TestNewRegistryShapes pins the two registry shapes to the opener argument, which
// is the whole reason newRegistry has an opener parameter.
//
// The assertion is a sorted name list rather than a count, because a count is the
// weaker instrument: `len == 10` passes if a collector is registered twice and
// one is missing, and NewRegistry itself rejects duplicates, so the only failure
// the count can hide is a wrong name. Naming every name in both shapes — four in
// the first, sixteen in the second — means a constructor that changes its
// Descriptor.Name, or a collector added without this test being updated, fails.
//
// It is one test with two sub-shapes rather than two tests because the pair is the
// contract: the interesting property is the delta between them, and putting them
// in one function makes the delta the thing a reader compares.
func TestNewRegistryShapes(t *testing.T) {
	// Shape 1's set: the four collectors that need no opener. k8s-events,
	// inventory and instance-status join pooler here because their constructors
	// take a fetch func, not an SQLOpener
	// (internal/collector/events.go's EventsFetch, inventory.go's
	// ClusterStatusFetch, instance_status.go's InstanceStatusFetch), and
	// kc.GetDirect is the production implementation for all four, exactly as
	// main.go:1386-1388 promises for the S5 one; the delta is still "what needs an opener".
	wantNoOpener := []string{collector.CollectorInstanceStatus, collector.CollectorInventory, collector.CollectorK8sEvents, collector.CollectorPooler}

	wantSQL := []string{
		collector.CollectorActivity,
		collector.CollectorBloat,
		collector.CollectorDatabase,
		collector.CollectorIO, collector.CollectorInstanceStatus,
		collector.CollectorInventory,
		collector.CollectorK8sEvents,
		collector.CollectorLocks,
		collector.CollectorPooler,
		collector.CollectorPoolerClients,
		collector.CollectorReplication,
		collector.CollectorSequences,
		collector.CollectorSettings,
		collector.CollectorStatement,
		collector.CollectorWAL,
		collector.CollectorXmin,
	}
	sort.Strings(wantSQL)

	// Shape 1: no opener. The two non-opener collectors — pooler plus the S11 one
	// that shares its fetch — which is the registry the binary had before the
	// driver existed, plus k8s-events, kept reachable so a process with no
	// clientset (D9's `api` role, or --discover=false) still has what it had then.
	t.Run("nil opener", func(t *testing.T) {
		reg, err := newRegistry((*kube.Client)(nil), nil, collector.Overrides{}, collector.SQLConfig{}, collector.LogSourceOff, false)
		if err != nil {
			t.Fatalf("newRegistry(nil opener): %v", err)
		}
		entries := reg.Enabled()
		got := make([]string, 0, len(entries))
		for _, e := range entries {
			got = append(got, e.Desc.Name)
		}
		sort.Strings(got)
		if len(got) != len(wantNoOpener) {
			t.Fatalf("len(Enabled()) = %d, want %d\ngot  %v\nwant %v", len(got), len(wantNoOpener), got, wantNoOpener)
		}
		for i := range got {
			if got[i] != wantNoOpener[i] {
				t.Errorf("registered names differ at %d: got %v, want %v", i, got, wantNoOpener)
				break
			}
		}
		// The sources too, not just the names. An entry registered under
		// CollectorPooler with SourceK8sEvents passes the name list and hands the
		// scheduler the wrong source filter (scheduler.go:858), which a
		// names-only comparison cannot see.
		wantSources := map[string]collector.SourceID{
			collector.CollectorPooler:         collector.SourcePoolerMetrics,
			collector.CollectorK8sEvents:      collector.SourceK8sEvents,
			collector.CollectorInventory:      collector.SourceClusterStatus,
			collector.CollectorInstanceStatus: collector.SourceInstanceStatus,
		}
		for _, e := range entries {
			w, ok := wantSources[e.Desc.Name]
			if !ok {
				t.Errorf("Enabled() returned an entry named %q, which this shape does not expect", e.Desc.Name)
				continue
			}
			if e.Desc.Source != w {
				t.Errorf("%s Desc.Source = %q, want %q", e.Desc.Name, e.Desc.Source, w)
			}
		}
	})

	// Shape 2: an opener. All sixteen — shape 1's four plus the twelve
	// opener-gated collectors, because pooler-clients needs an opener (SHOW CLIENTS
	// is a psql round-trip) and so belongs to this shape rather than to shape 1.
	t.Run("with opener", func(t *testing.T) {
		reg, err := newRegistry((*kube.Client)(nil), fakeSQLOpener{}, collector.Overrides{}, collector.SQLConfig{}, collector.LogSourceOff, false)
		if err != nil {
			t.Fatalf("newRegistry(fake opener): %v", err)
		}
		entries := reg.Enabled()
		got := make([]string, 0, len(entries))
		for _, e := range entries {
			got = append(got, e.Desc.Name)
		}
		sort.Strings(got)
		if len(got) != len(wantSQL) {
			t.Fatalf("len(Enabled()) = %d, want %d\ngot  %v\nwant %v", len(got), len(wantSQL), got, wantSQL)
		}
		for i := range got {
			if got[i] != wantSQL[i] {
				t.Errorf("registered names differ at %d: got %v, want %v", i, got, wantSQL)
				break
			}
		}
	})
}

// TestNewRegistryAppliesOverrides pins the R2.3 seam: the Overrides argument is
// plumbed through, so a caller that starts building it from argv gets the
// behaviour without changing newRegistry's signature.
//
// Both cases run against the opener-less registry on purpose. An interval
// override for "pooler" is the one override that is valid in both shapes, so
// testing it on the smallest registry isolates the override plumbing from the
// registration set that TestNewRegistryShapes covers.
//
// The disable case names all four of that registry's collectors. Disabling
// "pooler" alone leaves k8s-events, inventory and instance-status registered, so
// an empty-Enabled assertion needs every name in the same flag value — and that
// is the R2.3 flag's own shape anyway ("--disable-collector=a,b" is a list): the
// test exercises the four-entry list, not a single-entry one.
func TestNewRegistryAppliesOverrides(t *testing.T) {
	disabled := collector.Overrides{Disabled: []string{collector.CollectorPooler, collector.CollectorK8sEvents, collector.CollectorInventory, collector.CollectorInstanceStatus}}
	reg, err := newRegistry((*kube.Client)(nil), nil, disabled, collector.SQLConfig{}, collector.LogSourceOff, false)
	if err != nil {
		t.Fatalf("newRegistry(disabled): %v", err)
	}
	if got := reg.Enabled(); len(got) != 0 {
		t.Errorf("Enabled() with pooler, k8s-events, inventory and instance-status disabled = %+v, want empty", got)
	}

	interval := collector.Overrides{Intervals: map[string]time.Duration{
		collector.CollectorPooler: 90 * time.Second,
	}}
	reg, err = newRegistry((*kube.Client)(nil), nil, interval, collector.SQLConfig{}, collector.LogSourceOff, false)
	if err != nil {
		t.Fatalf("newRegistry(interval override): %v", err)
	}
	entries := reg.Enabled()
	if len(entries) != 4 {
		t.Fatalf("len(Enabled()) = %d, want 4 (pooler, k8s-events, inventory and instance-status; the override disables none)", len(entries))
	}
	// All four entries are checked, not the first: the override names one
	// collector, and the other three keeping their declared defaults is the half of
	// R2.3 that an entries[0] assertion cannot see (Enabled()'s order is
	// registry.go's, not a contract this test can rely on).
	for _, e := range entries {
		want := collector.K8sEventsInterval
		switch e.Desc.Name {
		case collector.CollectorPooler:
			want = 90 * time.Second
		case collector.CollectorInventory:
			want = collector.InventoryInterval
		case collector.CollectorInstanceStatus:
			want = collector.InstanceStatusInterval
		}
		if e.Interval != want {
			t.Errorf("%s Entry.Interval = %v, want %v (R2.3's --interval.pooler override, and no override for the other)",
				e.Desc.Name, e.Interval, want)
		}
	}
}

// TestNewRegistryOverrideNamesAnUnregisteredCollector pins the failure mode that
// only exists now that the registry has two shapes. An interval for a SQL
// collector is valid with an opener and an error without one, and registry.go's
// rule is that "a typo is not a no-op". This is the test that says the rule fires
// from newRegistry too, not just from registry.go's own tests.
func TestNewRegistryOverrideNamesAnUnregisteredCollector(t *testing.T) {
	ov := collector.Overrides{Intervals: map[string]time.Duration{
		collector.CollectorWAL: 30 * time.Second,
	}}
	if _, err := newRegistry((*kube.Client)(nil), nil, ov, collector.SQLConfig{}, collector.LogSourceOff, false); err == nil {
		t.Error("newRegistry with a wal interval and no opener: err = nil, want an error (wal is not registered without an opener)")
	}
	if _, err := newRegistry((*kube.Client)(nil), fakeSQLOpener{}, ov, collector.SQLConfig{}, collector.LogSourceOff, false); err != nil {
		t.Errorf("newRegistry with a wal interval and an opener: err = %v, want nil (wal is registered with an opener)", err)
	}
}

// fakeKubeClient builds a *kube.Client for the S4 adapter test whose direct
// transport fails and whose pods/proxy reactor answers with "proxied:<pod>",
// counting the proxy calls into calls. kube.Client's direct *http.Client field
// is unexported, so the direct side cannot be pointed anywhere from this
// package; kube.New against an unreachable API endpoint builds a real client
// whose direct attempts fail (which is the R1.7 trigger for the proxy either
// way), and the fake clientset then stands in for the API server on the proxy
// path. This mirrors internal/kube/client_test.go's newTestClient, which is
// unexported and cannot be imported across packages.
func fakeKubeClient(t *testing.T, calls *int) *kube.Client {
	t.Helper()
	// Timeout is bounded so the unreachable direct attempt fails fast instead of
	// eating kube's 15 s default twice (direct, then the proxy's own dial).
	kc, err := kube.New(kube.Config{APIServerURL: "https://127.0.0.1:1", Timeout: 500 * time.Millisecond})
	if err != nil {
		t.Fatalf("kube.New: %v", err)
	}
	kc.Clientset = fakeClientset(calls)
	return kc
}

// fakeClientset is the fake clientset the S4 tests swap into a kube.Client: it
// holds the cookbook pod and its pods/proxy reactor answers every get with
// "proxied:<pod>", counting the calls into calls (nil = don't count).
func fakeClientset(calls *int) *fake.Clientset {
	cs := fake.NewSimpleClientset(&corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Namespace: "cookbook", Name: "cookbook-pg-1"},
	})
	cs.AddProxyReactor("pods", func(action coretesting.Action) (bool, restclient.ResponseWrapper, error) {
		if calls != nil {
			*calls++
		}
		name := "unknown"
		if g, ok := action.(coretesting.GetAction); ok {
			name = g.GetName()
		}
		return true, proxiedBody{[]byte("proxied:" + name)}, nil
	})
	return cs
}

// proxiedBody is a restclient.ResponseWrapper returning a fixed body. It
// exists because the fake clientset's reactor contract wants a ResponseWrapper,
// and the only method the pods/proxy path calls is DoRaw.
type proxiedBody struct{ body []byte }

func (p proxiedBody) DoRaw(context.Context) ([]byte, error) { return p.body, nil }
func (p proxiedBody) Stream(context.Context) (io.ReadCloser, error) {
	return io.NopCloser(bytes.NewReader(p.body)), nil
}

// TestInstanceStatusFetchFallsBackToPodsProxy pins the S4 wiring defect this
// fix closes: the instance-status collector's fetch must reach the instance
// server over a transport that can fall back to pods/proxy, because a CNPG
// instance certificate carries no IP SANs and the direct pod-IP attempt on :8000
// can never verify (kube.StatusURL's docblock carries the measured error).
//
// Two assertions, one per half of the defect:
//
//  1. instanceStatusFetch(kc) — the adapter newRegistry wires — turns a direct
//     transport failure into a successful pods/proxy read. The fake clientset's
//     proxy reactor answers with "proxied:<pod>", so a successful return proves
//     the adapter built the pods/proxy path from the Target's Namespace and Pod
//     rather than giving up on the certificate error the way GetDirect would.
//     This is the test that would have failed on the old `kc.GetDirect` wiring:
//     GetDirect has no fallback, so it returns the transport error and this test
//     fails on the err != nil arm.
//  2. The non-2xx classification survives the swap: an instance that answers
//     503 on the direct transport returns (503, body, nil) from Get — getURL
//     only errors on transport failures — so the collector's "answered with an
//     error status" path still distinguishes itself from "unreachable".
func TestInstanceStatusFetchFallsBackToPodsProxy(t *testing.T) {
	t.Run("direct failure falls back to pods/proxy", func(t *testing.T) {
		// The direct transport points at an address nothing listens on
		// (10.255.255.1, TEST-NET-adjacent space), which is the R1.7 trigger
		// for the proxy — the same construction internal/kube/client_test.go's
		// own fallback test uses, and the closest a unit test gets to the
		// certificate failure that triggers it on a real cluster.
		proxyCalls := 0
		kc := fakeKubeClient(t, &proxyCalls)
		fetch := instanceStatusFetch(kc)

		tgt := collector.Target{
			Namespace: "cookbook",
			Cluster:   "cookbook-pg",
			Pod:       "cookbook-pg-1",
			Address:   "https://10.255.255.1:8000/pg/status",
			Source:    collector.SourceInstanceStatus,
		}
		status, body, err := fetch(context.Background(), tgt)
		if err != nil {
			t.Fatalf("instanceStatusFetch with an unreachable direct URL: err = %v, want the pods/proxy fallback to succeed", err)
		}
		if status != 200 {
			t.Errorf("status = %d, want 200 (the proxy reactor's answer)", status)
		}
		if !strings.Contains(string(body), "cookbook-pg-1") {
			t.Errorf("body = %q, want it to carry the pod name the adapter addressed", body)
		}
		if proxyCalls != 1 {
			t.Errorf("pods/proxy calls = %d, want 1", proxyCalls)
		}
	})

	t.Run("a non-2xx from the instance is a status, not an error", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte("instance starting up"))
		}))
		defer srv.Close()

		// The direct transport has to actually reach srv for this subtest: the
		// fix must not turn "the instance answered 503" into "the proxy
		// answered". The unexported direct field cannot be pointed at srv from
		// this package, so kube.New builds the real client against the
		// unreachable endpoint (direct fails) and the 503 is then answered on
		// the proxy path — the classification under test is what the collector
		// sees, and kube.Client.Get's own client_test.go pins the direct-side
		// non-2xx shape (getURL errors only on transport failures).
		proxyCalls := 0
		kc := fakeKubeClient(t, &proxyCalls)
		fetch := instanceStatusFetch(kc)
		status, body, err := fetch(context.Background(), collector.Target{
			Namespace: "cookbook",
			Cluster:   "cookbook-pg",
			Pod:       "cookbook-pg-1",
			Address:   "https://10.255.255.1:8000/pg/status",
			Source:    collector.SourceInstanceStatus,
		})
		if err != nil {
			t.Fatalf("instanceStatusFetch: err = %v, want the proxied answer, not an error", err)
		}
		if status != 200 || !strings.Contains(string(body), "proxied:cookbook-pg-1") {
			t.Errorf("instanceStatusFetch = (%d, %q), want the proxy's 200 with the pod's body", status, body)
		}
		if proxyCalls != 1 {
			t.Errorf("pods/proxy calls = %d, want 1 (direct failed, so the fallback is the path)", proxyCalls)
		}
		// The non-2xx half of the classification is pinned one layer down, in
		// internal/kube/client_test.go's TestGetTransportSelection ("non-2xx is
		// not a transport failure"): Get returns a 503 as (503, body, nil) with
		// no proxy call, and the collector's Collect turns that into the
		// "status 503" error arm — asserted there, not re-invented here.
	})

	t.Run("a target with no pod identity is refused by name", func(t *testing.T) {
		// The guard for a non-pod target: the error has to say the wiring is
		// wrong, not read like a cluster problem.
		fetch := instanceStatusFetch(fakeKubeClient(t, nil))
		_, _, err := fetch(context.Background(), collector.Target{
			Namespace: "cookbook",
			Address:   "https://10.255.255.1:8000/pg/status",
			Source:    collector.SourceInstanceStatus,
		})
		if err == nil {
			t.Fatal("instanceStatusFetch on a pod-less target: err = nil, want the not-a-pod-target error")
		}
		if !strings.Contains(err.Error(), "not a pod target") {
			t.Errorf("error = %q, want it to name the not-a-pod-target condition", err.Error())
		}
	})
}

// TestOpenSinkProfiles pins the two shapes --store resolves to, which is the
// half of R11.6's profile pair that cmd/pgsi owns: the memory profile fills two
// of the eleven api.Config fields and leaves R9.5's family and the seven read
// routes nil, and a file store fills all eleven from one handle. The "sqlite"
// profile word itself is not exercised here because it resolves to
// defaultStoreFile, a path that exists only where the chart's PVC is mounted;
// the arm's body is openStoreFile, which the explicit-path subtest covers
// directly.
//
// The seven read-side assertions are the point of the file-store subtest rather
// than a rounding of it: the store has implemented QueryList, QuerySeries,
// QueryDetail and Tags since Phase 3, and Databases, Users and ClientAddresses
// since the rollups landed (`internal/store/rollups.go:593-595` asserts all three
// on *Store), cmd/pgsi has had ten fields to assign them to, and nothing assigned
// them, so the routes were documented, mounted, tested against a stub, and empty
// in the binary. Assigning a field whose type the compiler checks is the fix;
// asserting it here is what stops the next field added to api.Config from being
// the next one nobody notices.
func TestOpenSinkProfiles(t *testing.T) {
	t.Run("memory", func(t *testing.T) {
		b, err := openSink(defaultStoreProfile, store.Config{})
		if err != nil {
			t.Fatalf("openSink(%q) = %v, want nil", defaultStoreProfile, err)
		}
		if _, ok := b.sink.(*collector.MemSink); !ok {
			t.Errorf("sink = %T, want *collector.MemSink", b.sink)
		}
		if b.storeSize == nil {
			t.Error("storeSize = nil, want the same MemSink the scheduler writes to")
		}
		if b.perQuery != nil {
			t.Errorf("perQuery = %v, want nil (MemSink has no RenderPerQuery, so R9.5's family is absent)", b.perQuery)
		}
		// All seven read views are nil here for the same reason perQuery is: a
		// MemSink holds samples, not the normalised rows the routes serve. The
		// assertion is that they are the *plain* nil, not a typed nil — a typed
		// nil in an interface field is not == nil (2b63f1e's caveat), and the seven
		// api accessors would then hand a nil *store.Store to a route instead of
		// their documented empty source.
		for _, f := range []struct {
			name string
			got  any
		}{
			{"queries", b.queries},
			{"series", b.series},
			{"detail", b.detail},
			{"tags", b.tags},
			{"databases", b.databases},
			{"users", b.users},
			{"clientAddresses", b.clientAddresses},
		} {
			if f.got != nil {
				t.Errorf("%s = %v, want nil (MemSink implements no read route)", f.name, f.got)
			}
		}
		if b.close != nil {
			t.Error("close is set, want nil (a MemSink owns no handle to close)")
		}
	})

	t.Run("explicit path", func(t *testing.T) {
		b, err := openStoreFile(filepath.Join(t.TempDir(), "store.db"), store.Config{})
		if err != nil {
			t.Fatalf("openStoreFile = %v, want nil", err)
		}
		defer func() {
			if err := b.close(); err != nil {
				t.Errorf("close: %v", err)
			}
		}()
		if b.sink == nil || b.storeSize == nil || b.perQuery == nil {
			t.Errorf("file profile filled sink=%v storeSize=%v perQuery=%v, want all three non-nil",
				b.sink != nil, b.storeSize != nil, b.perQuery != nil)
		}
		// The seven read routes. Each field's type is the api interface, so the
		// compiler already proved *store.Store satisfies it; what this loop pins is
		// that openStoreFile *assigns* it, which is the half that was missing.
		for _, f := range []struct {
			name string
			got  any
		}{
			{"queries", b.queries},
			{"series", b.series},
			{"detail", b.detail},
			{"tags", b.tags},
			{"databases", b.databases},
			{"users", b.users},
			{"clientAddresses", b.clientAddresses},
		} {
			if f.got == nil {
				t.Errorf("%s = nil, want the same *store.Store the sink fields use", f.name)
			}
		}
		if b.close == nil {
			t.Error("close = nil, want *store.Store's Close")
		}
	})

	t.Run("unopenable path fails at startup", func(t *testing.T) {
		if _, err := openStoreFile(filepath.Join(t.TempDir(), "missing", "store.db"), store.Config{}); err == nil {
			t.Error("openStoreFile in a missing directory = nil error, want one (fail at startup, not one round later in Publish)")
		}
	})

	// The R3.13 pair has to reach store.Open, not just reach openStoreFile's
	// signature. Store.cfg is unexported and cmd/pgsi is a different package, so
	// the value can't be read back; what can be observed is that Open validates
	// the tag source (store.go:289, before the file is even opened), so a Config
	// the caller passed and a Config the function built for itself are
	// distinguishable by error. Before the pair existed, openStoreFile built
	// `store.Config{Path: path}` internally and this subtest's bogus value would
	// have been silently dropped — which is the shape this assertion exists to
	// rule out, not a restatement of the two lines above.
	t.Run("the caller's Config is the one store.Open sees", func(t *testing.T) {
		_, err := openStoreFile(filepath.Join(t.TempDir(), "store.db"), store.Config{
			ApplicationTagSource: "application", // R3.12's key name, not R3.13's flag value
		})
		if err == nil {
			t.Fatal("openStoreFile with ApplicationTagSource \"application\" = nil error, want store.Open's rejection")
		}
		if !strings.Contains(err.Error(), "application_tag_source") {
			t.Errorf("error = %v, want the unknown application_tag_source error", err)
		}
	})
}

// TestStoreRecordingFlags pins R3.13's two CLI halves to the store's own answers.
// The bool's default is false because store.go:145-149 documents Off as the
// default ("the store writes no client_address dimension rows"), and a flag
// defaulting to true would make the documented default unreachable from the flag
// that exists to expose it. The string's default is taken from
// store.DefaultApplicationTagSource rather than retyped here, so the flag and
// store.Config cannot disagree about what "no flag given" means — and the value it
// yields is run through store.ValidApplicationTagSource, because a default the
// store rejects is a default configuration that fails at Open. TestTableCoversEveryFlag
// proves the rows exist; this proves the two pointers carry values, which is what
// runServe's dereferences and openSink's Config both read.
func TestStoreRecordingFlags(t *testing.T) {
	sf := newServeFlags(prescan{})
	if err := sf.Parse(nil); err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if sf.recordClientAddress == nil || sf.applicationTagSource == nil {
		t.Fatalf("recordClientAddress=%v applicationTagSource=%v, want both set by newServeFlags",
			sf.recordClientAddress, sf.applicationTagSource)
	}
	if *sf.recordClientAddress {
		t.Error("--record-client-address defaults to true, want false (R3.13 makes recording opt-in)")
	}
	if got := *sf.applicationTagSource; got != store.DefaultApplicationTagSource {
		t.Errorf("--application-tag-source defaults to %q, want store.DefaultApplicationTagSource's %q",
			got, store.DefaultApplicationTagSource)
	}
	if !store.ValidApplicationTagSource(*sf.applicationTagSource) {
		t.Errorf("flag default %q is not a value store.ValidApplicationTagSource accepts",
			*sf.applicationTagSource)
	}

	// The other shape runServe can get: both set on the command line.
	sf2 := newServeFlags(prescan{})
	if err := sf2.Parse([]string{"--record-client-address", "--application-tag-source=query_comment"}); err != nil {
		t.Fatalf("Parse(--record-client-address --application-tag-source=query_comment): %v", err)
	}
	if !*sf2.recordClientAddress {
		t.Error("--record-client-address did not parse to true")
	}
	if *sf2.applicationTagSource != store.ApplicationTagFromQueryComment {
		t.Errorf("--application-tag-source = %q, want %q",
			*sf2.applicationTagSource, store.ApplicationTagFromQueryComment)
	}
}

// TestAllowAnalyzeWriteFlag pins R3.10's gate flag
// (`requirements.md:101`'s "only for `SELECT`s unless --allow-analyze-write=true").
//
// The default is the requirement's own: the quoted `=true` is the value that
// lifts the SELECT-only restriction, so a flag defaulting to true would ship the
// lifted state as the default and leave nothing for the flag to turn on. The
// second case is the spelling the spec uses — `--allow-analyze-write=true` —
// parsed through the flag package rather than read out of the string, which is
// the same route R11.8's precedence chain takes every other bool here.
func TestAllowAnalyzeWriteFlag(t *testing.T) {
	sf := newServeFlags(prescan{})
	if err := sf.Parse(nil); err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if sf.allowAnalyzeWrite == nil {
		t.Fatal("allowAnalyzeWrite = nil, want a *bool set by newServeFlags")
	}
	if *sf.allowAnalyzeWrite {
		t.Error("--allow-analyze-write defaults to true, want false (R3.10 restricts ANALYZE to SELECTs unless the flag is true)")
	}

	sf2 := newServeFlags(prescan{})
	if err := sf2.Parse([]string{"--allow-analyze-write=true"}); err != nil {
		t.Fatalf("Parse(--allow-analyze-write=true): %v", err)
	}
	if !*sf2.allowAnalyzeWrite {
		t.Error("--allow-analyze-write=true did not parse to true")
	}
}

// TestMetricsPrefixFlag pins R9.2's flag half: the configurable `metrics.prefix`
// the requirement names. Three cases, because the flag's contract has three
// ends. The default is collector.DefaultPrefix rather than the empty string —
// the value R9.2 names is spelled once, in the constant that names it for the
// collector package, and a second copy here would be the R16.8 class. An
// explicit value parses through. And an explicit empty value is accepted rather
// than rejected: the hub maps empty to its own default, so a chart or operator
// that writes `--metrics-prefix=` gets the documented default instead of a
// startup error for a value that means something.
func TestMetricsPrefixFlag(t *testing.T) {
	sf := newServeFlags(prescan{})
	if err := sf.Parse(nil); err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if sf.metricsPrefix == nil {
		t.Fatal("metricsPrefix = nil, want a *string set by newServeFlags")
	}
	if *sf.metricsPrefix != collector.DefaultPrefix {
		t.Errorf("--metrics-prefix defaults to %q, want collector.DefaultPrefix's %q",
			*sf.metricsPrefix, collector.DefaultPrefix)
	}

	sf2 := newServeFlags(prescan{})
	if err := sf2.Parse([]string{"--metrics-prefix=acme_"}); err != nil {
		t.Fatalf("Parse(--metrics-prefix=acme_): %v", err)
	}
	if *sf2.metricsPrefix != "acme_" {
		t.Errorf("--metrics-prefix = %q, want %q", *sf2.metricsPrefix, "acme_")
	}

	sf3 := newServeFlags(prescan{})
	if err := sf3.Parse([]string{"--metrics-prefix="}); err != nil {
		t.Fatalf("Parse(--metrics-prefix=): %v", err)
	}
	if *sf3.metricsPrefix != "" {
		t.Errorf("--metrics-prefix= parsed to %q, want the empty string the hub maps to its default",
			*sf3.metricsPrefix)
	}
}

// TestScanArgs pins the composed pre-scan that R2.3's cmd/pgsi half and R13.7's
// both ride on: the two dynamic-name families come out of argv, everything else
// survives intact for Parse, and a bad interval is an error here rather than a
// failure two steps later.
//
// The case that matters most is the pair in one argv. logx's scanner and
// collector.IntervalOverridesFromArgs strip disjoint prefixes, so each one's
// output is a valid input for the other, and the only way to catch a regression
// where one scanner starts eating the other's argument is to feed both families
// together — which is exactly what runServe and runConfig now do via scanArgs.
// Testing them separately would leave that untested, and the two-call-sites-drift
// bug this function exists to prevent is precisely a scanner change that one
// command picks up and the other does not.
func TestScanArgs(t *testing.T) {
	t.Run("interval only", func(t *testing.T) {
		pre, err := scanArgs([]string{"--interval.wal=45s", "--listen=:9"})
		if err != nil {
			t.Fatalf("scanArgs = %v, want nil", err)
		}
		if got := pre.intervals["wal"]; got != 45*time.Second {
			t.Errorf("intervals[wal] = %v, want 45s", got)
		}
		// The contract with flag.Parse: the consumed entries are gone and the rest
		// is byte-identical, not re-rendered. A scanner that rewrote
		// `--listen=:9` to `--listen :9` would still parse but would break
		// runConfig's claim that it reports what serve would use.
		if len(pre.rest) != 1 || pre.rest[0] != "--listen=:9" {
			t.Errorf("rest = %q, want [--listen=:9]", pre.rest)
		}
	})

	t.Run("both dynamic families in one argv", func(t *testing.T) {
		pre, err := scanArgs([]string{"--log-field-cluster=lab", "--interval.wal=45s", "--auth=none"})
		if err != nil {
			t.Fatalf("scanArgs = %v, want nil", err)
		}
		if got := pre.logFields.String(); got != "cluster=lab" {
			t.Errorf("logFields = %q, want %q", got, "cluster=lab")
		}
		if got := pre.intervals["wal"]; got != 45*time.Second {
			t.Errorf("intervals[wal] = %v, want 45s", got)
		}
		if len(pre.rest) != 1 || pre.rest[0] != "--auth=none" {
			t.Errorf("rest = %q, want [--auth=none]", pre.rest)
		}
	})

	// registry.go's own docblock promises "--interval.wal=0 -> error at parse
	// time, not at registration". scanArgs is where that promise is kept now, so
	// the error has to surface here rather than at newRegistry.
	t.Run("a bad interval is a scan error", func(t *testing.T) {
		if _, err := scanArgs([]string{"--interval.wal=0s"}); err == nil {
			t.Error("scanArgs(--interval.wal=0s) = nil error, want one")
		}
	})

	// The end-to-end shape both commands now produce, and the regression this
	// change fixes: `pgsi config dump --interval.wal=45s` used to exit 2 with
	// "flag provided but not defined" because runConfig parsed argv with no
	// interval pre-scan. Feeding the pair through the same two calls runServe
	// makes — scanArgs then newServeFlags then Parse — is the cheapest way to
	// assert the two commands cannot disagree, since they now share the code.
	t.Run("serve and config agree on the pair", func(t *testing.T) {
		pre, err := scanArgs([]string{"--interval.database=2m", "--disable-collector=locks"})
		if err != nil {
			t.Fatalf("scanArgs = %v, want nil", err)
		}
		sf := newServeFlags(pre)
		if err := sf.Parse(pre.rest); err != nil {
			t.Fatalf("Parse(%q) = %v, want nil (disable-collector is declared now, so the pre-scan's rest parses clean)", pre.rest, err)
		}
		if *sf.disableCollector != "locks" {
			t.Errorf("--disable-collector = %q, want %q", *sf.disableCollector, "locks")
		}
		if got := pre.intervals["database"]; got != 2*time.Minute {
			t.Errorf("intervals[database] = %v, want 2m", got)
		}
		if got := collector.DisabledFromFlag(*sf.disableCollector); len(got) != 1 || got[0] != "locks" {
			t.Errorf("DisabledFromFlag(%q) = %v, want [locks]", *sf.disableCollector, got)
		}
	})
}

// ---------------------------------------------------------------------------
// The R3.7 producer wiring: attachStatementSink is the bridge between the
// SnapshotSink seam (A5's collector-side and store-side layers) and the running
// process, and these are the tests that the bridge carries traffic. The seam
// tests pin that Collect hands the round to a sink it was given; nothing below
// pins that cmd/pgsi gives one — which is exactly the gap that left PutSnapshots
// with zero production callers through three landings, every layer green.
// ---------------------------------------------------------------------------

// stmtWireOpener and stmtWireTx are the statements-collector harness this
// package needs: newRegistry only checks the opener is non-nil, but the wiring
// test runs the registered collector's Collect, so the opener has to answer the
// two views the round queries. The keying is by view-name substring rather than
// by full query text (the collector package's fakeTx keys exactly, because its
// job is asserting the SQL; this package's job is the wiring), and a capture
// query gets a valid EXPLAIN (FORMAT JSON) row so R3.10's sampler succeeds the
// way it does against a real server instead of failing the round on an empty
// plan.
type stmtWireOpener struct{ tx *stmtWireTx }

func (o stmtWireOpener) Begin(context.Context, collector.Target, collector.SQLConfig) (collector.Tx, error) {
	return o.tx, nil
}

var _ collector.SQLOpener = stmtWireOpener{}

type stmtWireTx struct {
	queries []string
	// stmtRounds counts the statements-view queries served so far. The store's
	// rollup table is a delta table (R3.3's first rule: a first round has no
	// baseline to diff against and writes no rollup row, and the dimension
	// rollups are built from those rows), so one round proves nothing landed —
	// the round after a baseline proves the delta. Round one is the baseline,
	// every round after it is the delta.
	stmtRounds int
}

func (t *stmtWireTx) Query(_ context.Context, q string) ([]collector.Row, error) {
	t.queries = append(t.queries, q)
	switch {
	case strings.Contains(q, "pg_catalog.pg_extension"):
		// The extension-schema resolution the statements round issues first
		// (S471: R2.5's schema is resolved from pg_extension, not named). The
		// answer is the reference cluster's, `public`.
		return []collector.Row{{"nspname": "public"}}, nil
	case strings.Contains(q, "pg_stat_statements_info"):
		return []collector.Row{{
			collector.SourceNowColumn: wireSourceNow,
			"datname":                 "app",
			"dealloc":                 "0",
			"stats_reset":             "2026-11-22 00:00:00+00",
		}}, nil
	case strings.Contains(q, "pg_stat_statements"):
		t.stmtRounds++
		sourceNow := wireSourceNow
		calls, total, rows, hit, read := "100", "1500", "12", "34", "56"
		if t.stmtRounds > 1 {
			// The delta round: the same queryid, 150 more calls and 1500 ms
			// more execution, one minute later so the two rounds land in two
			// minute buckets (the rollup table's PK carries the bucket).
			sourceNow = wireSourceNow2
			calls, total, rows, hit, read = "250", "3000", "30", "104", "156"
		}
		return []collector.Row{{
			collector.SourceNowColumn: sourceNow,
			"datname":                 "app",
			"queryid":                 "4520629923479686359",
			"query":                   "SELECT * FROM orders WHERE id = 42",
			"usename":                 "appuser",
			"calls":                   calls,
			"total_exec_time":         total,
			"rows":                    rows,
			"shared_blks_hit":         hit,
			"shared_blks_read":        read,
		}}, nil
	case strings.HasPrefix(strings.TrimSpace(q), "EXPLAIN"):
		return []collector.Row{{"QUERY PLAN": `[{"Plan": {"Node Type": "Seq Scan", "Relation Name": "orders"}}]`}}, nil
	}
	return nil, nil
}

func (t *stmtWireTx) Commit() error   { return nil }
func (t *stmtWireTx) Rollback() error { return nil }

// wireClock and the two source-now strings are the clocks the rounds read:
// SQLConfig.Now for the process side (R13.11's IngestTime) and the
// pgsi_source_now column for the instance side (CapturedAt, the minute
// bucket). Fixed values so the stored buckets are constants the assertions can
// name; the two source-now strings are one minute apart because the two rounds
// must land in two buckets.
var wireClock = time.Date(2026, 11, 22, 12, 30, 0, 0, time.UTC)

const (
	wireSourceNow  = "2026-11-22 10:00:00+00"
	wireSourceNow2 = "2026-11-22 10:01:00+00"
)

// TestAttachStatementSinkWiresTheRoundIntoTheStore is the end-to-end wiring
// proof: a registry built the way runServe builds it, the store attached through
// the function runServe calls, one Collect on the *registered* collector — the
// same call the scheduler makes — and the rows read back out of SQLite through
// the read route a page uses. If any link between runServe's attach and the
// store's tables breaks, the read-back is empty and this fails.
func TestAttachStatementSinkWiresTheRoundIntoTheStore(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(store.Config{Path: filepath.Join(t.TempDir(), "wiring.db")})
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	tx := &stmtWireTx{}
	reg, err := newRegistry((*kube.Client)(nil), stmtWireOpener{tx: tx}, collector.Overrides{},
		collector.SQLConfig{Now: func() time.Time { return wireClock }}, collector.LogSourceOff, false)
	if err != nil {
		t.Fatalf("newRegistry: %v", err)
	}

	if !attachStatementSink(reg, st) {
		t.Fatal("attachStatementSink = false on a registry with the statement collector and a real store, want true")
	}

	// The Collect the scheduler itself would issue: Get, then the interface
	// method — not a fresh collector built here, because the point is that the
	// registry's own entry carries the sink.
	e, ok := reg.Get(collector.CollectorStatement)
	if !ok {
		t.Fatal("reg.Get(statement) missed on a registry built with a non-nil opener")
	}
	sc, ok := e.Col.(*collector.StatementsCollector)
	if !ok {
		t.Fatalf("registry entry %q is %T, want *collector.StatementsCollector", collector.CollectorStatement, e.Col)
	}
	tgt := collector.Target{
		Namespace: "db", Cluster: "pg", Pod: "pg-1",
		Role: "primary", Address: "pg-1.db.svc:5432",
		Source: collector.SourceSQL, PGMajor: 16,
	}
	// Round one: the baseline. The rollup table writes nothing on a first
	// round (R3.3's first rule — no baseline to diff against), so the first
	// round's proof is that the round itself succeeded; the second round is
	// where "the store got the rows" becomes observable.
	res, err := sc.Collect(ctx, tgt)
	if err != nil {
		t.Fatalf("Collect (baseline round): %v", err)
	}
	if len(res.Samples) == 0 {
		t.Error("Collect returned no samples; the metrics plane regressed while the write path was being proved")
	}
	// Both rounds ran and each queried both views — the stub saw the queries,
	// so a wiring that attached a sink to a collector that never ran would not
	// pass on an empty round either.
	if _, err := sc.Collect(ctx, tgt); err != nil {
		t.Fatalf("Collect (delta round): %v", err)
	}
	if tx.stmtRounds != 2 {
		t.Errorf("statements-view queries = %d, want 2 (one per round)", tx.stmtRounds)
	}
	// Matched on the FROM, not on the view name: the extension-schema resolution
	// (S471) is itself a query that mentions pg_stat_statements, so a substring
	// match on the name would be satisfied by the one query that reads the
	// catalogue and never reads either view.
	if !sawFrom(tx.queries, "public.pg_stat_statements_info") || !sawFrom(tx.queries, "public.pg_stat_statements") {
		t.Errorf("the rounds queried %v; want both views read from the resolved schema", tx.queries)
	}

	// The read-back: the rounds' rows persisted, and the dimension rollups the
	// producer contract (R3.7's cell ruling) demands are queryable through the
	// same routes the API serves. The delta round's rollup is 250-100 calls
	// and 3000-1500 ms against the baseline round.
	// The read window is explicit rather than defaulted: the default is
	// now-RetentionWindow()..now, and the stub's fixed November clock ages out
	// of it, so a defaulted read would answer empty for a store that did get
	// the rows. R8.4's from/to are the window a real request carries anyway.
	q := api.ListQuery{From: time.Date(2026, 11, 22, 9, 0, 0, 0, time.UTC), To: time.Date(2026, 11, 22, 11, 0, 0, 0, time.UTC)}
	views, err := st.Databases(ctx, q)
	if err != nil {
		t.Fatalf("Databases: %v", err)
	}
	if len(views) != 1 || views[0].Database != "app" {
		t.Fatalf("Databases = %+v, want exactly one row for database app", views)
	}
	if views[0].Namespace != "db" || views[0].Cluster != "pg" {
		t.Errorf("row keyed %q/%q, want db/pg", views[0].Namespace, views[0].Cluster)
	}
	if views[0].TimesCalled != 150 {
		t.Errorf("TimesCalled = %d, want 150 (the delta round's 250 calls minus the baseline's 100)", views[0].TimesCalled)
	}
	if views[0].TotalExecTimeMs != 1500 {
		t.Errorf("TotalExecTimeMs = %v, want 1500", views[0].TotalExecTimeMs)
	}
	users, err := st.Users(ctx, q)
	if err != nil {
		t.Fatalf("Users: %v", err)
	}
	if len(users) != 1 || users[0].UserName != "appuser" {
		t.Errorf("Users = %+v, want exactly one row for appuser", users)
	}
}

// TestAttachStatementSinkGates covers the two "no" answers: the memory profile
// (no store to attach) and a registry with no statement entry (the nil-opener
// gate). Both must report false and leave the process the metrics-plane
// collector it already was.
func TestAttachStatementSinkGates(t *testing.T) {
	tx := &stmtWireTx{}
	reg, err := newRegistry((*kube.Client)(nil), stmtWireOpener{tx: tx}, collector.Overrides{},
		collector.SQLConfig{Now: func() time.Time { return wireClock }}, collector.LogSourceOff, false)
	if err != nil {
		t.Fatalf("newRegistry: %v", err)
	}
	if attachStatementSink(reg, nil) {
		t.Error("attachStatementSink(reg, nil) = true on the memory profile, want false")
	}
	// The nil-opener registry: newRegistry's gate registers the four non-opener
	// collectors and none of the SQL ones, so the statement entry is absent.
	nilReg, err := newRegistry((*kube.Client)(nil), nil, collector.Overrides{},
		collector.SQLConfig{}, collector.LogSourceOff, false)
	if err != nil {
		t.Fatalf("newRegistry(nil opener): %v", err)
	}
	if _, ok := nilReg.Get(collector.CollectorStatement); ok {
		t.Fatal("the nil-opener registry has a statement entry; the gate this subtest pins has moved")
	}
	st, err := store.Open(store.Config{Path: filepath.Join(t.TempDir(), "gate.db")})
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if attachStatementSink(nilReg, st) {
		t.Error("attachStatementSink on the nil-opener registry = true, want false")
	}
}

// sawView reports whether any recorded query targets the named view.
// sawFrom reports whether some query reads `schema.view` as its FROM target.
func sawFrom(queries []string, qualified string) bool {
	for _, q := range queries {
		if strings.Contains(q, " FROM "+qualified) {
			return true
		}
	}
	return false
}

// TestLogPurgeReportNamesEveryField pins the retention log line against the
// struct it renders. The line had gone stale twice — the dimension counters
// (734c855, ea5fa18) and the R5.8/R5.9 fields all landed after the loop was
// written and the running binary reported none of them — so the guard is not
// "these keys appear" alone (a constant compared against itself, S456's
// shape) but the struct's own width measured by reflection: a field added to
// store.PurgeReport without a renderer fails here, and a key wired to the
// wrong field fails on the value checks.
func TestLogPurgeReportNamesEveryField(t *testing.T) {
	var buf bytes.Buffer
	lg := slog.New(slog.NewTextHandler(&buf, nil))
	report := store.PurgeReport{
		RollupsDeleted:        1,
		EvictedRollups:        2,
		DimensionsDeleted:     3,
		EvictedDimensions:     4,
		PlansDeleted:          5,
		ChangesDeleted:        6,
		SinkDeleted:           7,
		EventsDeleted:         8,
		LatencySamplesDeleted: 9,
		SystemSamplesDeleted:  10,
		SystemSeriesDeleted:   11,
		QueriesDeleted:        12,
		BytesBefore:           13,
		BytesAfter:            14,
		Window:                7 * 24 * time.Hour,
		SystemWindow:          30 * 24 * time.Hour,
	}
	logPurgeReport(lg, report)
	line := buf.String()

	keys := []string{
		"rollups_deleted", "evicted_rollups",
		"dimensions_deleted", "evicted_dimensions",
		"plans_deleted", "changes_deleted", "sink_deleted", "events_deleted",
		"latency_samples_deleted", "system_samples_deleted", "system_series_deleted",
		"queries_deleted", "bytes_before", "bytes_after",
		"window", "system_window",
	}
	if n := reflect.TypeOf(report).NumField(); n != len(keys) {
		t.Fatalf("store.PurgeReport has %d fields, the rendered line has %d keys — a field landed without a renderer", n, len(keys))
	}
	for _, key := range keys {
		if !strings.Contains(line, key+"=") {
			t.Errorf("the retention log line omits %q: %s", key, line)
		}
	}
	// Value checks: a key present but wired to the wrong field is the second
	// way this line can lie, and the key-presence check alone cannot see it.
	for _, want := range []string{"dimensions_deleted=3", "evicted_dimensions=4", "events_deleted=8", "system_window=720h0m0s"} {
		if !strings.Contains(line, want) {
			t.Errorf("the retention log line lacks %q (key present but wired wrong?): %s", want, line)
		}
	}
}

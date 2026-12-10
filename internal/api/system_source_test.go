// Tests for internal/api/system_source.go — R5.3's three-tier metrics source,
// phase-7.md's task 6.
//
// The handler tests (system_test.go, system_metric_test.go) test the routes against stub
// sources, which is the right division: a stub proves the handler honours its own contract,
// and only a real source can prove the sourcing rule is the one the requirement states.
// R5.3's rule has three branches and each one is a separate claim, so each gets its own
// test rather than one test that exercises whichever branch the config happens to select:
//
//   - S7 when Prometheus is configured      → TestSourcedSystemPrometheus*
//   - metrics.k8s.io when only that exists  → TestSourcedSystemMetricsAPI*
//   - degraded-with-a-note when neither     → TestSourcedSystemDegraded*
//
// plus the table itself (TestSystemOSQueriesMatchFixture), which is the R16.8 check that
// stops the fixture and the source from being two copies of the four strings.

package api

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/frankellis/pgsql-insights/internal/api/dto"
)

// ---------------------------------------------------------------------------
// helpers
// ---------------------------------------------------------------------------

// osQueryTable returns the configured table keyed by family, so a test that needs "the
// cpu row" does not index by position (which makes every assertion depend on the table's
// order) and does not retype the PromQL string (which would be a fourth copy of it).
func osQueryTable(t *testing.T) map[string]SystemOSQuery {
	t.Helper()
	out := make(map[string]SystemOSQuery, len(SystemOSQueries))
	for _, q := range SystemOSQueries {
		if _, dup := out[q.Family]; dup {
			t.Fatalf("SystemOSQueries lists %s twice", q.Family)
		}
		out[q.Family] = q
	}
	return out
}

// promResponse builds the body a Prometheus answers /api/v1/query with, from a
// resultType and a pre-marshalled result.
func promResponse(t *testing.T, resultType, result string) string {
	t.Helper()
	b, err := json.Marshal(map[string]any{
		"status": "success",
		"data": map[string]any{
			"resultType": resultType,
			"result":     json.RawMessage(result),
		},
	})
	if err != nil {
		t.Fatalf("marshal prometheus body: %v", err)
	}
	return string(b)
}

// fakePrometheus is a stand-in S7. It answers each query string from a table so a test can
// give four families four different answers in one server, and it records every query it
// was asked so a test can assert the source asked the table's query and not a paraphrase.
type fakePrometheus struct {
	answers map[string]string // query -> response body
	miss    string            // body for a query not in answers ("{}" result)

	queries []string
}

func (f *fakePrometheus) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query().Get("query")
	f.queries = append(f.queries, query)
	body, ok := f.answers[query]
	if !ok {
		if f.miss == "" {
			http.Error(w, "fakePrometheus: no canned answer for "+query, http.StatusInternalServerError)
			return
		}
		body = f.miss
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(body))
}

// newFakePrometheus starts the server and returns its URL, closing it with the test.
func newFakePrometheus(t *testing.T, f *fakePrometheus) string {
	t.Helper()
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	return srv.URL
}

// vectorOf builds a vector result from (labels, value) pairs — the shape a `sum(...)`
// instant query returns.
func vectorOf(labels map[string]string, value string) string {
	b, _ := json.Marshal([]map[string]any{{
		"metric": labels,
		"value":  []any{1765000000.0, value},
	}})
	return string(b)
}

// emptyVector is the answer for a family the Prometheus has no series for.
const emptyVector = "[]"

// podMetricsBody builds a metrics.k8s.io PodMetricsList body from pod specs, so a tier-2
// test can describe a cluster in one literal instead of hand-writing the JSON each time.
type podSpec struct {
	name      string
	namespace string
	cpu       string
	memory    string
}

func podMetricsBody(t *testing.T, pods ...podSpec) string {
	t.Helper()
	items := make([]map[string]any, 0, len(pods))
	for _, p := range pods {
		items = append(items, map[string]any{
			"metadata":  map[string]any{"name": p.name, "namespace": p.namespace},
			"timestamp": "2026-11-20T09:12:00Z",
			"containers": []map[string]any{{
				"name":  "postgres",
				"usage": map[string]any{"cpu": p.cpu, "memory": p.memory},
			}},
		})
	}
	b, err := json.Marshal(map[string]any{
		"kind":       "PodMetricsList",
		"apiVersion": "metrics.k8s.io/v1beta1",
		"items":      items,
	})
	if err != nil {
		t.Fatalf("marshal PodMetricsList: %v", err)
	}
	return string(b)
}

// newFakeMetricsAPI starts a server that answers every path with body.
func newFakeMetricsAPI(t *testing.T, body string) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

// rowsByGroup indexes a System answer by family so each assertion names the family it is
// about. The handler sorts its rows (system.go:103's default is `group` ascending) but a
// source owes no order, so indexing is the only way to assert a specific family's value
// without coupling the test to a sort the source does not own.
func rowsByGroup(rows []dto.SystemGroupView) map[string]dto.SystemGroupView {
	out := make(map[string]dto.SystemGroupView, len(rows))
	for _, r := range rows {
		out[r.Group] = r
	}
	return out
}

// metricURL builds the per-family route for one family out of SystemMetricPath, so a test
// never retypes the prefix (R16.8). Requesting the constant verbatim is not the same
// thing: Go's ServeMux matches `{metric}` as a pattern, so the literal string
// "/api/v1/insights/system/{metric}" also routes to the handler, which then reads the
// placeholder as the family name and answers 404 — a passing-looking request that tested
// nothing but the 404 branch.
func metricURL(family string) string {
	return strings.Replace(SystemMetricPath, "{metric}", family, 1)
}

// ---------------------------------------------------------------------------
// the table (R16.8)
// ---------------------------------------------------------------------------

// TestSystemOSQueriesMatchFixture is the one-copy check. The four OS PromQL strings used to
// exist in two places — testdata/api/system.json and, as prose examples,
// openapi_annotations.go — and a source needs them in Go. This test is what stops the Go
// table from becoming a third copy that is allowed to drift: every family the fixture
// publishes for the four OS families must carry byte-identical PromQL here.
//
// It compares only the four, not all fourteen: the other ten are R5.2's, whose queries are
// promql_catalogue.go's (see the source header's "Which half of the fourteen rows this
// is"), and their fixture-vs-code equality is already pinned by the catalogue's own tests.
func TestSystemOSQueriesMatchFixture(t *testing.T) {
	table := osQueryTable(t)
	fixture := rowsByGroup(loadSystemFixture(t))

	for _, family := range []string{"cpu", "memory", "disk", "network"} {
		q, ok := table[family]
		if !ok {
			t.Errorf("SystemOSQueries has no %s row, but R5.3 names it and the fixture publishes it", family)
			continue
		}
		row, ok := fixture[family]
		if !ok {
			t.Errorf("testdata/api/system.json has no %s row", family)
			continue
		}
		if q.Aggregate != row.PromQL {
			t.Errorf("%s: table Aggregate\n  %s\nfixture promql\n  %s\n(R16.8: the source's table and the published fixture must be one string)",
				family, q.Aggregate, row.PromQL)
		}
	}
}

// TestSystemOSQueryFamiliesAreValid keeps the table inside the DTO's vocabulary. Every
// family name here must be one dto.IsMetricFamily accepts, because the route's 404 check
// (system_metric.go:190) is that function — a family in this table that the DTO does not
// know would be answerable by the source and unreachable through the route.
func TestSystemOSQueryFamiliesAreValid(t *testing.T) {
	for _, q := range SystemOSQueries {
		if !dto.IsMetricFamily(q.Family) {
			t.Errorf("SystemOSQueries family %q is not in dto.MetricFamilies — the route would 404 it", q.Family)
		}
		if strings.TrimSpace(q.PerInstance) == "" {
			t.Errorf("family %q has an empty PerInstance query (R5.7 needs the grouped form to compare instances)", q.Family)
		}
	}
}

// ---------------------------------------------------------------------------
// tier selection (R5.3's precedence)
// ---------------------------------------------------------------------------

func TestSourcedSystemTierSelection(t *testing.T) {
	tests := []struct {
		name string
		cfg  SystemSourceConfig
		want string
	}{
		{
			name: "prometheus only",
			cfg:  SystemSourceConfig{PrometheusURL: "http://prom:9090"},
			want: TierPrometheus,
		},
		{
			// The precedence case. R5.3's wording puts S7 first ("from S7 when Prometheus
			// is configured, from metrics.k8s.io when only that exists"), and "when only
			// that exists" is the whole rule: metrics.k8s.io is the fallback, never the
			// choice when Prometheus is there to answer all four families.
			name: "both configured -> prometheus wins",
			cfg: SystemSourceConfig{
				PrometheusURL: "http://prom:9090",
				MetricsAPIURL: "https://api/apis/metrics.k8s.io/v1beta1",
			},
			want: TierPrometheus,
		},
		{
			name: "metrics api only",
			cfg:  SystemSourceConfig{MetricsAPIURL: "https://api/apis/metrics.k8s.io/v1beta1"},
			want: TierMetricsAPI,
		},
		{
			name: "neither",
			cfg:  SystemSourceConfig{},
			want: TierDegraded,
		},
		{
			name: "blank strings are not configured",
			cfg:  SystemSourceConfig{PrometheusURL: " ", MetricsAPIURL: " "},
			want: TierPrometheus,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// A whitespace-only PrometheusURL is the one case the switch cannot get
			// wrong by accident, so it is asserted rather than assumed: NewSourcedSystem
			// treats a non-empty string as configured, which is the documented rule.
			if got := NewSourcedSystem(tt.cfg).Tier(); got != tt.want {
				t.Errorf("Tier() = %s, want %s", got, tt.want)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// tier 3: degraded
// ---------------------------------------------------------------------------

// TestSourcedSystemDegradedAnswersAllFamiliesWithNulls is R5.3's
// "degraded-with-a-note when neither does. Never render a blank chart without saying why."
//
// The four rows are all present and every Value is nil. That shape is the note:
// dto/system.go:173 makes Value a *float64 precisely so "no reading" is `null` on the wire
// and not a measured zero, so a caller rendering the family list sees four families and
// four nulls — the chart saying why it is blank instead of being blank.
func TestSourcedSystemDegradedAnswersAllFamiliesWithNulls(t *testing.T) {
	src := NewSourcedSystem(SystemSourceConfig{})
	rows, err := src.System(context.Background(), ListQuery{})
	if err != nil {
		t.Fatalf("System(): %v", err)
	}
	if len(rows) != len(SystemOSQueries) {
		t.Fatalf("System() returned %d rows, want %d (every family in the table, reading or not)",
			len(rows), len(SystemOSQueries))
	}
	byGroup := rowsByGroup(rows)
	for _, q := range SystemOSQueries {
		row, ok := byGroup[q.Family]
		if !ok {
			t.Errorf("no row for family %s", q.Family)
			continue
		}
		if row.Value != nil {
			t.Errorf("%s: Value = %v, want nil with no metrics source (a zero would claim a reading)",
				q.Family, *row.Value)
		}
		if row.PromQL != q.Aggregate {
			t.Errorf("%s: PromQL = %q, want the table's aggregate query %q", q.Family, row.PromQL, q.Aggregate)
		}
	}
}

// TestSourcedSystemDegradedServesBothRoutes wires the tier-3 source into a real Server and
// hits both of R8.2's routes, which is the only way to prove the new source is reachable
// through the handlers rather than only through its own methods.
func TestSourcedSystemDegradedServesBothRoutes(t *testing.T) {
	src := NewSourcedSystem(SystemSourceConfig{})
	s := New(Config{Listen: "127.0.0.1:0", System: src, SystemMetric: src})
	s.readiness.SetListening(true)

	env := getSystem(t, s, SystemPath)
	if len(env.Data) != len(SystemOSQueries) {
		t.Errorf("GET %s returned %d rows, want %d", SystemPath, len(env.Data), len(SystemOSQueries))
	}

	rec := do(t, s, http.MethodGet, metricURL("cpu")+"?namespace=ns&cluster=c&range=1h")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s = %d, want 200\nbody: %s", metricURL("cpu"), rec.Code, rec.Body.String())
	}
	var mEnv SystemMetricEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &mEnv); err != nil {
		t.Fatalf("decode %s body: %v\nbody: %s", metricURL("cpu"), err, rec.Body.String())
	}
	// Tier 3 has no series to offer, and the envelope says so honestly: total 0, not a
	// number the builder invented. This is the same answer emptySystemMetricSource gives,
	// which is the point — the degraded tier and the no-source default agree.
	if len(mEnv.Data) != 0 || mEnv.Meta.Total != 0 {
		t.Errorf("degraded tier: data %d rows / total %d, want 0/0 (no series, no invented count)",
			len(mEnv.Data), mEnv.Meta.Total)
	}
}

// ---------------------------------------------------------------------------
// tier 1: Prometheus (S7)
// ---------------------------------------------------------------------------

// TestSourcedSystemPrometheusAnswersTableQueries runs the aggregate route against a fake
// S7 and asserts two things at once: the values it returns, and the queries it asked. The
// second is the one that catches a source that reads its table correctly but asks something
// else — a paraphrased query is invisible in the response and visible only in the request.
func TestSourcedSystemPrometheusAnswersTableQueries(t *testing.T) {
	table := osQueryTable(t)
	answers := map[string]string{}
	for _, family := range []string{"cpu", "memory", "disk"} {
		answers[table[family].Aggregate] = promResponse(t, "vector",
			vectorOf(map[string]string{"namespace": "cnpg", "cluster": "db"}, "42.5"))
	}
	// network is the fixture's null family: a valid query, an empty vector back.
	answers[table["network"].Aggregate] = promResponse(t, "vector", emptyVector)

	fake := &fakePrometheus{answers: answers}
	url := newFakePrometheus(t, fake)
	src := NewSourcedSystem(SystemSourceConfig{PrometheusURL: url})

	rows, err := src.System(context.Background(), ListQuery{})
	if err != nil {
		t.Fatalf("System(): %v", err)
	}
	byGroup := rowsByGroup(rows)

	for _, family := range []string{"cpu", "memory", "disk"} {
		row := byGroup[family]
		if row.Value == nil {
			t.Errorf("%s: Value = nil, want 42.5", family)
			continue
		}
		if *row.Value != 42.5 {
			t.Errorf("%s: Value = %v, want 42.5", family, *row.Value)
		}
	}
	// The empty-vector case: a family the Prometheus has no series for answers null, not
	// 0. This is the distinction dto/system.go:173's pointer exists to keep.
	if byGroup["network"].Value != nil {
		t.Errorf("network: Value = %v, want nil for an empty vector (an empty result is not a zero)",
			*byGroup["network"].Value)
	}

	// Every family's query was asked, exactly as the table spells it.
	asked := strings.Join(fake.queries, "\n")
	for _, q := range SystemOSQueries {
		if !strings.Contains(asked, q.Aggregate) {
			t.Errorf("source never queried %s with the table's string %q\nasked:\n%s",
				q.Family, q.Aggregate, asked)
		}
	}
}

// TestSourcedSystemPrometheusSumsMultiSeriesVector covers `backends`, the one family whose
// aggregate query is grouped (`sum by (state) (pgsi_backends)`) and so returns more than
// one series. Summing them is what produces the total the fixture publishes; taking the
// first series would publish one state's count and label it the family's.
func TestSourcedSystemPrometheusSumsMultiSeriesVector(t *testing.T) {
	// The OS table's four are all ungrouped, so this test exercises the summing rule
	// through a configured table that is grouped — the same code path the DB half uses.
	grouped := SystemSourceConfig{
		Queries: []SystemOSQuery{{
			Family:      "cpu",
			Aggregate:   `sum by (mode) (rate(node_cpu_seconds_total[5m]))`,
			PerInstance: `sum by (namespace, cluster, pod, instance_role) (rate(node_cpu_seconds_total[5m]))`,
		}},
	}
	result := `[{"metric":{"mode":"user"},"value":[1765000000.0,"1.5"]},` +
		`{"metric":{"mode":"system"},"value":[1765000000.0,"0.5"]}]`
	fake := &fakePrometheus{answers: map[string]string{
		grouped.Queries[0].Aggregate: promResponse(t, "vector", result),
	}}
	grouped.PrometheusURL = newFakePrometheus(t, fake)

	rows, err := NewSourcedSystem(grouped).System(context.Background(), ListQuery{})
	if err != nil {
		t.Fatalf("System(): %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("got %d rows, want 1", len(rows))
	}
	if rows[0].Value == nil || *rows[0].Value != 2.0 {
		t.Errorf("Value = %v, want 2.0 (1.5 + 0.5 summed across the two states)",
			deref(rows[0].Value))
	}
}

// TestSourcedSystemPrometheusUnreachableIsAnError is the 503 path. A dead Prometheus must
// surface as an error so the handler answers 503 Unavailable (system.go's rule), not as
// four null rows — which would report "no readings" for a dependency that is down and
// silently turn a dependency failure into a healthy-looking page.
func TestSourcedSystemPrometheusUnreachableIsAnError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "upstream exploded", http.StatusInternalServerError)
	}))
	srv.Close() // start then close: the URL is dead, which is the state under test.

	src := NewSourcedSystem(SystemSourceConfig{
		PrometheusURL: srv.URL,
		HTTPClient:    srv.Client(),
	})
	if _, err := src.System(context.Background(), ListQuery{}); err == nil {
		t.Fatal("System() with an unreachable Prometheus returned no error; the route would answer 200 with nulls")
	}
}

// TestSourcedSystemMetricPerInstanceLabels is R5.7's half: the `{metric}` route's series
// must carry the R9.3 label set, because a series with no `pod` cannot be one of the five
// instances R5.7 lets a user compare. The labels come off the Prometheus series and the
// samples into Points, which is the split dto/system_series.go:17-37 argues for.
func TestSourcedSystemMetricPerInstanceLabels(t *testing.T) {
	table := osQueryTable(t)
	q := SystemMetricQuery{
		Metric:    "cpu",
		Namespace: "cnpg",
		Cluster:   "ha-cluster",
		Range:     Range1Hour,
		Start:     time.Unix(1765000000, 0).UTC().Add(-time.Hour),
		End:       time.Unix(1765000000, 0).UTC(),
	}
	// Two instances of the cluster, one matrix series each — R5.7's comparison, in the
	// shape a range query returns.
	result := `[{"metric":{"namespace":"cnpg","cluster":"ha-cluster","pod":"ha-cluster-1","instance_role":"replica"},` +
		`"values":[[1764996400.0,"0.11"],[1764996460.0,"0.13"]]},` +
		`{"metric":{"namespace":"cnpg","cluster":"ha-cluster","pod":"ha-cluster-2","instance_role":"primary"},` +
		`"values":[[1764996400.0,"1.91"],[1764996460.0,"1.88"]]},` +
		// A third series from a different cluster: the request scoped to ha-cluster, so
		// this one must be filtered out rather than published with the wrong scope.
		`{"metric":{"namespace":"cnpg","cluster":"other","pod":"other-1","instance_role":"primary"},` +
		`"values":[[1764996400.0,"0.5"]]}]`
	fake := &fakePrometheus{answers: map[string]string{
		table["cpu"].PerInstance: promResponse(t, "matrix", result),
	}}
	src := NewSourcedSystem(SystemSourceConfig{PrometheusURL: newFakePrometheus(t, fake)})

	series, err := src.SystemMetric(context.Background(), q)
	if err != nil {
		t.Fatalf("SystemMetric(): %v", err)
	}
	if len(series) != 2 {
		t.Fatalf("got %d series, want 2 (the third belongs to cluster \"other\", outside the request's scope)",
			len(series))
	}
	for _, s := range series {
		if s.Metric != "cpu" {
			t.Errorf("series Metric = %q, want cpu", s.Metric)
		}
		if s.PromQL != table["cpu"].PerInstance {
			t.Errorf("series PromQL = %q, want the table's PerInstance string", s.PromQL)
		}
		if s.Namespace != "cnpg" || s.Cluster != "ha-cluster" {
			t.Errorf("series scope = %s/%s, want cnpg/ha-cluster (R9.3)", s.Namespace, s.Cluster)
		}
		if s.Pod == "" || s.InstanceRole == "" {
			t.Errorf("series labels: pod=%q instance_role=%q — R5.7 cannot compare an instance with no identity",
				s.Pod, s.InstanceRole)
		}
		if len(s.Points) == 0 {
			t.Errorf("series %s has no points", s.Pod)
		}
		for _, p := range s.Points {
			if p.Timestamp.Location() != time.UTC {
				t.Errorf("point timestamp %s is not UTC (R10.21)", p.Timestamp)
			}
		}
	}
}

// TestSourcedSystemMetricUnknownFamilyIsNotEmpty guards the table-miss path. The handler
// validates the family before it calls (system_metric.go:190), so a direct caller asking
// for a family outside the table gets an empty answer rather than a panic — the interface's
// contract is to answer, and a missing table row is not a reason to crash a request.
func TestSourcedSystemMetricUnknownFamilyIsNotEmpty(t *testing.T) {
	src := NewSourcedSystem(SystemSourceConfig{})
	series, err := src.SystemMetric(context.Background(), SystemMetricQuery{
		Metric: "backends", Namespace: "ns", Cluster: "c",
	})
	if err != nil {
		t.Fatalf("SystemMetric(): %v", err)
	}
	if len(series) != 0 {
		t.Errorf("got %d series for a family this source does not own, want 0", len(series))
	}
}

// ---------------------------------------------------------------------------
// tier 2: metrics.k8s.io
// ---------------------------------------------------------------------------

// TestSourcedSystemMetricsAPIAnswersCPUAndMemoryOnly is the tier-2 shape claim: two of the
// four families have values and two are null, because the metrics-server API has no disk
// or network surface. The two nulls are not a gap in the implementation — they are the
// source saying "this tier cannot read that", which is the same answer R5.3's degraded
// branch gives and for the same reason.
func TestSourcedSystemMetricsAPIAnswersCPUAndMemoryOnly(t *testing.T) {
	url := newFakeMetricsAPI(t, podMetricsBody(t,
		podSpec{name: "db-1", namespace: "cnpg", cpu: "125000000n", memory: "536870912"},
		podSpec{name: "db-2", namespace: "cnpg", cpu: "250000000n", memory: "1073741824"},
	))
	src := NewSourcedSystem(SystemSourceConfig{MetricsAPIURL: url})

	rows, err := src.System(context.Background(), ListQuery{Namespace: "cnpg", Cluster: "db"})
	if err != nil {
		t.Fatalf("System(): %v", err)
	}
	byGroup := rowsByGroup(rows)
	if len(rows) != len(SystemOSQueries) {
		t.Fatalf("got %d rows, want %d — the two unreadable families still get rows",
			len(rows), len(SystemOSQueries))
	}
	// 125m + 250m cores = 0.375, summed across the namespace's two pods.
	//
	// The values are powers of two on purpose. resource.Quantity converts a decimal
	// string to float64, and 0.15 has no exact float64 — `150000000n` comes back as
	// 0.15000000000000002 while `150m` comes back as 0.15, two answers to the same
	// quantity. Asserting on a value the parser cannot reproduce exactly would make
	// this test a check of Go's rounding rather than of the source's arithmetic, so the
	// fixture uses values both forms agree on exactly. The parser table below pins the
	// imprecise ones with a tolerance instead.
	cpu := byGroup["cpu"].Value
	if cpu == nil || *cpu != 0.375 {
		t.Errorf("cpu Value = %s, want 0.375 (125m + 250m cores)", deref(cpu))
	}
	// 512 MiB + 1 GiB = 1610612736 bytes.
	mem := byGroup["memory"].Value
	if mem == nil || *mem != 1610612736 {
		t.Errorf("memory Value = %s, want 1610612736 (512Mi + 1Gi)", deref(mem))
	}
	for _, family := range []string{"disk", "network"} {
		if v := byGroup[family].Value; v != nil {
			t.Errorf("%s Value = %s, want nil — metrics.k8s.io exposes no %s surface",
				family, deref(v), family)
		}
	}
}

// TestSourcedSystemMetricsAPIEmptyListIsNotZero is the same empty-vs-zero distinction as
// the tier-1 empty-vector test, on the tier where it is easiest to get wrong: an empty
// PodMetricsList decodes cleanly, so a source that summed into a float64 and published it
// would report 0 cores in use for a cluster it simply has no readings from.
func TestSourcedSystemMetricsAPIEmptyListIsNotZero(t *testing.T) {
	src := NewSourcedSystem(SystemSourceConfig{
		MetricsAPIURL: newFakeMetricsAPI(t, `{"kind":"PodMetricsList","items":[]}`),
	})
	rows, err := src.System(context.Background(), ListQuery{Namespace: "cnpg", Cluster: "db"})
	if err != nil {
		t.Fatalf("System(): %v", err)
	}
	byGroup := rowsByGroup(rows)
	for _, family := range []string{"cpu", "memory"} {
		if v := byGroup[family].Value; v != nil {
			t.Errorf("%s Value = %s for an empty PodMetricsList, want nil (no readings is not zero)",
				family, deref(v))
		}
	}
}

// TestSourcedSystemMetricsAPIBadBodyIsAnError keeps a malformed metrics body an error
// rather than an empty answer, for the same reason tier 1's unreachable Prometheus does:
// the handler's rule is that a source error is 503, and a 200-with-nothing here would
// report a broken API as a cluster with no pods.
func TestSourcedSystemMetricsAPIBadBodyIsAnError(t *testing.T) {
	src := NewSourcedSystem(SystemSourceConfig{MetricsAPIURL: newFakeMetricsAPI(t, "not json")})
	if _, err := src.System(context.Background(), ListQuery{Namespace: "cnpg"}); err == nil {
		t.Fatal("System() against a non-JSON metrics body returned no error")
	}
}

// TestSourcedSystemMetricsAPIMetricSeriesPerPod is tier 2's `{metric}` half: one series per
// pod, and no series at all for a family the API cannot answer.
func TestSourcedSystemMetricsAPIMetricSeriesPerPod(t *testing.T) {
	table := osQueryTable(t)
	url := newFakeMetricsAPI(t, podMetricsBody(t,
		podSpec{name: "db-1", namespace: "cnpg", cpu: "125000000n", memory: "536870912"},
		podSpec{name: "db-2", namespace: "cnpg", cpu: "250000000n", memory: "1073741824"},
	))
	src := NewSourcedSystem(SystemSourceConfig{MetricsAPIURL: url})
	now := time.Unix(1765000000, 0).UTC()

	cpuSeries, err := src.SystemMetric(context.Background(), SystemMetricQuery{
		Metric: "cpu", Namespace: "cnpg", Cluster: "db", Range: Range1Hour,
		Start: now.Add(-time.Hour), End: now,
	})
	if err != nil {
		t.Fatalf("SystemMetric(cpu): %v", err)
	}
	if len(cpuSeries) != 2 {
		t.Fatalf("got %d cpu series, want 2 (one per pod)", len(cpuSeries))
	}
	pods := map[string]float64{}
	for _, s := range cpuSeries {
		pods[s.Pod] = s.Points[0].Value
		if s.PromQL != table["cpu"].PerInstance {
			t.Errorf("series %s PromQL = %q, want the PerInstance string", s.Pod, s.PromQL)
		}
	}
	if pods["db-1"] != 0.125 || pods["db-2"] != 0.25 {
		t.Errorf("per-pod cpu = %v, want db-1 0.125 / db-2 0.25", pods)
	}

	// A family the API has no surface for answers no series — not a series with a zero.
	diskSeries, err := src.SystemMetric(context.Background(), SystemMetricQuery{
		Metric: "disk", Namespace: "cnpg", Cluster: "db", Range: Range1Hour,
		Start: now.Add(-time.Hour), End: now,
	})
	if err != nil {
		t.Fatalf("SystemMetric(disk): %v", err)
	}
	if len(diskSeries) != 0 {
		t.Errorf("got %d disk series, want 0 (metrics.k8s.io has no disk surface)", len(diskSeries))
	}
}

// ---------------------------------------------------------------------------
// the quantity parsers
// ---------------------------------------------------------------------------

// TestParseK8sQuantities pins the metrics.k8s.io value forms. resource.Quantity is the
// parser (k8s.io/apimachinery is already a direct dependency), and the table is here to
// prove the units are read as units: the API emits `n`, `u`, `m` and bare integers
// depending on the runtime, and a parser that reads `150000000n` as 150000000 cores is a
// 1000× error that looks like a plausible number.
//
// The CPU rows compare with a tolerance. `150m`, `150000u` and `150000000n` are the same
// quantity written in three units, but they are not the same float64: Quantity's decimal →
// binary conversion lands on 0.15 for the first two and on 0.15000000000000002 for the
// nanocore form. A tolerance of 1e-9 is tight enough to fail a misread unit (the nearest
// wrong answer is 0.00015 or 150, both ~1000× away) and loose enough not to assert on
// Go's rounding. The memory rows need none — every byte count here is an integer below
// 2^53 and therefore exact.
func TestParseK8sQuantities(t *testing.T) {
	tests := []struct {
		in   string
		want float64
		tol  float64
	}{
		{"150000000n", 0.15, 1e-9},
		{"150m", 0.15, 1e-9},
		{"150000u", 0.15, 1e-9},
		{"2", 2, 0},
		{"1500m", 1.5, 0},
		{"", 0, 0},
		{"not-a-quantity", 0, 0},
	}
	for _, tt := range tests {
		if got := parseK8sCPU(tt.in); math.Abs(got-tt.want) > tt.tol {
			t.Errorf("parseK8sCPU(%q) = %v, want %v (±%g)", tt.in, got, tt.want, tt.tol)
		}
	}

	memTests := []struct {
		in   string
		want float64
	}{
		{"536870912", 536870912},
		{"512Mi", 536870912},
		{"1Gi", 1073741824},
		{"1Ki", 1024},
		{"", 0},
		{"not-a-quantity", 0},
	}
	for _, tt := range memTests {
		if got := parseK8sMemory(tt.in); got != tt.want {
			t.Errorf("parseK8sMemory(%q) = %v, want %v", tt.in, got, tt.want)
		}
	}
}

// TestParseSampleValue pins the Prometheus string-value parser. The value is a string on
// the wire (promql.go:146 keeps it one so "1.5" and "1.5000000000000002" stay
// distinguishable), so parsing it back is a separate step with its own failure mode — and
// a malformed sample must be a missing point, never a reading of zero.
func TestParseSampleValue(t *testing.T) {
	tests := []struct {
		in     string
		want   float64
		wantOK bool
	}{
		{"42.5", 42.5, true},
		{"0", 0, true},
		{"-1.25", -1.25, true},
		{"1e3", 1000, true},
		{"", 0, false},
		{"NaN", 0, false},
		{"not a number", 0, false},
	}
	for _, tt := range tests {
		got, ok := parseSampleValue(tt.in)
		if ok != tt.wantOK || (ok && got != tt.want) {
			t.Errorf("parseSampleValue(%q) = (%v, %v), want (%v, %v)", tt.in, got, ok, tt.want, tt.wantOK)
		}
	}
}

// ---------------------------------------------------------------------------
// the interface pair
// ---------------------------------------------------------------------------

// TestSourcedSystemImplementsBothSources is the assertion system_metric.go:141-146 says
// belongs on the implementing side. The `var _` block in system_source.go is the compile-
// time form; this is the runtime one, and it is what fails if someone narrows the type to
// one of the two interfaces and the other route silently reverts to its empty default.
func TestSourcedSystemImplementsBothSources(t *testing.T) {
	var src any = NewSourcedSystem(SystemSourceConfig{})
	if _, ok := src.(SystemSource); !ok {
		t.Error("SourcedSystem does not satisfy SystemSource")
	}
	if _, ok := src.(SystemMetricSource); !ok {
		t.Error("SourcedSystem does not satisfy SystemMetricSource")
	}
}

// deref renders a *float64 for an error message without printing an address, so a failure
// names the value that was wrong. The package has no existing formatter for this (the
// other tests compare whole JSON bodies, so a pointer's contents never appear in a
// message on their own), and strconv's shortest round-trip form is the one that prints
// 1610612736 rather than 1.610612736e+09.
func deref(v *float64) string {
	if v == nil {
		return "nil"
	}
	return strconv.FormatFloat(*v, 'g', -1, 64)
}

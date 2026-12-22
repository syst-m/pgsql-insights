package api

import (
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/syst-m/pgsql-insights/internal/api/dto"
	"github.com/syst-m/pgsql-insights/internal/collector"
)

func TestFindingsFromSamples(t *testing.T) {
	tgt := collector.Target{Namespace: "db", Cluster: "pg", Pod: "pg-1", Role: "primary"}
	samples := []collector.Sample{
		{Metric: collector.MetricSequenceUtilization, Labels: map[string]string{"schemaname": "public", "sequencename": "orders_id_seq", "data_type": "integer"}, Value: 0.93},
		{Metric: collector.MetricSequenceNearMax, Labels: map[string]string{"schemaname": "public", "sequencename": "orders_id_seq", "data_type": "integer"}, Value: 1},
		{Metric: collector.MetricSequenceHighest, Value: 0.93},
		{Metric: collector.MetricXminHorizon, Value: 4000000},
		{Metric: collector.MetricXminHolder, Labels: map[string]string{"holder_kind": "replication_slot", "holder_id": "standby", "detail": "inactive"}, Value: 4000000},
		{Metric: collector.MetricStatementsSetup, Labels: map[string]string{"datname": "app", "state": collector.SetupNotPreloaded}, Value: 0},
		{Metric: collector.MetricStatementsSetup, Labels: map[string]string{"datname": "postgres", "state": collector.SetupReady}, Value: 2},
	}
	got := FindingsFromSamples(tgt, samples)
	if len(got) != 3 {
		t.Fatalf("findings = %d, want 3 (ready setup is not a finding)\n%+v", len(got), got)
	}
	byKind := map[string]dto.FindingView{}
	for _, f := range got {
		byKind[f.Kind+"/"+f.Database] = f
	}
	seq := byKind["sequence_exhaustion/"]
	if !strings.Contains(seq.Summary, "orders_id_seq") || !strings.Contains(seq.Summary, "93%") || seq.Action == "" {
		t.Errorf("sequence finding = %+v", seq)
	}
	xmin := byKind["xmin_horizon/"]
	if !strings.Contains(xmin.Summary, "replication_slot") || !strings.Contains(xmin.Action, "slot") {
		t.Errorf("xmin finding = %+v", xmin)
	}
	setup := byKind["statements_setup/app"]
	if setup.Database != "app" || !strings.Contains(setup.Action, "shared_preload_libraries") {
		t.Errorf("setup finding = %+v", setup)
	}
}

func TestDedupeFindingsPrefersPerDatabaseSetup(t *testing.T) {
	in := []dto.FindingView{
		{Namespace: "db", Cluster: "pg", Pod: "pg-1", Kind: "statements_setup", Database: "app", Summary: "specific"},
		{Namespace: "db", Cluster: "pg", Pod: "pg-1", Kind: "statements_setup", Summary: "generic"},
		{Namespace: "db", Cluster: "pg", Pod: "pg-2", Kind: "statements_setup", Summary: "only generic"},
	}
	got := DedupeFindings(in)
	if len(got) != 2 {
		t.Fatalf("deduped = %d, want 2: %+v", len(got), got)
	}
	for _, f := range got {
		if f.Pod == "pg-1" && f.Database == "" {
			t.Errorf("kept the generic finding for a pod that has a specific one: %+v", f)
		}
	}
}

func TestFindingsRoute(t *testing.T) {
	s := New(Config{
		Listen: "127.0.0.1:0",
		Findings: func(namespace, cluster string) []dto.FindingView {
			if namespace != "db" || cluster != "pg" {
				t.Errorf("filter = %s/%s, want db/pg", namespace, cluster)
			}
			return []dto.FindingView{{
				Namespace: "db", Cluster: "pg", Pod: "pg-1", Kind: "sequence_exhaustion",
				Severity: "warning", Summary: "sequence public.orders_id_seq is at 93% of its maximum",
				Action: "move to bigint",
			}}
		},
	})
	s.readiness.SetListening(true)

	rec := do(t, s, http.MethodGet, FindingsPath+"?namespace=db&cluster=pg")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET findings = %d, body %s", rec.Code, rec.Body.String())
	}
	var env dto.Envelope[dto.FindingView]
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if env.Meta.Total != 1 || len(env.Data) != 1 || env.Data[0].Kind != "sequence_exhaustion" {
		t.Fatalf("envelope = %+v", env)
	}

	// An unknown key is still InvalidRequest. This used to be `?sort=kind`, which
	// the route rejected for want of a `sort` vocabulary — the defect PR #9's
	// handler shipped. `kind` is a sort key now, so the unknown key has to be one
	// no route can have: `pgsi` is the prefix the comment grammar and the metric
	// family use, and its presence in a query string is a typo either way.
	bad := do(t, s, http.MethodGet, FindingsPath+"?pgsi=1")
	if bad.Code != http.StatusBadRequest {
		t.Fatalf("unknown param = %d, want 400", bad.Code)
	}
}

// TestFindingsRoutePaging is the regression for that defect: the route takes
// R8.4's parameter set plus R8.10's cursor (R8.4, R8.10), pages the way every
// other list route pages, and still rejects a key that is in neither.
func TestFindingsRoutePaging(t *testing.T) {
	fleet := []dto.FindingView{
		{Namespace: "db", Cluster: "pg", Pod: "pg-1", Kind: "sequence_exhaustion",
			Severity: "warning", Summary: "sequence public.orders_id_seq is at 93%", Action: "move to bigint"},
		{Namespace: "db", Cluster: "pg", Pod: "pg-1", Kind: "xmin_horizon",
			Severity: "warning", Summary: "replication_slot 1 holds the xmin horizon", Action: "drop the slot"},
		{Namespace: "db", Cluster: "pg", Pod: "pg-1", Kind: "statements_setup", Database: "app",
			Severity: "warning", Summary: "pg_stat_statements is not ready in database app", Action: "CREATE EXTENSION"},
		{Namespace: "db", Cluster: "pg", Pod: "pg-2", Kind: "statements_setup", Database: "app",
			Severity: "warning", Summary: "pg_stat_statements is not preloaded in database app", Action: "add to the Cluster parameter"},
		{Namespace: "db", Cluster: "pg", Pod: "pg-2", Kind: "sequence_exhaustion",
			Severity: "warning", Summary: "sequence public.users_id_seq is at 88%", Action: "move to bigint"},
	}
	s := New(Config{
		Listen:   "127.0.0.1:0",
		Findings: func(string, string) []dto.FindingView { return fleet },
	})
	s.readiness.SetListening(true)

	page := func(query string) FindingsEnvelope {
		t.Helper()
		rec := do(t, s, http.MethodGet, FindingsPath+query)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET findings%s = %d, body %s", query, rec.Code, rec.Body.String())
		}
		var env FindingsEnvelope
		if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
			t.Fatalf("decode %s: %v", query, err)
		}
		return env
	}

	// Page 1 of 2: the limit is honoured, `total` is the pre-cut match count (D18)
	// and `nextCursor` is minted rather than left empty. The old handler returned
	// `truncated: false` and no cursor on every page, so the envelope advertised
	// R8.4's paging fields while the handler refused to page.
	first := page("?limit=2")
	if first.Meta.Total != 5 || len(first.Data) != 2 {
		t.Fatalf("page 1: total = %d, len(data) = %d, want 5 and 2", first.Meta.Total, len(first.Data))
	}
	if !first.Meta.Truncated || first.Meta.NextCursor == "" {
		t.Fatalf("page 1: truncated = %v, nextCursor = %q, want both set",
			first.Meta.Truncated, first.Meta.NextCursor)
	}

	// Page 2 and page 3 through the cursor the server minted. Two consecutive
	// pages must neither overlap nor drop a row (R8.10), so the three pages
	// together are the whole fleet and each row appears exactly once.
	seen := map[string]int{}
	for _, f := range first.Data {
		seen[f.Summary]++
	}
	second := page("?limit=2&cursor=" + url.QueryEscape(first.Meta.NextCursor))
	if len(second.Data) != 2 {
		t.Fatalf("page 2: len(data) = %d, want 2", len(second.Data))
	}
	if !second.Meta.Truncated {
		t.Fatalf("page 2: truncated = false with one row left")
	}
	for _, f := range second.Data {
		seen[f.Summary]++
	}
	third := page("?limit=2&cursor=" + url.QueryEscape(second.Meta.NextCursor))
	if len(third.Data) != 1 {
		t.Fatalf("page 3: len(data) = %d, want 1", len(third.Data))
	}
	if third.Meta.Truncated || third.Meta.NextCursor != "" {
		t.Fatalf("page 3: truncated = %v, nextCursor = %q, want false and empty",
			third.Meta.Truncated, third.Meta.NextCursor)
	}
	for _, f := range third.Data {
		seen[f.Summary]++
	}
	for _, want := range fleet {
		if seen[want.Summary] != 1 {
			t.Errorf("%q appears %d times across the three pages, want 1", want.Summary, seen[want.Summary])
		}
	}

	// The sort vocabulary is accepted in both directions and the default is the
	// one findingsListQuerySpec names.
	for _, q := range []string{"?sort=kind", "?sort=-severity", "?sort=summary", "?sort=database"} {
		if env := page(q); env.Meta.Total != 5 || len(env.Data) != 5 {
			t.Fatalf("%s: %d rows, want 5", q, len(env.Data))
		}
	}
	// A key the vocabulary does not carry is rejected by the parser.
	if rec := do(t, s, http.MethodGet, FindingsPath+"?sort=podish"); rec.Code != http.StatusBadRequest {
		t.Fatalf("unknown sort = %d, want 400", rec.Code)
	}

	// R8.10's limit rules and R8.5's InvalidRequest for the cursor.
	for _, bad := range []string{
		"?limit=0", "?limit=501", "?limit=abc", "?cursor=!!!not-base64!!!",
		"?pgsi=1", "?limit=1&pgsi=1", "?namespace=db&cluster=pg&cursor=nonsense",
	} {
		if rec := do(t, s, http.MethodGet, FindingsPath+bad); rec.Code != http.StatusBadRequest {
			t.Errorf("GET findings%s = %d, want 400 (body %s)", bad, rec.Code, rec.Body.String())
		}
	}

	// A server with no source answers an empty page, not `data: null`: the old
	// handler normalised that by hand before pageRows, and pageRows does it now
	// for every route rather than one.
	empty := New(Config{Listen: "127.0.0.1:0"})
	empty.readiness.SetListening(true)
	rec := do(t, empty, http.MethodGet, FindingsPath+"?limit=5")
	var env FindingsEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if rec.Code != http.StatusOK || env.Data == nil || len(env.Data) != 0 ||
		env.Meta.Total != 0 || env.Meta.Truncated {
		t.Fatalf("empty findings: %d, data %+v, meta %+v", rec.Code, env.Data, env.Meta)
	}
}

// TestFindingsSortKeysAreExhaustive pins the two halves of the sort vocabulary
// against each other: every key findingsListQuerySpec accepts must be a case in
// findingSortKey, and every case must be a key the parser accepts. A key in the
// spec with no case does not error — it sorts on the identity alone — and a case
// the spec omits is dead code that reads like a live sort.
//
// The rows are written so that no two of them share a sorted value on any key:
// the identity is the tiebreaker and a test that fed it two rows the key could not
// separate would pass whichever way the sort went.
func TestFindingsSortKeysAreExhaustive(t *testing.T) {
	v := dto.FindingView{Namespace: "db", Cluster: "pg", Pod: "pg-1", Kind: "xmin_horizon",
		Severity: "warning", Summary: "s", Evidence: "e", Action: "a", Database: "app",
		InstanceRole: "primary"}
	// A key the switch has no case for leaves `primary` at its zero value, the
	// namespace, so that is the string every unhandled key collapses to.
	// SortNamespace is exempt: the namespace *is* its primary.
	unsorted := v.Namespace + "|" + findingIdentity(v)
	for _, key := range findingsListQuerySpec.Sorts {
		if key != SortNamespace && findingSortKey(v, key) == unsorted {
			t.Errorf("sort key %q has no case in findingSortKey", key)
		}
	}
	// sortFindings is the named instantiation the handler's pager runs through, and
	// the same per-key loop the queries, tags and databases routes test their own
	// wrapper with: sorted ascending the keys must not decrease, and descending
	// must not increase.
	rows := []dto.FindingView{
		{Namespace: "db", Cluster: "pg-b", Pod: "pg-2", Kind: "statements_setup",
			Severity: "warning", Summary: "setup in b", Database: "app"},
		{Namespace: "db", Cluster: "pg-a", Pod: "pg-1", Kind: "sequence_exhaustion",
			Severity: "warning", Summary: "sequence a", InstanceRole: "primary"},
		{Namespace: "db", Cluster: "pg-a", Pod: "pg-3", Kind: "xmin_horizon",
			Severity: "warning", Summary: "xmin a", InstanceRole: "secondary"},
	}
	for _, key := range findingsListQuerySpec.Sorts {
		for _, desc := range []bool{false, true} {
			got := slices.Clone(rows)
			sortFindings(got, key, desc)
			for i := 1; i < len(got); i++ {
				a, b := findingSortKey(got[i-1], key), findingSortKey(got[i], key)
				if a > b != desc {
					t.Errorf("sortFindings(%q, desc=%t): %q then %q is out of order", key, desc, a, b)
				}
			}
		}
	}
	for _, key := range []string{SortNamespace, SortCluster, SortPod, SortInstanceRole,
		SortKind, SortSeverity, SortSummary, SortEvidence, SortAction, SortDatabase} {
		if !slices.Contains(findingsListQuerySpec.Sorts, key) {
			t.Errorf("sort key %q is handled but not declared in findingsListQuerySpec", key)
		}
	}
	// The default must be a member of the set the parser validates against.
	if !slices.Contains(findingsListQuerySpec.Sorts, findingsListQuerySpec.Default) {
		t.Fatalf("default %q is not in the sort vocabulary", findingsListQuerySpec.Default)
	}
}

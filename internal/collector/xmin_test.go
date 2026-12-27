package collector

import (
	"context"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/syst-m/pgsql-insights/internal/collector/pgversion"
)

func TestXminDescriptorAndSQL(t *testing.T) {
	c := NewXminCollector(nil, SQLConfig{})
	d := c.Descriptor()
	if d.Name != CollectorXmin || d.Scope != ScopePrimary || d.Interval != XminInterval {
		t.Errorf("descriptor = %+v, want xmin / ScopePrimary / %s", d, XminInterval)
	}
	if err := d.Validate(); err != nil {
		t.Errorf("Validate: %v", err)
	}
	q := xminQuery(ApplicationName)
	if err := ValidateProjection(Projection{Query: q, Columns: xminColumns, Schema: pgversion.SchemaCatalog}); err != nil {
		t.Errorf("xmin SQL: %v", err)
	}
	if !strings.Contains(q, "IS DISTINCT FROM 'pgsi-collector'") {
		t.Errorf("query does not exclude our own sessions:\n%s", q)
	}
	for _, frag := range []string{
		"pg_catalog.pg_stat_activity",
		"pg_catalog.pg_prepared_xacts",
		"pg_catalog.pg_replication_slots",
		"pg_catalog.pg_stat_replication",
		"hot_standby_feedback",
		// The walsender ident has to survive an unset application_name: the
		// column is the connecting client's name and is NULL on the topology
		// that produces this holder class (a CNPG replica sets no name), and
		// xminSamples skips a row whose ident is empty.
		"COALESCE(NULLIF(r.application_name, ''), 'walsender:' || r.pid::text)",
	} {
		if !strings.Contains(q, frag) {
			t.Errorf("query missing %s", frag)
		}
	}
}

// TestXminWalsenderIdentWithoutApplicationName is the R5.12 holder class the
// previous SQL dropped: a pg_stat_replication row whose application_name is
// NULL produced ident "", which xminSamples skips, so a standby whose client
// sets no application_name contributed no hot_standby_feedback series at all
// while the same standby with a name did.
func TestXminWalsenderIdentWithoutApplicationName(t *testing.T) {
	rows := []Row{
		{"kind": "hot_standby_feedback", "ident": "walsender:7788", "detail": "10.0.0.9", "age_xmin": "2000000", SourceNowColumn: fixedSourceNow},
		{"kind": "hot_standby_feedback", "ident": "pg-2", "detail": "10.0.0.8", "age_xmin": "1500000", SourceNowColumn: fixedSourceNow},
		// The empty ident is still skipped: it is the row the old COALESCE
		// produced, and it stays skipped so a fixture cannot silently regress.
		{"kind": "backend", "ident": "", "detail": "active app", "age_xmin": "9000000", SourceNowColumn: fixedSourceNow},
	}
	samples := xminSamples(rows, fixedClock, XminWarnAge)
	holders := map[string]float64{}
	var horizon float64
	for _, s := range samples {
		if s.Metric == MetricXminHorizon {
			horizon = s.Value
			continue
		}
		holders[s.Labels["holder_kind"]+"/"+s.Labels["holder_id"]] = s.Value
	}
	if holders["hot_standby_feedback/walsender:7788"] != 2000000 {
		t.Errorf("unnamed walsender holder = %v, want 2000000: %v", holders["hot_standby_feedback/walsender:7788"], holders)
	}
	if len(holders) != 2 {
		t.Errorf("holder count = %d, want 2 (empty ident skipped): %v", len(holders), holders)
	}
	// The skipped row's age must not reach the horizon either — the skip happens
	// before the horizon is computed, so 9 000 000 is not the answer.
	if horizon != 2000000 {
		t.Errorf("horizon = %v, want 2000000", horizon)
	}
}

// TestXminDetailTruncationIsUTF8Safe covers R9.3's label contract: a detail
// value cut at a byte offset can end mid-rune, and a Prometheus label value
// that is not valid UTF-8 is a series the scraper rejects.
func TestXminDetailTruncationIsUTF8Safe(t *testing.T) {
	// 79 ASCII bytes, then a 3-byte rune whose second byte sits at offset 80 —
	// exactly where `detail[:80]` used to cut.
	long := strings.Repeat("a", 79) + "é" + strings.Repeat("b", 40)
	if !utf8.ValidString(truncateLabel(long, xminDetailCap)) {
		t.Errorf("truncateLabel produced invalid UTF-8: %q", truncateLabel(long, xminDetailCap))
	}
	if got := truncateLabel(long, xminDetailCap); len(got) != 79 {
		t.Errorf("truncated length = %d, want 79 (the cut moves back to the rune start)", len(got))
	}
	short := strings.Repeat("é", 10)
	if got := truncateLabel(short, 5); len(got) != 4 {
		t.Errorf("truncateLabel(short, 5) = %q, want the first two runes (6 bytes, cut moves 5 -> 4)", got)
	}
	if got := truncateLabel(short, 6); len(got) != 6 {
		t.Errorf("truncateLabel(short, 6) = %q, want the first two runes", got)
	}
	if got := truncateLabel("abc", 80); got != "abc" {
		t.Errorf("truncateLabel(\"abc\", 80) = %q, want \"abc\"", got)
	}
}

func TestXminCollectHolders(t *testing.T) {
	q := xminQuery(ApplicationName)
	tx := &fakeTx{rows: map[string][]Row{
		q: {
			{"kind": "backend", "ident": "42", "detail": "idle in transaction app", "age_xmin": "2500000", SourceNowColumn: fixedSourceNow},
			{"kind": "prepared", "ident": "gid1", "detail": "appdb app", "age_xmin": "100", SourceNowColumn: fixedSourceNow},
			{"kind": "replication_slot", "ident": "standby catalog_xmin", "detail": "inactive", "age_xmin": "4000000", SourceNowColumn: fixedSourceNow},
			{"kind": "hot_standby_feedback", "ident": "pg-2", "detail": "10.0.0.8", "age_xmin": "1500000", SourceNowColumn: fixedSourceNow},
		},
	}}
	op := &fakeOpener{tx: tx}
	res, err := NewXminCollector(op, SQLConfig{Now: func() time.Time { return fixedClock }}).Collect(context.Background(), Target{
		Namespace: "db", Cluster: "pg", Pod: "pg-1", Role: "primary", Source: SourceSQL, PGMajor: 16,
	})
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}
	if res.RoundTrips != 1 || tx.commits != 1 || tx.rollbacks != 0 {
		t.Errorf("trips/commit/rollback = %d/%d/%d, want 1/1/0", res.RoundTrips, tx.commits, tx.rollbacks)
	}
	var horizon float64
	holders := map[string]float64{}
	for _, s := range res.Samples {
		switch s.Metric {
		case MetricXminHorizon:
			horizon = s.Value
		case MetricXminHolder:
			holders[s.Labels["holder_kind"]+"/"+s.Labels["holder_id"]] = s.Value
		default:
			t.Errorf("unexpected metric %s", s.Metric)
		}
	}
	if horizon != 4000000 {
		t.Errorf("horizon = %v, want 4000000 (the inactive slot)", horizon)
	}
	if _, ok := holders["prepared/gid1"]; ok {
		t.Errorf("exported a holder under the threshold: %v", holders)
	}
	if holders["replication_slot/standby catalog_xmin"] != 4000000 {
		t.Errorf("slot holder = %v, want 4000000", holders)
	}
	if holders["backend/42"] != 2500000 || holders["hot_standby_feedback/pg-2"] != 1500000 {
		t.Errorf("holders = %v", holders)
	}
	if len(holders) != 3 {
		t.Errorf("holder count = %d, want 3 (prepared is under threshold): %v", len(holders), holders)
	}
}

func TestXminQueryErrorRollsBack(t *testing.T) {
	q := xminQuery(ApplicationName)
	tx := &fakeTx{failOn: q}
	_, err := NewXminCollector(&fakeOpener{tx: tx}, SQLConfig{}).Collect(context.Background(), Target{PGMajor: 16})
	if err == nil {
		t.Fatal("want query error")
	}
	if tx.rollbacks != 1 {
		t.Errorf("rollbacks = %d, want 1", tx.rollbacks)
	}
}

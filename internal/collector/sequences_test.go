package collector

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/syst-m/pgsql-insights/internal/collector/pgversion"
)

func TestSequencesDescriptor(t *testing.T) {
	d := NewSequencesCollector(nil, SQLConfig{}).Descriptor()
	if d.Name != CollectorSequences {
		t.Errorf("Name = %q, want %q", d.Name, CollectorSequences)
	}
	if d.Interval != SequencesInterval {
		t.Errorf("Interval = %s, want %s", d.Interval, SequencesInterval)
	}
	if d.Source != SourceSQL {
		t.Errorf("Source = %s, want S2", d.Source)
	}
	if d.Scope != ScopePrimary {
		t.Errorf("Scope = %d, want ScopePrimary (a sequence's last_value is replicated)", d.Scope)
	}
	if err := d.Validate(); err != nil {
		t.Errorf("Validate: %v", err)
	}
	if !d.Applies(16) || d.Applies(12) {
		t.Errorf("Applies(16)=%v Applies(12)=%v, want true, false", d.Applies(16), d.Applies(12))
	}
	if err := ValidateProjection(Projection{Query: sequenceQuery, Columns: sequenceColumns, Schema: pgversion.SchemaCatalog}); err != nil {
		t.Errorf("sequence SQL is not a valid projection: %v", err)
	}
	for _, fn := range []string{"pg_catalog.format_type", "pg_catalog.pg_sequence_last_value", "pg_catalog.now", "s.seqcycle"} {
		if !strings.Contains(sequenceQuery, fn) {
			t.Errorf("sequence SQL does not schema-qualify %s", fn)
		}
	}
}

func TestSequencesCollectNearInt4(t *testing.T) {
	tx := &fakeTx{rows: map[string][]Row{
		sequenceQuery: {
			{
				"schemaname": "public", "sequencename": "orders_id_seq", "data_type": "integer",
				"last_value": "2000000000", "max_value": "2147483647", "utilization": "0.931",
				SourceNowColumn: fixedSourceNow,
			},
			{
				"schemaname": "public", "sequencename": "fresh_id_seq", "data_type": "bigint",
				"last_value": "10", "max_value": "9223372036854775807", "utilization": "0.000",
				SourceNowColumn: fixedSourceNow,
			},
			{
				"schemaname": "app", "sequencename": "unused_seq", "data_type": "integer",
				"last_value": "", "max_value": "2147483647", "utilization": "",
				SourceNowColumn: fixedSourceNow,
			},
		},
	}}
	op := &fakeOpener{tx: tx}
	c := NewSequencesCollector(op, SQLConfig{Now: func() time.Time { return fixedClock }})
	res, err := c.Collect(context.Background(), Target{
		Namespace: "db", Cluster: "pg", Pod: "pg-1", Role: "primary", Source: SourceSQL, PGMajor: 16,
	})
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}
	if res.RoundTrips != 1 {
		t.Errorf("RoundTrips = %d, want 1", res.RoundTrips)
	}
	if op.calls != 1 || tx.commits != 1 || tx.rollbacks != 0 {
		t.Errorf("begin/commit/rollback = %d/%d/%d, want 1/1/0", op.calls, tx.commits, tx.rollbacks)
	}
	if len(op.cfgs) != 1 || op.cfgs[0].StatementTimeout != DefaultStatementTimeout {
		t.Errorf("statement_timeout = %v, want %s", op.cfgs, DefaultStatementTimeout)
	}

	var near, highest int
	for _, s := range res.Samples {
		switch s.Metric {
		case MetricSequenceNearMax:
			near++
			if s.Value != 1 || s.Labels["sequencename"] != "orders_id_seq" || s.Labels["data_type"] != "integer" {
				t.Errorf("near sample = %+v, want orders_id_seq integer = 1", s)
			}
			if _, ok := s.Labels["namespace"]; ok {
				t.Errorf("collector set identity labels; those are the scheduler's")
			}
		case MetricSequenceHighest:
			highest++
			if s.Value != 0.931 {
				t.Errorf("highest = %v, want 0.931", s.Value)
			}
		case MetricSequenceUtilization:
			if s.Labels["sequencename"] == "fresh_id_seq" {
				t.Errorf("exported a sequence under the threshold")
			}
		}
	}
	if near != 1 || highest != 1 {
		t.Errorf("near=%d highest=%d, want 1 and 1\n%v", near, highest, res.Samples)
	}
}

// TestSequencesCyclingSequenceIsNotNearMax is R5.11's defect class: a cycling
// int4 sequence at 93% of seqmax does not exhaust — nextval wraps back to seqmin
// and keeps handing out values — so the finding the metric attaches to
// ("Move the sequence to bigint before nextval fails at the type maximum") is
// advice for a sequence that will not fail. The utilisation and last_value series
// are kept; sequence_near_max is suppressed, which is what removes the finding.
func TestSequencesCyclingSequenceIsNotNearMax(t *testing.T) {
	rows := []Row{
		{
			"schemaname": "public", "sequencename": "cycle_int4_seq", "data_type": "integer",
			"last_value": "2000000000", "max_value": "2147483647", "seqcycle": "t", "utilization": "0.931",
			SourceNowColumn: fixedSourceNow,
		},
		{
			"schemaname": "public", "sequencename": "plain_int4_seq", "data_type": "integer",
			"last_value": "2000000000", "max_value": "2147483647", "seqcycle": "f", "utilization": "0.931",
			SourceNowColumn: fixedSourceNow,
		},
	}
	samples := sequenceSamples(rows, fixedClock)
	var near []string
	var util, highest int
	for _, s := range samples {
		switch s.Metric {
		case MetricSequenceNearMax:
			near = append(near, s.Labels["sequencename"])
		case MetricSequenceUtilization:
			util++
		case MetricSequenceHighest:
			highest++
		}
	}
	if len(near) != 1 || near[0] != "plain_int4_seq" {
		t.Errorf("sequence_near_max series = %v, want [plain_int4_seq] (the cycling one is suppressed)", near)
	}
	if util != 2 || highest != 1 {
		t.Errorf("utilization=%d highest=%d, want 2 and 1: %v", util, highest, samples)
	}
}

// TestSequencesEmptyRoundEmitsNothing covers the other half of R5.11's export
// contract: zero rows and "one sequence at 0%" both produce
// sequence_highest_utilization = 0, and only the second is a reading. The sample
// is skipped when the round parsed nothing.
func TestSequencesEmptyRoundEmitsNothing(t *testing.T) {
	if samples := sequenceSamples(nil, fixedClock); len(samples) != 0 {
		t.Errorf("samples from zero rows = %v, want none", samples)
	}
	// A row whose utilization is NULL (a sequence nextval has never been called)
	// parses to nothing either, and must not resurrect the 0.
	neverUsed := []Row{{
		"schemaname": "app", "sequencename": "unused_seq", "data_type": "integer",
		"last_value": "", "max_value": "2147483647", "seqcycle": "f", "utilization": "",
		SourceNowColumn: fixedSourceNow,
	}}
	if samples := sequenceSamples(neverUsed, fixedClock); len(samples) != 0 {
		t.Errorf("samples from one never-called sequence = %v, want none", samples)
	}
	// One sequence at exactly 0% is a reading and does produce the gauge.
	zero := []Row{{
		"schemaname": "app", "sequencename": "zero_seq", "data_type": "integer",
		"last_value": "0", "max_value": "2147483647", "seqcycle": "f", "utilization": "0",
		SourceNowColumn: fixedSourceNow,
	}}
	// R5.11's ruling fixes the export set as the near set, so a 0% sequence
	// contributes the summary only — its own utilization series is not exported.
	samples := sequenceSamples(zero, fixedClock)
	if len(samples) != 1 || samples[0].Metric != MetricSequenceHighest {
		t.Fatalf("samples from a 0%% sequence = %v, want one sequence_highest_utilization", samples)
	}
	if samples[0].Value != 0 {
		t.Errorf("highest = %v, want 0", samples[0].Value)
	}
	if !samples[0].SourceTime.Equal(mustSourceTime(t)) {
		t.Errorf("SourceTime = %v, want %v", samples[0].SourceTime, mustSourceTime(t))
	}
}

func mustSourceTime(t *testing.T) time.Time {
	t.Helper()
	ts, ok := parseTimestamp(fixedSourceNow)
	if !ok {
		t.Fatalf("parseTimestamp(%q) failed", fixedSourceNow)
	}
	return ts
}

func TestSequencesQueryErrorRollsBack(t *testing.T) {
	tx := &fakeTx{rows: map[string][]Row{}, failOn: sequenceQuery}
	op := &fakeOpener{tx: tx}
	_, err := NewSequencesCollector(op, SQLConfig{}).Collect(context.Background(), Target{PGMajor: 16, Source: SourceSQL})
	if err == nil {
		t.Fatal("Collect err = nil, want the query error")
	}
	if tx.rollbacks != 1 || tx.commits != 0 {
		t.Errorf("rollback/commit = %d/%d, want 1/0", tx.rollbacks, tx.commits)
	}
}

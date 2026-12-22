package collector

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestClassifyStatementsSetup(t *testing.T) {
	if got := ClassifyStatementsSetup(false, false); got != SetupNotPreloaded {
		t.Errorf("not preloaded, not installed = %s", got)
	}
	if got := ClassifyStatementsSetup(false, true); got != SetupNotPreloaded {
		t.Errorf("installed without the library is still not_preloaded, got %s", got)
	}
	if got := ClassifyStatementsSetup(true, false); got != SetupNotCreated {
		t.Errorf("preloaded, not created = %s", got)
	}
	if got := ClassifyStatementsSetup(true, true); got != SetupReady {
		t.Errorf("ready = %s", got)
	}
	if !LibraryPreloaded("pg_stat_statements") || !LibraryPreloaded(" auto_explain , pg_stat_statements ") {
		t.Error("library list did not match pg_stat_statements")
	}
	if LibraryPreloaded("pg_stat_statements_extra") || LibraryPreloaded("") {
		t.Error("a different library or an empty list matched")
	}
	// R3.16: the GUC accepts the bare name and Postgres resolves it in pkglibdir,
	// so a cluster built from a source package or a non-CNPG image writes the path
	// instead. Matching only the bare string read every such cluster as
	// not_preloaded — the gauge-0 state with "add it and restart" advice for a
	// cluster that already has it preloaded.
	for _, spelled := range []string{
		"/usr/lib/postgresql/16/lib/pg_stat_statements",
		"/usr/lib/postgresql/16/lib/pg_stat_statements.so",
		"pg_stat_statements.so",
		" auto_explain, /usr/lib/postgresql/16/lib/pg_stat_statements.so ",
	} {
		if !LibraryPreloaded(spelled) {
			t.Errorf("LibraryPreloaded(%q) = false, want true", spelled)
		}
	}
	for _, spelled := range []string{
		"/usr/lib/postgresql/16/lib/pg_stat_statements_extra.so",
		"/usr/lib/postgresql/16/lib",
		" ",
	} {
		if LibraryPreloaded(spelled) {
			t.Errorf("LibraryPreloaded(%q) = true, want false", spelled)
		}
	}
	if SetupAction(SetupNotPreloaded) == "" || SetupAction(SetupNotCreated) == "" || SetupAction(SetupReady) != "" {
		t.Errorf("actions = %q / %q / %q", SetupAction(SetupNotPreloaded), SetupAction(SetupNotCreated), SetupAction(SetupReady))
	}
}

func TestStatementsSetupGap(t *testing.T) {
	state, ok := statementsSetupGap(errors.New(`ERROR: relation "pg_stat_statements" does not exist (SQLSTATE 42P01)`))
	if !ok || state != SetupNotInstalled {
		t.Errorf("missing relation = %q %v, want not_installed true", state, ok)
	}
	state, ok = statementsSetupGap(errors.New(`ERROR: pg_stat_statements must be loaded via shared_preload_libraries`))
	if !ok || state != SetupNotPreloaded {
		t.Errorf("preload error = %q %v, want not_preloaded true", state, ok)
	}
	if _, ok := statementsSetupGap(errors.New("connection reset")); ok {
		t.Error("a connection error was classified as a setup gap")
	}
	if _, ok := statementsSetupGap(errors.New(`column "x" does not exist`)); ok {
		t.Error("an unrelated missing column was classified as a setup gap")
	}
}

func TestSetupSamplesFromProbes(t *testing.T) {
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	got := setupSamples("pg_stat_statements", []ProbeResult{
		{Database: "app", Extensions: nil},
		{Database: "postgres", Extensions: []string{PGStatStatements}},
	}, now)
	if len(got) != 2 {
		t.Fatalf("samples = %d, want 2", len(got))
	}
	byDB := map[string]Sample{}
	for _, s := range got {
		if s.Metric != MetricStatementsSetup {
			t.Errorf("metric = %s", s.Metric)
		}
		byDB[s.Labels["datname"]] = s
	}
	if byDB["app"].Labels["state"] != SetupNotCreated || byDB["app"].Value != 1 {
		t.Errorf("app = %+v, want not_created / 1", byDB["app"])
	}
	if byDB["postgres"].Labels["state"] != SetupReady || byDB["postgres"].Value != 2 {
		t.Errorf("postgres = %+v, want ready / 2", byDB["postgres"])
	}

	none := setupSamples("", []ProbeResult{{Database: "app"}}, now)
	if none[0].Labels["state"] != SetupNotPreloaded || none[0].Value != 0 {
		t.Errorf("empty preload = %+v", none[0])
	}
}

func TestStatementsCollectSetupGapIsNotAnError(t *testing.T) {
	// The statements projection is built from the matrix, so the fake has to
	// fail whatever query the collector issues first. failOn set to the query
	// after we see it is too late; a tx that fails every query containing the
	// view name is the shape that matches a database without the extension.
	tx := &failingSetupTx{}
	c := NewStatementsCollector(setupOpener{tx: tx}, SQLConfig{Now: func() time.Time { return fixedClock }})
	res, err := c.Collect(context.Background(), Target{
		Namespace: "db", Cluster: "pg", Pod: "pg-1", Role: "primary", Source: SourceSQL, PGMajor: 16,
	})
	if err != nil {
		t.Fatalf("Collect err = %v, want a setup sample and no error", err)
	}
	if len(res.Samples) != 1 || res.Samples[0].Metric != MetricStatementsSetup {
		t.Fatalf("samples = %+v, want one statements_setup sample", res.Samples)
	}
	if res.Samples[0].Labels["state"] != SetupNotInstalled || res.Samples[0].Value != 0 {
		t.Errorf("sample = %+v", res.Samples[0])
	}
	// A3's S435: R3.16's row asks for "a state label and datname when the database
	// was probed", and the caller is inside a per-database query, so it knows the
	// database it is reporting on. Without the label, a two-database target where
	// `app` lacks pg_stat_statements and `postgres` has it answered "somewhere is
	// not ready" — and disagreed with the settings collector, which labels it.
	if res.Samples[0].Labels["datname"] != DefaultDatabase {
		t.Errorf("sample datname = %q, want %q: %+v", res.Samples[0].Labels["datname"], DefaultDatabase, res.Samples[0])
	}
	// R13.11: a zero SourceTime means "this collector has no source clock", which
	// is false here — the transaction opened and the query answered, with an error.
	if !res.Samples[0].SourceTime.Equal(fixedClock) {
		t.Errorf("sample SourceTime = %v, want %v", res.Samples[0].SourceTime, fixedClock)
	}
	if tx.rollbacks == 0 {
		t.Error("the failed query's transaction was not rolled back")
	}
}

// failingSetupTx answers every query with the error Postgres returns when
// pg_stat_statements has not been created.
type failingSetupTx struct {
	rollbacks int
}

func (f *failingSetupTx) Query(context.Context, string) ([]Row, error) {
	return nil, errors.New(`ERROR: relation "pg_stat_statements" does not exist (SQLSTATE 42P01)`)
}
func (f *failingSetupTx) Commit() error { return nil }
func (f *failingSetupTx) Rollback() error {
	f.rollbacks++
	return nil
}

type setupOpener struct{ tx Tx }

func (o setupOpener) Begin(context.Context, Target, SQLConfig) (Tx, error) { return o.tx, nil }

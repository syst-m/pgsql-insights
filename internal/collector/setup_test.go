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

// TestStatementsSetupGap is the classifier's table, and its second column is the
// one S472 added.
//
// The three rows with installed=false are the classification the ruling left
// standing: with the catalogue saying the extension is absent, a message naming
// it is still the right evidence for not_installed or not_preloaded.
//
// The fourth row is the regression. `pq: relation "pg_stat_statements.pg_stat_statements"
// does not exist (SQLSTATE 42P01)` is what the reference cluster answered when
// this collector queried a schema that does not exist there — the extension being
// in `public`, and pg_extension.extrelocatable being `t`. That message names
// pg_stat_statements and carries 42P01, so every condition in the classifier's
// string rule matched it, and the round reported not_installed with a nil error:
// 1076 rounds, 2 errors, zero query rows, and an operator-facing finding telling
// them to run CREATE EXTENSION where it already was. `installed` is the value the
// same transaction's pg_catalog.pg_extension read returned — the row is there, so
// the extension is there — and it is what makes the answer "this round's query
// failed" rather than "the extension is missing". Without it, nothing in the
// message distinguishes the two.
func TestStatementsSetupGap(t *testing.T) {
	for _, tc := range []struct {
		name      string
		msg       string
		installed bool
		wantState string
		wantOK    bool
	}{
		{
			name:      "relation absent and the catalogue has no row",
			msg:       `ERROR: relation "pg_stat_statements" does not exist (SQLSTATE 42P01)`,
			installed: false,
			wantState: SetupNotInstalled, wantOK: true,
		},
		{
			name:      "the preload error and the catalogue has no row",
			msg:       `ERROR: pg_stat_statements must be loaded via shared_preload_libraries`,
			installed: false,
			wantState: SetupNotPreloaded, wantOK: true,
		},
		{
			name:      "an unrelated failure is never a gap",
			msg:       `column "x" does not exist`,
			installed: false,
			wantState: "", wantOK: false,
		},
		{
			// S472. The catalogue found the extension, so this is not absence
			// and must come back as an error the round reports.
			name:      "wrong-schema relation-not-found with the extension installed",
			msg:       `pq: relation "pg_stat_statements.pg_stat_statements" does not exist (SQLSTATE 42P01)`,
			installed: true,
			wantState: "", wantOK: false,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			state, ok := statementsSetupGap(errors.New(tc.msg), tc.installed)
			if ok != tc.wantOK || state != tc.wantState {
				t.Errorf("statementsSetupGap(%q, installed=%v) = %q %v, want %q %v",
					tc.msg, tc.installed, state, ok, tc.wantState, tc.wantOK)
			}
		})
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
	// The collector resolves the extension's schema before it builds the two
	// view queries, so the fake's job is to say "no such extension" to the
	// catalogue and nothing else: a round on a database without the extension
	// must not reach the views at all.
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
		t.Error("the round's transaction was not rolled back")
	}
	// S472's second half: the views are never queried, because the catalogue
	// already said the extension is absent and a query that cannot be built is
	// not worth issuing.
	if len(tx.queries) != 1 || tx.queries[0] != extensionSchemaQuery {
		t.Errorf("queries issued = %v, want only the extension-schema resolution", tx.queries)
	}
}

// failingSetupTx is a database in which pg_stat_statements has not been created:
// pg_extension has no row for it, and every query against the views answers the
// error Postgres returns for a relation that is not there.
//
// The two answers are separate because S472 made the distinction the whole test.
// Before the fix the fake answered *everything* with the relation error and the
// round reported not_installed off the message alone — which is the inference the
// ruling retired, because the same message arrives when the schema is merely wrong.
// The catalogue is what says the extension is absent, so the probe answers with no
// rows and the views keep failing.
type failingSetupTx struct {
	rollbacks int
	queries   []string
}

func (f *failingSetupTx) Query(_ context.Context, query string) ([]Row, error) {
	f.queries = append(f.queries, query)
	if query == extensionSchemaQuery {
		return nil, nil // no pg_extension row: the extension is not in this database
	}
	return nil, errors.New(`ERROR: relation "pg_stat_statements" does not exist (SQLSTATE 42P01)`)
}
func (f *failingSetupTx) Commit() error { return nil }
func (f *failingSetupTx) Rollback() error {
	f.rollbacks++
	return nil
}

type setupOpener struct{ tx Tx }

func (o setupOpener) Begin(context.Context, Target, SQLConfig) (Tx, error) { return o.tx, nil }

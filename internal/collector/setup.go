package collector

import (
	"strings"
	"time"
)

// Setup states for pg_stat_statements (R3.16).
//
// R3.1's presence report is still true/false/not-known. These states are the
// reason behind an explicit false, which is what makes the remediation
// actionable: a library that is not preloaded needs a restart, and a library
// that is preloaded only needs CREATE EXTENSION. R3.15 owns the patch; this
// collector only says which of the two the operator is looking at.
const (
	// SetupReady means the library is in shared_preload_libraries and the
	// extension is installed in the database.
	SetupReady = "ready"
	// SetupNotCreated means the library is preloaded and CREATE EXTENSION has
	// not been run in this database. No restart is required.
	SetupNotCreated = "not_created"
	// SetupNotPreloaded means shared_preload_libraries does not list
	// pg_stat_statements. CREATE EXTENSION fails until the parameter is set
	// and the postmaster is restarted.
	SetupNotPreloaded = "not_preloaded"
	// SetupNotInstalled means the statements view is not queryable and this
	// round has not read the GUC, so the two causes above are not yet split.
	SetupNotInstalled = "not_installed"
)

// MetricStatementsSetup is the unprefixed gauge. The value is
// SetupGaugeValue(state); the state label is the classification.
const MetricStatementsSetup = "statements_setup"

// LibraryPreloaded reports whether shared_preload_libraries lists
// pg_stat_statements. A comma-separated list is the GUC's wire form;
// surrounding spaces are not significant.
//
// An entry matches however the operator spelled the library. The GUC accepts the
// bare name — what CNPG writes — and Postgres resolves it to the .so in its own
// pkglibdir, so a cluster built from a source package or a non-CNPG image writes
// the path instead: `/usr/lib/postgresql/16/lib/pg_stat_statements.so`.
// Matching only the exact string read every such cluster as not_preloaded, which
// is R3.16's gauge-0 state with the advice "add it to shared_preload_libraries
// and restart" for a cluster that already has it preloaded.
func LibraryPreloaded(setting string) bool {
	for _, part := range strings.Split(setting, ",") {
		if preloadEntryMatches(strings.TrimSpace(part)) {
			return true
		}
	}
	return false
}

// preloadEntryMatches reports whether one comma-separated entry is
// pg_stat_statements: the bare name, the name with its .so suffix, or any path
// whose final segment is either of those two.
func preloadEntryMatches(entry string) bool {
	if entry == "" {
		return false
	}
	if entry == PGStatStatements {
		return true
	}
	base := entry[strings.LastIndexByte(entry, '/')+1:]
	return base == PGStatStatements || base == PGStatStatements+".so"
}

// ClassifyStatementsSetup is R3.16's split.
//
// preloaded is the GUC; installed is whether pg_extension in that database
// contains the extension. The two are independent: a rolling restart can
// have the library loaded on one instance and not another, and CREATE
// EXTENSION can have been run in one database and not the next.
func ClassifyStatementsSetup(preloaded, installed bool) string {
	switch {
	case preloaded && installed:
		return SetupReady
	case preloaded:
		return SetupNotCreated
	default:
		return SetupNotPreloaded
	}
}

// SetupGaugeValue maps a state onto the gauge. ready is 2, not_created is 1,
// and both not-yet-usable states are 0 so an alert on `== 0` fires for either
// cause while the state label says which.
func SetupGaugeValue(state string) float64 {
	switch state {
	case SetupReady:
		return 2
	case SetupNotCreated:
		return 1
	default:
		return 0
	}
}

// SetupAction is the sentence an operator can act on. It names the step and
// does not apply it (R3.15 is the patch).
func SetupAction(state string) string {
	switch state {
	case SetupReady:
		return ""
	case SetupNotCreated:
		return "CREATE EXTENSION pg_stat_statements in this database. shared_preload_libraries already lists it, so no restart is required."
	case SetupNotPreloaded:
		return "Add pg_stat_statements to shared_preload_libraries on the Cluster (a postmaster parameter; the instances must restart), then CREATE EXTENSION pg_stat_statements in each database."
	default:
		return "pg_stat_statements is not queryable. If shared_preload_libraries does not list it, add it and restart the instances, then CREATE EXTENSION pg_stat_statements. If it is already preloaded, only CREATE EXTENSION is required."
	}
}

// statementsSetupGap reports whether err is the view being absent rather than
// a failure of the collector. The two messages Postgres returns are the
// relation not existing and, when someone runs CREATE EXTENSION without the
// preload, the explicit shared_preload_libraries error.
//
// installed is whether the *same transaction's* read of pg_catalog.pg_extension
// found the extension, and it is the first thing consulted (A3's ruling,
// 2026-12-27, S472 — the second half of R3.16's 2026-12-22 ruling, of which
// only the datname label had landed). Row present means the extension is here,
// so a relation-not-found is not absence and is not a gap: it is this collector's
// own query failing, and it must come back as an error rather than as a state.
//
// The catalogue answer gates the classification because the message cannot carry
// it. On the reference cluster the collector queried `pg_stat_statements.` —
// a schema that does not exist there, the extension being in `public` — and
// Postgres answered `pq: relation "pg_stat_statements.pg_stat_statements" does
// not exist (SQLSTATE 42P01)`. That string names pg_stat_statements and carries
// 42P01, so it satisfied every condition below and the round reported
// not_installed with a nil error: 1076 rounds, 2 errors, no data, and a
// remediation telling the operator to run CREATE EXTENSION where it already was.
// Reading the error string cannot tell "the extension is absent" from "we asked
// the wrong question", and the two want different answers.
//
// There is no fifth state, and the ruling is explicit about why: not_installed is
// wrong (it is installed), not_preloaded is wrong (the view exists, in `public`)
// and not_created is wrong (CREATE EXTENSION ran), while a state meaning "pgsi
// queried the wrong schema" would put our bug on an operator-facing gauge.
func statementsSetupGap(err error, installed bool) (string, bool) {
	if err == nil || installed {
		return "", false
	}
	msg := err.Error()
	if !strings.Contains(msg, PGStatStatements) && !strings.Contains(msg, "shared_preload_libraries") {
		return "", false
	}
	if strings.Contains(msg, "shared_preload_libraries") {
		return SetupNotPreloaded, true
	}
	if strings.Contains(msg, "does not exist") || strings.Contains(msg, "42P01") {
		return SetupNotInstalled, true
	}
	return "", false
}

// statementsSetupSample is the sample the statements collector emits when its
// own query reports the setup gap (R3.16, A3's S435).
//
// The database is a parameter because the caller is inside a per-database query
// and knows which database it is reporting on. The sample used to carry only
// `state`: R3.16's row asks for "a state label and datname when the database was
// probed", and the settings collector's sample for the same metric
// (setup.go's setupSamples) carries both, so the two producers of one R3.16
// signal disagreed on the label set. On a two-database target where `app` lacks
// pg_stat_statements and `postgres` has it, the metric answered "somewhere is
// not ready"; with the label it answers which.
//
// SourceTime carries the collector's clock reading (the `now` the caller already
// computed for IngestTime). clock.go's contract is that a zero SourceTime means
// "the collector has no source clock to report", which is not true here: the
// transaction opened against the instance and the query answered, with an error.
// The query's own pg_catalog.now() is unreachable on this path — there are no
// rows — so the collector's clock is the closest available source timestamp, and
// the alternative was R13.11's skew check silently skipping the sample.
func statementsSetupSample(state, database string, now time.Time) Sample {
	labels := map[string]string{"state": state}
	if database != "" {
		labels["datname"] = database
	}
	return Sample{
		Metric:     MetricStatementsSetup,
		Labels:     labels,
		Value:      SetupGaugeValue(state),
		SourceTime: now,
		IngestTime: now,
	}
}

// sharedPreloadSetting reads shared_preload_libraries out of one named query's
// rows.
//
// The query is a parameter rather than a search. The previous shape ranged the
// round's whole map[string][]Row looking for a key containing
// "pg_catalog.pg_settings" and not "pg_file_settings", which makes the answer
// depend on Go's map iteration order as soon as a round holds more than one
// pg_settings-shaped query — and settings.go's round holds two queries, one per
// settings view, so the substring test is the only thing separating them and the
// iteration order picks which one is read. Indexing the map by the caller's
// pg_settings projection is the same lookup with the ambiguity removed.
func sharedPreloadSetting(rows map[string][]Row, query string) (string, bool) {
	for _, r := range rows[query] {
		name, _ := r.Get("name")
		if name != "shared_preload_libraries" {
			continue
		}
		setting, _ := r.Get("setting")
		return setting, true
	}
	return "", false
}

func setupSamples(preload string, probes []ProbeResult, now time.Time) []Sample {
	preloaded := LibraryPreloaded(preload)
	out := make([]Sample, 0, len(probes))
	for _, p := range probes {
		if p.Database == "" {
			continue
		}
		installed := false
		for _, ext := range p.Extensions {
			if ext == PGStatStatements {
				installed = true
				break
			}
		}
		state := ClassifyStatementsSetup(preloaded, installed)
		out = append(out, Sample{
			Metric: MetricStatementsSetup,
			Labels: map[string]string{
				"datname": p.Database,
				"state":   state,
			},
			Value:      SetupGaugeValue(state),
			IngestTime: now,
		})
	}
	return out
}

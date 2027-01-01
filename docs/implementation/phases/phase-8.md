# Phase 8 — Pooler insights + bloat/autovacuum/TXID recommenders + events timeline

## Status

**✅ done with deviations** (A1), turned by the fourth pass at `0d6d472`. Ten of the eleven ids are
`validated`; the eleventh, R6.4, is `in-progress` on half (b), which is not work any slot can pick up —
it waits on a **source** carrying a client address with R3.2's load columns, which `pg_stat_statements`
cannot be (`A3's S461`, ruled). That is a deviation rather than an open phase, so the phase is ⚠️ and
the deviation is `§5-D22` in [deviations.md](../deviations.md), which stays `open` on the source while
this file's status moves. The flag landed at `fd83c78`, half (a) has run end to end since `7d8a8e6`
attached the statement sink, and the entry below is R14.2's artifact at `22a73ed` with a second pass
at `6bea6dc`, a third at `bc3c2b7` and the fourth — the producer's close and this ruling — at
`0d6d472`; none rewrites another, because each certifies a tree it actually saw.

## Owners

A1 (opus).

## Task breakdown

No task table yet; the WBS row in the [README](../README.md) is the task list. R7.1 (index advisor)
and R7.3 (rightsizing) moved out of this phase to Post-0.1 in v0.2.0 — see the Post-0.1 note there.

## Requirement → file → status (R14.8)

The eleven ids the §7.2 row at `requirements.md:421` claims (`A3's S441`: it named :417, which is Phase 5's row, while the eleven ids this table rows once each belong to Phase 8) — R6.1–R6.5, R7.2, R7.4, R7.5, R7.6,
R5.9, R10.11 — rowed once each. **Ten cells read `validated` and one does not**, and the split is the review's output: R14.8
makes `validated` a reviewer's word, so it appears only where A3's review has an artifact behind it. The one that does
not is R6.4, **downgraded** from `implemented` at `22a73ed` (`A3's S443`); its flag landed at
`fd83c78` and half (a) is measured, but half (b) is blocked on a write path with no producer, so
the cell stays `in-progress` under the ruling at the foot of this file (`A3's S455`, `§5-D22`); R7.6 is `validated` on a new ruling rather than on an artifact (`A3's S444`). The R7.5 stub had no rows at all, and the row is
markable now only because the ruling's own temporal gate ("no phase table may mark R7.5 before
Phase 8 runs") opened when the phase started; its row states the two clauses and which one the
phase satisfies. Every citation below is written with its path attached rather than as a bare `:N`,
because a bare one inherits the first path on its line and gets graded against `requirements.md`.

| Req | Requirement (abridged) | File(s) | Status |
|---|---|---|---|
| R6.1 | Discover Poolers and render their pool state from S5 (`cnpg_pgbouncer_pools_*`: `cl_active`, `cl_waiting`, `sv_active`, `sv_idle`, …) and the S5 lists (`cnpg_pgbouncer_lists_*`) | `requirements.md:140`, `internal/collector/pooler.go:46`, `internal/collector/pooler.go:150`, `76ef76f:internal/api/server.go:585`, `internal/api/dto/clusters.go:363` | **validated** — the S5 half of the `S5 + S6` schedule row: `internal/collector/pooler.go:46`'s `CollectorPooler` at the interval `internal/collector/pooler.go:56` states (60 s), sourced `SourcePoolerMetrics` at `internal/collector/pooler.go:150`, with the two R8.2 pooler routes registered at `76ef76f:internal/api/server.go:585-586`. The projection's own scope comment at `internal/collector/pooler.go:221-222` enumerates the 16 `pools_*` and 12 `lists_*` families this row names, and `internal/collector/pooler_test.go` is the fixture the projection is measured against. |
| R6.2 | Render pool utilisation: clients waiting vs. servers active per (database, user), the client/server ratio, and pool saturation (`cl_waiting` sustained > 0) as the headline number | `requirements.md:141`, `internal/api/promql_catalogue.go:417`, `internal/api/promql_catalogue.go:456`, `internal/api/promql_catalogue.go:483` | **validated** — all three renderings the row names exist, in the form the ruling adjudicated them into. The metric is `internal/api/promql_catalogue.go:489`; the ratio is a derived catalogue entry at `internal/api/promql_catalogue.go:529` (the derived-entry pattern the ruling mandates, and its `clamp_min` denominator is **not** the `cache_hit_ratio` precedent -- `adf5d23` un-clamped that entry, so the precedent is gone and the clamp now rests on the empty-pool state alone: `sv_active = 0` with `cl_waiting = 0` is `0/0`, which is `NaN`, and the clamped `0/1 = 0` is the measured answer for a gauge. Re-grounded at `A3's S488`. The saturated state -- `sv_active = 0` with `cl_waiting > 0` -- is the one the clamp distorts, answering the raw waiter count where the truth is `+Inf` (`A3's S487` measured it), and R6.2's cell rules that cost rather than leaving it open); saturation — the row's headline — is the entry at `internal/api/promql_catalogue.go:572`, whose `Query` at `internal/api/promql_catalogue.go:582` is (both retargeted from `internal/api/promql_catalogue.go:557` and `internal/api/promql_catalogue.go:567`, which `12eb3b8`'s comment insertion moved -- `A3's S495`) the ruled `min_over_time(pgsi_pgbouncer_pools_cl_waiting[5m]) > 0` verbatim. All four numbers moved in this commit and every one of them was wrong by 60 to 80 lines at `22a73ed` — `internal/api/promql_catalogue.go:417` was a `stats_avg_xact_count` description, `internal/api/promql_catalogue.go:456` was `Description: pb.desc,` inside the stats loop, `internal/api/promql_catalogue.go:483` was the comment line `// of the table above.`, and `internal/api/promql_catalogue.go:492` was the `sv_active` description; see `A3's S445`. Not a DTO field, which the ruling rules and `internal/api/poolers.go:25-26` states in the file's own words. |
| R6.3 | Render throughput from `cnpg_pgbouncer_stats_*` (`total_query_count`, `total_xact_count`, `total_received`, `total_sent`, `total_wait_time`, the `avg_*` variants), with the `stats_reset` counter-reset handling from R3.3 | `requirements.md:142`, `internal/collector/pooler.go:222`, `internal/collector/pooler.go:271-281` | **validated** — the 20 `stats_*` families are collected by the same projection as R6.1's (`internal/collector/pooler.go:222` names them, and the comment counts 48 of the registry's 51 pgbouncer families as requirement-named) and exported through the naming table. The row's R3.3 cross-reference is carried as a filed gap rather than as a mechanism: `internal/collector/pooler.go:271-281` leaves `Sample.StatsReset` zero because no `cnpg_pgbouncer_*reset*` family exists in the exporter registry, so S5 has no epoch to report, and R3.3 (`requirements.md:94`) scopes `stats_reset` to `pg_stat_statements_info` — a PostgreSQL view, not a pgbouncer metric. |
| R6.4 | Attribution fix, scoped: attribution applies to (a) the R4.1 active-session list, via `SHOW CLIENTS` (S6) mapping each server backend to its real client address, and (b) the R3.7 by-client-address rollup; `--pooler-attribution=off\|cloudsql\|pgbouncer` | `requirements.md:143`, `internal/collector/pooler_clients.go:31`, `internal/collector/pooler_clients.go:72-74`, `internal/collector/pooler_clients.go:389`, `internal/api/client_addresses.go:19`, `cmd/pgsi/config.go:132` | **in-progress** — downgraded from `implemented` at `22a73ed` (`A3's S443`), re-measured at `bc3c2b7` (`A3's S455`), and **closed on its producer by the fourth pass at `0d6d472`**, which is the pass that turns the phase. **Half (a), wired and running end to end.** `cmd/pgsi/config.go:230` registers `--pooler-attribution` against R6.4; `serve --auth=none --pooler-attribution=bogus` exits **2** naming all three spellings — re-measured at `0d6d472` on a binary built from this tree, with the auth failure cleared so the rc is the flag's and not a missing token file's; `attributeSessions` is called at `cmd/pgsi/activity_source.go:286` and rewrites the session set **before** the projection, so the scorecard, the chains and the table serve one attributed set; and the four mode tests are `cmd/pgsi/activity_source_test.go:1089` (pgbouncer rewrites), `cmd/pgsi/activity_source_test.go:1112` (cloudsql renders `local`), `cmd/pgsi/activity_source_test.go:1133` (off leaves the address alone) and `cmd/pgsi/activity_source_test.go:1157` (no pooler collector serves unattributed). **Half (b)'s blocker is gone, and what replaces it is not.** The third pass measured `PutDimensionRollups` as having no production caller at any commit; three landings closed that. `734c855` built the producer over R3.7's cell (5)'s `(namespace, cluster, bucket)` batch unit, `3301123` added the `SnapshotSink` seam and `PutSnapshots`, and `7d8a8e6` attached it with `attachStatementSink` at `cmd/pgsi/main.go:1184`, called from `cmd/pgsi/main.go:965` — the first non-test caller the statement-to-store pipeline has ever had (`A3's S462`, closed). `dimension_rollup` is now written every round, its PK carries `pod` (`A3's S459`, closed) and it ages out with `query_rollup` (`§5-D28`, closed). **What half (b) waits on is a source, not a producer.** `pg_stat_statements` carries no client address, no application name and no session axis, so the producer writes `database` and `user` and R3.7's cell (1) rules the two sourceless dimensions recorded rather than filled with zeros (`A3's S461`, ruled): a client-address tab rendering 0 ms would assert a measurement the store does not have. No store-side wiring can produce that source, so wiring (b) would be a code path no running process executes — the author-writes-its-own-certification defect the downgrade exists to prevent. The requirement stays `in-progress` on it, the block stays recorded as `§5-D22`, and the ruling that the *phase* turns anyway is at the foot of this file. |
| R6.5 | Surface pooler config (`poolMode`, `default_pool_size`, `max_client_conn`, `min_pool_size`, `type`) alongside the utilisation so a mis-sized pool is visible next to its symptom | `requirements.md:144`, `internal/api/poolers.go:28`, `internal/api/dto/clusters.go:363`, `76ef76f:internal/api/server.go:585` | **validated** — `PoolerView.PoolMode`, `.Parameters` and `.Type` at `internal/api/dto/clusters.go:363` are the row's five fields; `internal/api/poolers.go:28` is the sentence that says this file is where R6.5 lands and that R6.1–R6.3 arrive through the metrics surface instead (`internal/api/poolers.go:25-26`), and both R8.2 pooler routes are registered at `76ef76f:internal/api/server.go:585-586`. |
| R7.2 | Table and index bloat: per-table dead-tuple ratio from `pg_stat_user_tables` plus size from `pg_total_relation_size`; unused-index detection from `pg_stat_user_indexes.idx_scan = 0` with size | `requirements.md:151`, `internal/collector/bloat.go:57`, `internal/collector/bloat.go:67`, `internal/collector/bloat.go:258`, `internal/collector/bloat.go:18` | **validated** — the row's second ruling names four values and all four are in the file: name `bloat` (`internal/collector/bloat.go:57`), interval 5 min (`internal/collector/bloat.go:67`), cost class `standard` (`internal/collector/bloat.go:258`, whose comment at `internal/collector/bloat.go:254` cites the ruling for it), and the two families the §3.3 row at `internal/collector/bloat.go:18` names (`table_*` and `index_*`). The first ruling's marking clause — "a phase that collects these metrics early neither closes this row nor is deviating from it, so no phase table may mark R7.2 implemented before Phase 8 runs" — is satisfied by this phase running (`IMPLEMENTATION.md:72`), which is why the cell is written now. The `RecommendationView` half of the row rides with R7.1 (Post-0.1), per the same ruling. |
| R7.4 | Autovacuum insight: last/next vacuum and analyze per table, tables over the autovacuum threshold, and tables never analyzed; marked CNPG-derived (dashboard gap #13, not a Cloud SQL recommender) | `requirements.md:153`, `internal/collector/bloat.go:43`, `internal/collector/bloat.go:112`, `internal/collector/bloat.go:149`, `internal/collector/bloat.go:380-381` | **validated** — the ruling's first answer was "No new collector. R7.4 extends `internal/collector/bloat.go`", and `internal/collector/bloat.go:43` carries that quote as the reason there is no `autovacuum.go`. The three SQL queries the row's asks reduce to are named at `internal/collector/bloat.go:54-55`; `internal/collector/bloat.go:112` and `internal/collector/bloat.go:149` are two of them, and the four timestamp columns are handled at `internal/collector/bloat.go:380-381`. |
| R7.5 | TXID wraparound: per-database age with the 300 M warn / 1.5 B critical bands, and the `LongRunningTransaction`/`PGDatabaseXidAge` thresholds surfaced as findings, not just as Prometheus alerts | `requirements.md:154`, `internal/collector/database.go:85-86`, `internal/collector/naming.go:356-357`, `internal/api/promql_catalogue.go:317-318` | **validated** — settled on the ruling's own terms, which split the row into two clauses with two different homes. The 0.1 obligation is the metric pair, and the ruling says it ships as `internal/collector/database.go:85-86`'s two `age(...)` Extras, named at `internal/collector/naming.go:356-357` with `src: "R5.2/R7.5"` on both rows, so the first clause "is satisfied by R5.2's collector and needs no work of its own"; the catalogue publishes both names at `internal/api/promql_catalogue.go:317-318`, carrying A3's S144 corrected band pair in the description. The second clause — the thresholds surfaced as findings — is R7.6's object and rides with R7.1, which is Post-0.1. The marking gate the ruling sets is open because Phase 8 runs: this file's Status section reads 🔄 In progress (A1) and `IMPLEMENTATION.md:72` rows it the same way, which is the condition the ruling names and the reason a Phase 2 or Phase 7 entry citing these two metrics would have been claiming the row early. (`A3's S370`: the range is off by one — `internal/api/promql_catalogue.go:246` is the R5.2 `database_size_bytes` row; the R7.5 pair this cell means is `cb8aa33:internal/api/promql_catalogue.go:247` (`txid_age`) and `cb8aa33:internal/api/promql_catalogue.go:248` (`mxid_age`). That correction has since decayed and is retargeted here — `A3's S445`: the catalogue grew by 70 lines between `cb8aa33` and `22a73ed`, so the pair is at `internal/api/promql_catalogue.go:317-318` at HEAD and `internal/api/promql_catalogue.go:247-248` is now a comment about the per-query family. A revved cite freezes at its rev and stays right; an unrevved one in the cites column does not, and this one was unrevved.|
| R7.6 | Every recommendation carries the finding, the evidence (metrics + query fingerprints), the suggested action, and a `confidence` field; recommendations the data cannot support are suppressed, not guessed | `requirements.md:155`, `internal/api/dto/queries.go:736`, `internal/api/dto/queries.go:213`, `0cced62:internal/api/openapi_annotations.go:5157` | **validated** — the shape is the whole 0.1 obligation, and that sentence is now a ruling rather than an assertion (`A3's S444`, written into `requirements.md:155` in the same commit); the shape exists: `internal/api/dto/queries.go:736` is `RecommendationView` with R7.6's four fields in R7.6's order, `internal/api/dto/queries.go:213` embeds it in the per-query response as `recommendations`, and `0cced62:internal/api/openapi_annotations.go:5157` publishes the component. What the suppression rule needs to be exercisable is a producer whose output can be checked against its evidence, and that is R7.1's advisor — Post-0.1, which `internal/api/dto/queries.go:752-760` records as the reason `confidence` is a string with no enum rather than a scale frozen ahead of the recommender that would use it. The ruling adds two things the cell had left implicit: the clause rides with R7.1 the way R7.2's view surface does, and the row is **not** R14.8's `blocked`, which names work a dispatch could unblock and this is not that. |
| R5.9 | Surface events — Cloud SQL's events timeline plus CNPG's own signal set (phase transitions from S1, Kubernetes events, fencing changes, promotions, backup outcomes) — as one timeline per cluster | `requirements.md:133`, `internal/collector/collector.go:150`, `internal/collector/collector.go:504`, `internal/collector/collector.go:495-496`, `internal/collector/events.go` (A1, this commit), `internal/collector/events_test.go`, `internal/collector/instance_status.go` (A1, `6bea6dc`), `internal/collector/instance_status_test.go`, `cmd/pgsi/targets.go:180-188`, `cmd/pgsi/main.go:1526`, `cmd/pgsi/main.go:996`, `457606a:internal/collector/inventory.go:66-70`, `internal/api/events.go:92`, `internal/api/dto/events.go:78`, `internal/api/events_test.go:1`, `internal/api/server.go:716`, `60cedf8:api/openapi.yaml:2793`, `internal/store/events.go` (A5, `987e8cc`), `web/src/routes.ts:333-343` | **validated** — the watch is in, the route is served, the page is mounted, and the last half this row was open on has a producer since `6bea6dc`. The second pass that closed it is A3's and its instrument is under **Second pass** at the foot of this file. The const's own docblock at `internal/collector/collector.go:146-149` states the marking rule this table satisfies — it "forbids any phase table from marking R5.9 before Phase 8 runs, which is why adding it here marks nothing" — and that gate opened with the phase. **What landed.** `internal/collector/events.go` implements the S11 watch R5.9's Kubernetes-events clause asks for: an `EventsFetch` seam whose production implementation is the `kube.Client.GetDirect` method value (the shape `internal/collector/pooler.go` uses so the collector package keeps not importing `internal/kube`), a window over the fetched `EventList` — newest-first, `DefaultEventsWindow` of one hour, capped at `DefaultMaxEvents` 500, contentless events dropped — and a `Result` whose `Events` field is the one `internal/collector/collector.go:504` declares, with `RoundTrips` 0 because the round is an HTTP GET and not a SQL query. `internal/collector/events_test.go` covers it (three recorded fixtures under `testdata/k8s-events/`, the window and cap rules, the clock seam, the non-200 and unparseable-body paths), and `cmd/pgsi/main.go:1526` registers the collector in `newRegistry()`. **The two stale listings, corrected.** This row used to say the collector was listed as having "no file yet" at `d72e464:cmd/pgsi/main.go:1256` and mislabelled S4 at `d72e464:cmd/pgsi/targets.go:79`; both sentences now say what the tree says — `cmd/pgsi/main.go:1474-1475` ("The third name that list carried, inventory, is built below too, and the fourth, k8s-events, is S11 (not the S4: ...)", the sentence having been rewritten twice since this cell quoted it) and `cmd/pgsi/targets.go:101-102`. **A2's half, this commit.** `internal/api/events.go:92` names the path, `internal/api/dto/events.go:78` is the row type transcribed field-for-field from `internal/collector/sink.go:210`'s `Event`, and `internal/api/events_test.go:1`'s `TestEventViewMirrorsCollectorEvent` is what makes that transcription checkable from the one package that can import both sides — R16.8's second-copy risk closed structurally rather than in a comment. `internal/api/server.go:716` registers it, `60cedf8:api/openapi.yaml:2793` documents it, `testdata/api/events.json` is the fixture the web side imports, and the `r8.2-catalogue` entry in `api/x-planned-paths.yaml` is deleted rather than marked, per that file's own rule. **A5's half, since closed.** The sentence here used to end "the route exists, the store that would feed it does not", naming `internal/api/events.go:241`'s `emptyEventsSource` as what a running binary answers from. `internal/store/events.go` (A5, `987e8cc`) closed it: `internal/store/events.go:95-98` asserts `(*Store)(nil)` against both `collector.EventPublisher` and `api.EventsSource`, and `cmd/pgsi/main.go:996` assigns `cfg.Events = bundle.events` — so the stub is now what a nil `cfg.Events` answers from, not what a running one does. **What remains — corrected 2026-12-24, and the correction is `A3's S442`.** The four signal classes this cell called absent have producers. `internal/collector/inventory.go` derives events from the Cluster CR and emits all four — `EventPhaseTransition` at `internal/collector/inventory.go:394`, `EventPromotion` at `internal/collector/inventory.go:415`, `EventBackup` at `internal/collector/inventory.go:443` and `EventFencing` at `internal/collector/inventory.go:462` — and `cmd/pgsi/main.go` registers that collector in the same list as the pooler and the k8s-events watch, so it runs. The timeline a live binary serves therefore carries six classes, not one: the k8s watch's `EventK8sEvent` at `internal/collector/events.go:280`, R5.10's `EventLogError` at `internal/collector/logs.go:503`, and the four above. **What was open, and what closed it.** The cell was `in-progress` on half (b) and half (a) was never work. (a) The phase-transition event for `status.phase` itself is **a ruling and not a gap**, and has been since `A3's S442`: the CR carries no transition timestamp for `status.phase`, `status.conditions[]` is the timestamped record, and the class is implemented over the conditions — so nothing was owed here and the cell never owed it. (b) The S4 half of `EventBackup` has a file since `6bea6dc`: `internal/collector/instance_status.go` is the `/pg/status` reader, one HTTPS GET per pod per round against the always-HTTPS 8000 row `kube.StatusURL` renders and never a hand-built address, decoding the three fields the event half needs and emitting at most one `EventBackup` per round — `At` is `lastFailedWALTime`, `Subject` the pod, `Reason` `LastFailedWAL` — with the not-known rule binding twice and `internal/collector/instance_status_test.go` pinning both omissions on hand-built documents and the single-instance capture whose “nothing failed” answer is the key's absence carrying `lastFailedWALTime: "-infinity"`. Its target is `cmd/pgsi/targets.go:180-188`, one per instance pod inside the Fenced gate. `internal/collector/sink.go`'s definition of the class — “the Cluster CR's backup status **and** S4's `lastFailedWAL`, which together are what the row means by backup outcomes” — is therefore satisfied whole, and the two halves do not overwrite each other: `PublishEvents` replaces per `internal/collector/sink.go:266-268`'s `sinkKey`, which is `Target.Key()` plus the collector name, and `Target.Key()` is cluster-level for the CR-side pair and `ns/cluster/pod` for the instance's, so a timeline carries the CR's backup status and the pod's archiving anomaly side by side. The two sentences this cell cited as the row's open half are both gone, each rewritten by the landing rather than by this cell: `457606a:cmd/pgsi/targets.go:92-96` (“which stays unbuilt because SourceInstanceStatus has no file either”) now says S4's target is built, and `457606a:internal/collector/inventory.go:66-70`'s conflated bullet now says the class is whole — which is `A3's S446` closed by its subject and not by an edit to the record. The `cmd/pgsi/main.go:1472-1473` correction stands and is kept, because it is about what those two lines say and not about what was open: they name the two §3.3 *collectors* with no file, `progress` and `instance-metrics (S3)`, and S4 is not one of §3.3's fourteen — it is a source the `replication` row draws on (`docs/requirements/architecture.md:88`), and the collector name §3.3 has no row for is ruled on in `requirements.md`'s R2.1 cell (`A3's S450`). `A3's S296`: the cell's opening clause said "the page is not" and its closing clause said "A4's half has since closed", so the row contradicted itself, and its "What remains" named a file that had landed while the four missing producers went unnamed. |
| R10.11 | Poolers: pool utilisation and stats charts per pooler with the R6.5 config panel beside them | `requirements.md:208`, `web/src/routes.ts:311-321`, `web/src/pages/Poolers.tsx` (A4, this commit), `web/src/pages/Poolers.test.tsx` (A4, this commit), `5d5f3cc:internal/api/server.go:585` | **validated (A4)** — the page exists and the route mounts it: `web/src/routes.ts:317`'s `component: null` is now `component: PoolersPage`, inside the block at `web/src/routes.ts:311-321` (`requirement: "R10.11"` at `web/src/routes.ts:314`, `phase: "8"` at `web/src/routes.ts:316`). `web/src/pages/Poolers.tsx` renders the requirement's two halves in the order it words them. "utilisation and stats charts per pooler" is the nine families `web/src/pages/Poolers.tsx:137` lists — the four `pgbouncer_pools_*` then the five `pgbouncer_stats_total_*`, in the order `60cedf8:api/openapi.yaml:1447-1450` and `60cedf8:api/openapi.yaml:1461-1465` publish them, so the chart set is the route's own inventory rather than a selection from it, and a family with no series still gets a named frame (`web/src/pages/Poolers.tsx:422`) instead of disappearing. "the R6.5 config panel beside them" is `web/src/pages/Poolers.tsx:470`, which draws the row above's five fields plus the four identity fields off `PoolerView` — the pairing is a grid, so "beside" is the layout and not a caption. The charts are framed small multiples, one per family, because measures on three different scales are the dual-axis case the dataviz rules name as the #1 chart mistake and multiples are the fix they give; each is a single series, so it wears `--series-1` with no legend box, which is the same rule's answer for a one-series chart. `web/src/pages/Poolers.test.tsx` covers the layout order, the nine-family inventory and each family's formatter, the R10.12 states including R10.22's truncated-*and*-partial banner case, the no-cluster frame, the params derivation for all five R10.15 ranges, and the fetch hook's keying, abort and refresh behaviour. Nothing remains on this row's `web/` half; the phase's open work is R5.9's route, whose page half `web/src/routes.ts:339` now mounts; the last `component: null` in this phase's route set is `web/src/routes.ts:328`'s Recommendations page, which is R7.1's surface and therefore Post-0.1. |


## Validation entry (R14.2)

**Author, and the rev reviewed.** A3, at `22a73ed` — the tree this entry certifies is the tree the
review ran on, which is the order `docs/agents.md:259-260` sets ("a code review runs on every
phase's code *before* that phase's validation entry is written — not after") and the order A1's
first draft of this section inverted. The inversion is not A1's fault alone: the bullet that records
it as a failure mode sits in **A2's** list at `docs/agents.md:237-238`, not A3's, and the entry it
cited as the policy (`docs/agents.md:236-237`) is that bullet rather than the standing policy at
`docs/agents.md:259-260`. Both cites are retargeted here (`A3's S445`). A1's self-assessment is
kept below under **The author's record** — it is the document the review started from, and deleting it
would leave the review with nothing to be against.

**What was run, and on what.** Every instrument below was run at `22a73ed` on a clean shared checkout,
with each rc taken from the one command (`out=$(... 2>&1); rc=$?`) rather than through a pipe.

- `go build ./...` **rc=0**, `go vet ./...` **rc=0**, `gofmt -l` over the tracked tree **empty**, and
  `go test ./...` **rc=0** with **15** packages `ok` and none skipped-failing.
- `bash scripts/check-parity-matrix.sh` **rc=0** at `22a73ed` before any edit in this commit, with
  `4647 resolved, 0 wrong, 0 unresolvable` on the path-citation tier and `437` finding ids. That
  baseline is what makes the cite finding below a finding rather than a suspicion: the gate was green
  *and* twelve cites in this file were wrong.
- The binary the R6.4 downgrade is measured on: `go build -o /tmp/pgsi-review ./cmd/pgsi` from
  `22a73ed`, then `/tmp/pgsi-review serve --pooler-attribution=cloudsql` → **rc=2**,
  `flag provided but not defined: -pooler-attribution`.
- The registry counts R6.1 and R6.3's cells assert, counted from `internal/collector/cnpgmetrics/registry.go`
  rather than read off the comment: **51** `cnpg_pgbouncer_*` entries, of which **16** `pools_*`,
  **12** `lists_*`, **20** `stats_*` and **3** the exporter's own self-observability
  (`collection_duration_seconds`, `collections_total`, `last_collection_error`). The comment's
  "48 of the 51" is therefore right, and so is R6.1's 16 + 12.
- Every unrevved backticked `path:N` cite in this file — **167** of them — resolved by a script that
  printed the cited line beside the claim that cites it. Twelve distinct cites (sixteen occurrences)
  named content their claim did not describe; all twelve are retargeted in this commit and each is
  listed under **The cite audit** below.
- The gate **after** those edits, which is the number that matters and the one the pre-edit baseline
  cannot stand in for: `bash scripts/check-parity-matrix.sh` **rc=0** with `4805 resolved, 0 wrong,
  0 unresolvable`, `444` finding ids and `0` non-canonical status cells. It was not green on the way
  there, and the two red runs are the evidence the gate is a gate rather than a comment: the first
  reported **8** wrong cites — four of them bare `` `:N` `` tokens inheriting the wrong file from
  their own line's first anchored cite, the form this file's preamble warns against in its last
  sentence — and the second reported **11** non-canonical status cells, because the verdict table
  this entry first wrote carried its prose in the last column and the R14.8 tier reads that column as
  the status. Both were fixed, and the second is the one worth keeping in mind: a table added to a
  phase file is parsed by a tier written for the phase file's own tables, and the fix was to move the
  enum into the column the tier reads.
- The three recorded fixtures the R5.9 cell names: `ls testdata/k8s-events/` gives three files and
  `git ls-files` tracks all three. The cell says "under `testdata/k8s-events/`" without saying which
  directory; it is the repo root's, and `internal/collector/events_test.go`'s own `eventsFixtureDir`
  constant is `"../../testdata/k8s-events"`, so the ambiguity is in the cell and not in the tree.

**The eleven rows, and the instrument behind each `validated`.**

| Req | What the review actually measured | Verdict |
|---|---|---|
| R6.1 | The S5 collector is registered (`cmd/pgsi/main.go:1517`) and its projection emits every `GroupPGBouncer` family the registry carries — the 51/16/12/20/3 counts above are the measurement, not the comment's. The non-200 path returns an error rather than an empty round, which is the R8.7 shape the file argues against. | **validated** |
| R6.2 | All three renderings are in the catalogue at `internal/api/promql_catalogue.go:489`, `internal/api/promql_catalogue.go:529` and `internal/api/promql_catalogue.go:572`, and the saturation `Query` at `internal/api/promql_catalogue.go:582` is the ruled expression verbatim. The ratio's `clamp_min` denominator is present on the divisor only, and it is **not** the `cache_hit_ratio` precedent's shape -- `adf5d23` un-clamped that entry, which is `A3's S488`; the clamp's reason is the empty pool's `0/0`, and R6.2's cell carries the measured state table. | **validated** |
| R6.3 | The 20 `stats_*` families are collected by the same projection as R6.1's. `StatsReset` is zero on every sample and the reason is a spec gap, not an omission: no `cnpg_pgbouncer_*reset*` family exists in the registry, and R3.3 scopes the epoch to `pg_stat_statements_info`, a PostgreSQL view. | **validated** |
| R6.4 | The S6 producer exists and neither consumer does, and the config surface the requirement names does not exist at all. `A3's S443`, with the rc=2 measurement above. **Superseded at `bc3c2b7`**: the flag, the vocabulary and half (a) landed at `fd83c78` and are re-measured in the third pass's row; half (b) is blocked on `PutDimensionRollups` having no production caller (`A3's S455`). | **in-progress** — downgraded from `implemented` at `22a73ed` (`A3's S443`), still `in-progress` at `bc3c2b7` under `A3's S455` |
| R6.5 | `PoolerView`'s `PoolMode`, `Parameters` and `Type` are the row's five fields, and both R8.2 pooler routes are registered. | **validated** |
| R7.2 | The four values R7.2's second ruling names are in `internal/collector/bloat.go` — name `:57`, interval `:67`, cost `:258`, the two families `:18` — and the row's two pairs are named in the table with `src` strings that say R7.2 (`internal/collector/naming.go:628-629`, `internal/collector/naming.go:643`, `internal/collector/naming.go:647`). | **validated** |
| R7.4 | Three R7.4 Extras exist and each carries the constraint its own docblock argues for. **One clause is not executable on this host and is not claimed:** whether `pg_catalog.substring(text, text)` resolves on a live instance cannot be checked here — this sandbox has no PostgreSQL server, and the `psql` on PATH is a shim pointing at a missing binary (`/tmp/pg/root/usr/lib/postgresql/16/bin/psql: not found`). The expression is validated syntactically by `ValidateProjection` and its parenthesis discipline by `internal/collector/bloat_test.go`'s `unqualifiedCall` assertion, and nothing in this entry claims more than that. | **validated** |
| R7.5 | The metric pair is `internal/collector/database.go:85-86`'s two `age(...)` Extras, named at `internal/collector/naming.go:356-357` with `src: "R5.2/R7.5"` on both, and published at `internal/api/promql_catalogue.go:317-318`. The band pair is in the catalogue description. | **validated** |
| R7.6 | On the new ruling, not on an artifact: `requirements.md:155` now scopes the row the way R7.2's and R7.5's are scoped, and the shape half it scopes is `internal/api/dto/queries.go:736`'s four fields plus the `internal/api/dto/queries.go:213` embedding plus the published component. `A3's S444`. | **validated** |
| R5.9 | Second pass at `6bea6dc`, not at `22a73ed`: `internal/collector/instance_status.go` and its test are the artefact, `go test ./internal/collector/... ./cmd/pgsi/...` is rc=0, the three live-probe captures under `testdata/pg-status/` were read field-by-field rather than trusted, and the store-bucket question the class's two halves raise was measured rather than assumed. See **Second pass** at the foot of this file. | **validated** |
| R10.11 | `web/src/routes.ts:317` mounts `PoolersPage` inside the block at `web/src/routes.ts:311-321`, and the page and its test both exist. The `component: null` at `web/src/routes.ts:328` is the Recommendations route, which is R7.1's surface. | **validated** |

**Where this reading agrees with A1's, and where it does not.** It agrees on nine of the eleven rows,
and agrees for the reasons the cells give rather than by inheriting them: the family counts, the
catalogue entries and the four values R7.2's ruling names were each re-measured above. It disagrees
on two. R6.4 is not `implemented` — A1's cell cited `internal/api/poolers.go:31`, a comment asserting
that the flag exists, as the artifact for the flag, and the flag is absent (`A3's S443`). And R7.6's
`implemented` was an assertion the spec had never scoped; it is now a ruling (`A3's S444`). Neither
disagreement is about the code A1 wrote — both are about what a cell may claim on A1's word alone,
which is the same distinction the ordering rule exists to enforce.

**R5.9's open half — closed, and what the closure cost.** This section said the row stays `in-progress` and the
phase stays 🔄 for one reason, the S4 half of `EventBackup`, and that the reader was **in flight with A1 and
deliberately not reviewed here** because an entry that graded unreached code would be the same
author-writes-its-own-certification defect in a new costume. Both halves of that are now resolved, and the
second one is the reason this section is rewritten rather than deleted: the reader landed at `6bea6dc`, one
commit after this entry was written, and the entry did not grade it. What landed instead was the condition
this section set for itself — (1) “when the S4 reader lands, this entry's R5.9 row needs a second review pass and
the cell needs a second instrument” — which is what the section at the foot of this file is, and (2) the
phase-transition event for `status.phase` itself, which was and remains a ruling: the CR carries no transition
timestamp for `status.phase`, `status.conditions[]` is the timestamped record, and the class is implemented
over the conditions. Two things the section got right and are worth keeping on the record, because a rewritten
section that only reports its own success is the shape this file keeps failing to avoid: the row's open half
was narrower than the cell had said (`A3's S442`), and the reader it named was not reviewed until it existed.
What the section could not have known at `22a73ed` is in the second pass, and what the second pass found in A1's
**The status ruling, restated after the second pass.** Phase 8 stays **🔄 in progress**, and the reason is now
one row and not two. Of the eleven ids **ten are `validated`** — nine on the instruments the first entry names, and
R5.9 on the second pass's — and one, R6.4, is downgraded and genuinely open on the `--pooler-attribution`
flag that `A3's S443` measured absent at `22a73ed` and that has not landed since. The phase is therefore still
**not** ready to turn ✅, and it is not ⚠️ either, because ⚠️ means *done with deviations recorded in
`docs/implementation/deviations.md`* and no deviation row carries phase `8`. What would turn it is **one commit**:
whoever lands R6.4's flag and its two consumers. The S4 reader is no longer half of that answer. Neither is
blocked by a grant or a spec gate; R7.1's gate is not what holds this phase, because R7.1 and R7.3 left it in
v0.2.0.
**The cite audit — `A3's S445`, and why the gate was green through all of it.** Twelve distinct
unrevved cites in this file resolved at `22a73ed` onto content their claim did not describe. None of
them was unresolvable, which is the whole reason none was caught: form A's only content rule is
`A3's S118`'s blank test, and `A3's S257`'s claim check binds only where the citing prose asserts a
string at the cited line. "The metric is `internal/api/promql_catalogue.go:417`" asserts no string,
so `:417` was graded on offsets alone and passed on a real, non-blank, unrelated line.

| Cited | What it named at `22a73ed` | What the claim means | Now |
|---|---|---|---|
| `internal/api/promql_catalogue.go:417` | a `stats_avg_xact_count` description | R6.2's `cl_waiting` metric row | `internal/api/promql_catalogue.go:489` |
| `internal/api/promql_catalogue.go:456` | `Description: pb.desc,` in the stats loop | R6.2's client/server ratio entry | `internal/api/promql_catalogue.go:529` |
| `internal/api/promql_catalogue.go:483` | `// of the table above.` | R6.2's saturation entry | `internal/api/promql_catalogue.go:557` |
| `internal/api/promql_catalogue.go:492` | the `sv_active` description | the saturation `Query` | `internal/api/promql_catalogue.go:567` |
| `internal/api/promql_catalogue.go:246-247` | the per-query family's comment | R7.5's `txid_age`/`mxid_age` rows | `internal/api/promql_catalogue.go:317-318` |
| `internal/api/server.go:621` | `if cfg.ServeUI == nil {` | the `/events` route registration | `internal/api/server.go:716` |
| `cmd/pgsi/main.go:945` | R9.6's `TagMetrics` comment | `cfg.Events = bundle.events` | `cmd/pgsi/main.go:996` |
| `cmd/pgsi/main.go:1460` | a bare `//` | the events-collector registration | `cmd/pgsi/main.go:1526` |
| `cmd/pgsi/main.go:1412-1414` | the R3.13/`Path` comment | the "third name / fourth" sentence, since rewritten | `cmd/pgsi/main.go:1474-1475` |
| `cmd/pgsi/main.go:1469-1470` | "progress and instance-metrics (S3)" | the S4-has-no-file statement, which is not there | `457606a:cmd/pgsi/targets.go:92-96` |
| `docs/agents.md:214` | A1's `/readyz` sentence | the entry-before-review failure mode | `docs/agents.md:237-238` |
| `docs/agents.md:236-237` | A2's PrometheusRule bullet | A3's standing policy | `docs/agents.md:259-260` |

The last row is the one worth reading twice, because it is the mechanism rather than an instance:
the entry that inverted the ordering cited the roster's *failure-mode* bullet as the *policy* it
inverted, and the failure-mode bullet is filed under A2 rather than A3 — so the section that was
supposed to name this slot's mistake named another slot's, at a line number that had moved. A cite
that resolves is not a cite that is right, and in a file whose only instrument for content is a blank
test, "resolves" is the only thing a wrong cite has to achieve.

### The author's record — A1's self-assessment, superseded

Kept as the document the review started from. Its own first paragraph names the problem it has:
*"A3 has not reviewed Phase 8, so this is an author's self-assessment filed in the reviewer's slot."*
That sentence was true when it was written and is the reason this section is now a record rather than
the entry. Its seven findings are addressed individually below where the review reached them; the two
it raised and did not resolve — R7.6's unruled scope and the S4 half of R5.9 — became `A3's S444`
and the row's open half.

- `internal/collector/pooler.go:277` cited `requirements.md:308` as the source of R3.3's text. R3.3
  is at `requirements.md:94`; `:308` is R16.4's row (Helm chart golden tests). Fixed.
- `cmd/pgsi/main.go:1408-1410` was cited as the sentence "The third name that list carried,
  k8s-events, is constructed below, and it is S11, not the S4 that sentence called it". At HEAD that
  sentence is at `cmd/pgsi/main.go:1412-1414`; `cmd/pgsi/main.go:1408-1410` is the two lines above it. Fixed — and
  since fixed again, because the sentence has been rewritten twice and now reads differently; see the
  audit table above.
- `cmd/pgsi/main.go:1447` was cited twice as the `newRegistry()` registration of the events
  collector. `:1447` is a comment line; the call is at `cmd/pgsi/main.go:1451`. Fixed — and since
  fixed again at `:1450`, the same drift.
- The `web/src/routes.ts` cites in the R5.9 and R10.11 rows were each one line low — the poolers
  block is `web/src/routes.ts:311-321`, not `:312-322` — and both rows' prose still described
  `component: null` placeholders that A4 has since filled: `web/src/routes.ts:317` mounts
  `PoolersPage` and `web/src/routes.ts:339` mounts `EventsTimelinePage`. The only `component: null`
  left in the phase's route set is `web/src/routes.ts:328`'s Recommendations page, which is the
  frontend consequence of R7.1 being Post-0.1, not an open Phase 8 task. Fixed.
- The `/events` route answers from `internal/api/events.go:241`'s `emptyEventsSource`. That is the
  interim every query-store route documents rather than a Phase 8 defect, and `internal/store`'s
  `Events` method has since landed, so the stub is what a nil `cfg.Events` answers from and not what
  a running binary does.
- R7.6's row reads `implemented` on the strength of the DTO shape at `internal/api/dto/queries.go:736`,
  not of a working recommender. The suppression rule its second clause states has no producer until
  R7.1 lands, so that clause is unverifiable in 0.1; the row says so rather than implying otherwise.
  **The review's disposition:** the observation is right and the cell was still claiming a scope no
  ruling had granted, which is `A3's S444`.
- R7.2's and R7.4's rows are `implemented` for the collector halves the rulings name and carry the
  `RecommendationView` half forward to R7.1, which is what both rulings instruct. Nothing in this
  entry re-opens them; both are `validated` here on the instruments above.

### Review (A3) — `fc6881f`, the entry and the code it certifies

**The ordering, first.** `fc6881f` ("docs(impl): write Phase 8's validation entry and fill the
row cell it was missing") was committed with the code review still outstanding. The entry's own
first paragraph says so — "A3 has not reviewed Phase 8, so this is an author's self-assessment
filed in the reviewer's slot" — which is the failure mode recorded at `docs/agents.md:237-238`
repeated rather than a new one, and the policy it inverts is A3's standing policy at
`docs/agents.md:259-260`. (Both cites were `docs/agents.md:214` and `docs/agents.md:236-237` until `22a73ed`,
which is `A3's S445`'s last row: `:214` is A1's `/readyz` sentence and `:236-237` is the
PrometheusRule bullet above the failure-mode one.) It is also why the
row could not promote: `validated` is the word a review earns and the entry correctly refuses it.
Filed as A3's S247. This section is that review; the row cells at `IMPLEMENTATION.md:72` and
`docs/implementation/README.md:28` now name it the way `IMPLEMENTATION.md:71` names Phase 7's, and
the row stays 🔄 with every requirement cell still `implemented`.

**The entry's content, checked.** Its six cite corrections were each resolved against `HEAD` and
all six are right, including the one-line `internal/collector/pooler.go` fix the commit also
carries, which retargets `requirements.md:308` to `requirements.md:94` for the R3.3 text that
comment quotes. Its self-declared count is the one thing in it that is wrong: the entry's own instrument bullet claimed
"121 cites, 0 unresolvable" and named no command, and `CITE_A` (`scripts/check-parity-matrix.py:363`,
the instrument the `path citations` tier uses) parses 128 in this file at `fc6881f` and 128 at
HEAD — the `0 unresolvable` half is correct, the count is off by seven. Corrected in place; both
halves are in A3's S247's row. The correction did not survive its own fix, which is worth recording
rather than hiding: the number it was corrected to, 128, is the checker's `CITE_A` parse of the file,
and the audit the review above ran counts **167** unrevved backticked `path:N` cites in the same file
by a different rule — `CITE_A` also admits form B and the `REV:path:N` form, and the two parsers
disagree about which tokens are cites at all. Neither number is wrong about its own instrument; a
hand-maintained count with no command attached is wrong about both, which is the defect the entry
named and the reason the review above states its command.

**Item 2 — the sixth EventClass (A3's S248, fixed here).** `requirements.md:133` rules that
"the enum gains `EventLogError`, and the count the test pins goes five → six in the same commit
that adds it". The enum at `internal/collector/sink.go:160-178`, the `case` at
`internal/collector/sink.go:184` and the pinned count at `internal/collector/sink_test.go:427` all
still said five, so R5.10's timeline half stayed unimplementable — `internal/collector/logs.go:531`
returns `Events: nil` and has no class to label its parsed-line errors with. Fixed here: the const
added to the block and to the `case`, the test's `want` slice and its `!= 5` moved to six. The
edit is line-count-neutral because `internal/collector/sink.go` carries twelve inbound cites, six
of them at `internal/collector/sink.go:184` and `internal/collector/sink.go:210` in files this commit does not own; the docblock shrank two lines and
one member docblock shrank one, so `type EventClass string` stays at `internal/collector/sink.go:158` and `ValidEventClass`
stays at `internal/collector/sink.go:184`. The docblock's `requirements.md:349` cite is retargeted to `requirements.md:133`
in the same edit — that cite names the §3.2 *Events timeline* row at HEAD and the *R5.10* row at
`b01829f`, the rev `git blame` of the line names, so it never named the R5.9 cell its quoted text
comes from. The test docblock's `requirements.md:348` is A3's S235, closed by this commit.

**Item 3 — the CostCheap enumeration (A3's S249, ruled and closed).** The note's premise about the comment's
contents is right — `internal/collector/collector.go:239-241` enumerates cheap's members as S1,
S3, S4, S5 and S11 and does not name S10 — but the comment is not misclassified, because the spec's
own cost table at `requirements.md:78` enumerates the identical set and omits S10 too: the comment
mirrors the ruling exactly, and adding S10 to it would break the two places that quote it verbatim
(`internal/collector/logs.go:428-439` and `internal/collector/events.go:163-165`). Left alone. The
adjacent defect is real and is in the other direction, and it is stated here in the past tense
because it is closed: at `fc6881f`, `internal/collector/settings.go:162` and
`internal/collector/activity.go:272` both declared `Cost: CostCheap` on `SourceSQL` collectors —
the lines read `Cost: CostStandard` and `Cost: CostExpensive` at `22a73ed`, which is the fix, so
the cites now name the corrected value rather than the defect — the same stale-claim class as the
`open`/`closed` disagreement below it, filed as `A3's S447`,
against a class the spec defines as costing "no SQL round-trip at all" and against the const block
that lists settings under `CostStandard` and activity under `CostExpensive`. Ruled and fixed in the
A3 commit after this section was written; the ruling is in `requirements.md:78` and the row is closed.

**Downstream (A3's S250 — this section said `open`; it is closed, and the section is corrected here).
`IMPLEMENTATION.md:72`'s Phase 8 cell already records the closure — half at `fbbc62b` and the rest at
`5ab4444` — so the two documents disagreed about the same finding for two rounds, and a reader who
read this file concluded work was outstanding that had landed. `A3's S447`. What follows is kept as
the record of what was found, in the past tense. The class vocabulary had four other copies and none
of them moved with the enum: `60cedf8:api/openapi.yaml:6613` and `internal/api/openapi_annotations.go:7064` both rendered
`enum: [phase-transition, k8s-event, fencing, promotion, backup]` under a description that said the
enum *is* the collector's own set, `web/src/api/types.ts:1157` said "R5.9's five signal classes",
and `web/src/pages/EventsTimeline.tsx:146` started a five-entry legend. A2's and A6's files,
reported not edited, per the rule the entry itself applies to `internal/api/events.go:241`. All four
carry `log-error` now, and the four cites above name the pre-fix lines at their pre-fix revs —
`internal/api/openapi_annotations.go:7064` at `22a73ed` reads `"        avgRowsReturned:",`, so the
addresses are right for the finding and wrong for a reader who follows them today.


### Second pass — the S4 reader at `6bea6dc`, and what it did not fix

**Why this section is appended rather than folded into the entry above.** The entry's
own "R5.9's open half" paragraph set the condition: when the S4 reader lands, the row
needs a second review pass and the cell needs a second instrument, because an entry
that graded unreached code would be the author-writes-its-own-certification defect in
a new costume. The reader landed at `6bea6dc`, one commit after this entry was written,
and the entry did not grade it — which is the entry being right. This section is the
second pass, and it is appended rather than merged because the entry certifies a tree
at `22a73ed` and rewriting it would make it certify a tree it never saw. Two sections
at two revs is what R14.2's ordering rule produces when a phase lands in two commits;
one merged section would be one review claiming to have run at both.

**Author, and what was run.** A3, at `6bea6dc` — the tree the S4 reader is in. Every
instrument below was run on a clean detached worktree at that rev with each rc taken
from the one command (`out=$(... 2>&1); rc=$?`) rather than through a pipe, which is
the discipline the entry above states and the one that keeps a `tail`'s rc from being
reported as a build's.

- `go build ./...` **rc=0**, `go vet ./...` **rc=0**, `gofmt -l` over every tracked
  `.go` file **empty**, and `go test ./...` **rc=0** with **15** packages `ok` and
  none skipped-failing. The same four instruments the entry ran at `22a73ed`, re-run
  at the rev that moved them.
- The three live-probe captures read **field-by-field rather than trusted**, because
  the fixture table's `want` values are the claim under test and a test that agrees
  with its own decode proves nothing: `testdata/pg-status/ai-api-gateway__rev-proxy-pg-2__8000.json`
  and `testdata/pg-status/open-webui__open-webui-pg-2__8000.json` each carry
  `lastFailedWAL` `00000004.history` with an RFC3339 `lastFailedWALTime`, and
  `testdata/pg-status/cookbook__cookbook-pg-1__8000.json` carries **no `lastFailedWAL`
  key at all** with `lastFailedWALTime` `-infinity`. The third is the capture that
  decides the rule, and the cell's claim about it is the one worth having checked:
  "nothing failed" is the key's absence, not an empty value, and `internal/collector/instance_status_test.go:42-77`
  rows all three.
- The not-known rule, pinned where it can fail. `TestInstanceStatusCollectNotKnownRules`
  at `internal/collector/instance_status_test.go:204` builds three hand-written
  documents — a time with no anomaly, an anomaly with no time, an anomaly with an
  unparseable time — and each must answer an empty round **and no error**, which is
  the distinction the rule turns on: a collector that omitted the event and reported
  failure would be the R8.7 shape in collector form. The two guards are at
  `internal/collector/instance_status.go:273` and `internal/collector/instance_status.go:279`,
  in the order the fields appear, and `parseEventTime`'s blank-and-RFC3339 test is what
  makes `-infinity` an omission rather than a stamp.
- The target half, which the collector's own test cannot reach. `cmd/pgsi/targets.go:180-188`
  builds one S4 target per instance pod, inside the `if inst.Fenced { continue }` at
  `cmd/pgsi/targets.go:151` rather than beside it, so the fence drops the pod from the
  S4 target as well as the S2 one; the address comes from `kube.StatusURL` over the
  pod IP and not from a hand-built string, and the empty-PodIP path returns `""` which
  `add` rejects. `cmd/pgsi/targets_test.go` pins the address as a **literal** and not by
  calling `statusURL` in the `want`, which is the only way that assertion could fail.
- **The store-bucket question, measured rather than assumed.** Two collectors now emit
  `EventBackup` for one cluster — `internal/collector/inventory.go:443` from the CR's two
  backup timestamps, and the S4 reader from the pod's archiving anomaly — and A1's
  landing message claims the timeline carries both "side by side". That claim is only
  true if the two writes do not overwrite each other, and `PublishEvents` is documented
  as *replacing*. They do not collide, and the reason is a key and not a convention:
  `internal/collector/sink.go:266-268`'s `sinkKey` is `Target.Key()` plus the collector
  name, and `internal/collector/collector.go:445-450`'s `Target.Key()` is the cluster key
  when `Pod` is empty and `ns/cluster/pod` otherwise — so the CR-side pair publishes
  under the cluster target and the S4 half under each pod's. The reasons do not collide
  either: `LastFailedWAL` against inventory's `BackupSucceeded`/`BackupFailed`.
- The cost class and the budget, both counted rather than read off a comment.
  `Cost: CostCheap` at `internal/collector/instance_status.go:210` is right under the
  definition `requirements.md`'s R2.1 cell rules and `internal/collector/collector.go:240-241`
  states, which names S4 inside cheap's set; and the two budget loops skip the new
  collector by source id like the other three non-wire ones, so the measured figure
  stays **25 across twelve collectors** — sixteen registered, four skipped — and
  `cmd/pgsi/budget_test.go:137-141`'s comment now says four rather than three.

**What the pass found in A1's code, and reported rather than edited.** Two things, both
minor, both in A1's pathspec, and neither blocking the row. `A3's S451`: the docblock at
`internal/collector/instance_status.go:177` says `-infinity` is "the value a Go zero time
marshals to", and it is not — `json.Marshal(time.Time{})` is `"0001-01-01T00:00:00Z"` and
`time.Parse(time.RFC3339, "-infinity")` fails — so the wire value is PostgreSQL's
`neginfinity` and not a Go zero. No behaviour turns on it, because `parseEventTime`
refuses the string either way and that is the rule the comment is defending; what turns
on it is the class, which is a comment asserting a mechanism nobody checked. `A3's
S452`: `cmd/pgsi/main.go` carries **three** stale collector-count paragraphs and not the
two A1's own message reported — `cmd/pgsi/main.go:859-860`, `cmd/pgsi/main.go:1464` and
`cmd/pgsi/main.go:1567-1573` — and the third is the one `6bea6dc` made wrong, because
the append below it holds twelve constructors and the paragraph counts ten. A1 fixed the
count at the top of the same docblock ("sixteen collectors when the opener is non-nil
and four when it is nil", both new in `6bea6dc` and both right) and left the sentence
forty lines below it. Both are filed, not fixed, because reviewing a landing and amending
it are different jobs and doing the second hides the first.

**What this pass does not claim.** It does not claim the `/pg/status` decode is complete:
`replicationInfo[]` and `replicationSlotsInfo[]` are not decoded, they are R5.5's
topology source and Phase 7's row, and the file says so and stops. It does not claim the
S4 transport is production-ready either — `GetDirect` skips certificate verification
until R1.8's cluster-server-CA plumbing lands, and the `pods/proxy` fallback R1.7 defines
is not wired because the seam carries a URL and nothing else. Both omissions are stated in
`internal/collector/instance_status.go`'s own header rather than discovered here, which is
the property a review wants and the reason the second pass could be short.

**The row, and the phase.** R5.9 turns `validated` on the instruments above and the cell
at the top of this file says so. **Phase 8 does not turn.** It stays 🔄 on one row and one
flag: R6.4's `--pooler-attribution`, still absent from `cmd/pgsi/config.go`'s flag table
and still with no consumer for `CollectClients`, which is `A3's S443`'s downgrade and has
not been revisited because nothing about it changed at `6bea6dc`. What would turn the phase
is one commit and not two, and the second of the two the entry above named is the one

**Third pass at `bc3c2b7` — the R6.4 re-measurement, and why the phase still does not turn.** This
pass graded one row, and it did so on the tree rather than on A1's landing message. The flag, the
vocabulary and half (a) are real: `serve --pooler-attribution=bogus` exits 2 naming all three
spellings, `config dump` prints the row, `attributeSessions` rewrites before the projection, and
the mutation probe at `A3's S456` shows the mode tests fail when the rule breaks. Half (b) is not
wired and cannot be: `PutDimensionRollups` at `internal/store/rollups.go:371` has no production
caller — `grep -rn PutDimensionRollups --include='*.go' .` returns the definition, docblocks and
tests, and no call outside a `_test.go` file — so the R3.7 route's `dimension_rows` read has no
producer to feed it, and a wiring for (b) would be unexecutable code. The cell stays `in-progress`,
`§5-D22` records the deviation, and the ruling lives in `requirements.md:143`. The phase does not
turn: `bea1a3f`'s entry said the phase turns on the flag alone, and that sentence is now only half
true — the flag landed, the half the flag serves did not. What turns it is one producer landing for
the rollup write path and half (b) being wired onto it.
that stopped being owed.
### Fourth pass — `0d6d472`, the producer's close and the phase's turn

**Why a fourth pass, and why it is appended rather than folded.** The third pass graded one row on the
tree and concluded: "What turns it is one producer landing for the rollup write path and half (b)
being wired onto it." The producer landed three times between that sentence and this one — `734c855`
at the store layer, `3301123` at the seam, `7d8a8e6` at the attachment — and the sentence did not
move. That is `A3's S469`, filed against this file rather than against a slot, because a review that
files stale closings in other people's ledgers owes the same measurement applied to its own. The
pass is appended for the reason the second and third give: each certifies a tree it actually saw, and
a merged entry would be one review claiming to have run at four.

**Author, and what was run.** A3, at `0d6d472`, on a clean detached worktree with each rc taken from
the one command (`out=$(... 2>&1); rc=$?`) rather than through a pipe.

- `go build ./...` **rc=0**, `go vet ./...` **rc=0**, `go test ./...` **rc=0** with **15** packages
  `ok` and none skipped-failing, `gofmt -l` over every tracked `.go` file **empty**. `make lint`
  **rc=0** — which includes `as-built-check`, the tier `A3's S453` found red at `22a73ed`, at
  `457606a` and at `6bea6dc` and recorded as green in this handoff. `bash
  scripts/check-parity-matrix.sh` **rc=0**, `5051 resolved, 0 wrong, 0 unresolvable`.
- The R6.4 flag, re-measured on a binary built from this tree rather than taken from the landing
  message: `go build -o /tmp/pgsi-p8 ./cmd/pgsi`, then `serve --pooler-attribution=bogus` exits 2 —
  but on `auth configuration`, reading `/etc/pgsi/auth/token`, which is a *different* failure and
  proves nothing about the flag. With `--auth=none` the same command exits **2** naming all three
  spellings, `collector: --pooler-attribution "bogus" is not one of "off", "cloudsql" or "pgbouncer"
  (R6.4's value set)`. The first measurement is the one this pass adds: an rc=2 that arrives for the
  wrong reason is an rc=2 that would pass a regression the flag introduced.
- The pgbouncer family counts, re-counted from `internal/collector/cnpgmetrics/registry.go` rather
  than read off the comment the cells quote: **51** `cnpg_pgbouncer_*` entries, of which **16**
  `pools_*`, **12** `lists_*`, **20** `stats_*` and the exporter's own three
  (`collection_duration_seconds`, `collections_total`, `last_collection_error`). Same 51/16/12/20/3
  the first entry measured, so R6.1's and R6.3's cells are right at a rev nine landings later.
- The producer, end to end and by instrument rather than by report. `attachStatementSink`
  (`cmd/pgsi/main.go:1184`) is called from `cmd/pgsi/main.go:965`, inside `runServe`, after the
  registry exists and before the scheduler is built — so the collector the scheduler holds is the
  collector the sink is attached to, which is the property an inline block at that call site could
  not have been tested for. `TestAttachStatementSinkWiresTheRoundIntoTheStore`
  (`cmd/pgsi/main_test.go:661`) runs **two** `Collect` rounds, and the two-round shape is the
  strongest instrument in this round: the rollup is a delta table, R3.3's first rule writes no rollup
  row on a first round, so a single round proves nothing landed and a test that ran one would pass
  against a store that never received a row. The test then reads the delta back through
  `st.Databases` and asserts 150 calls and 1500 ms — 250 minus the baseline's 100 — which is a
  number only a store that both received the rows *and* differenced them correctly can produce.
  `TestAttachStatementSinkGates` covers the two honest "no" answers: the memory profile, where
  `bundle.store` is nil, and the nil-opener registry, where `newRegistry`'s gate registers no SQL
  collectors and `reg.Get(collector.CollectorStatement)` misses.
- The three closures `A3's S458`, `A3's S459` and `A3's S460`, each verified at the rev that closed
  it and each against the measurement the finding filed rather than against the landing's own words:
  the retention DELETE on `query_rollup`'s cutoff plus the eviction day step, pinned by two tests;
  the PK gaining `pod`, pinned by the two-pod batch that used to read back as 90 ms and now stores
  two rows and answers 100 ms; and the `(namespace, cluster, bucket)` batch unit, pinned by the
  collapse test that returns three rows named after three databases under the per-Snapshot call
  shape and one `AggregatedDatabase` row under the write unit.
- One correction the pass made to its own prior row, filed as `A3's S470` beside it. Measuring
  `A3's S467`'s numbers rather than transcribing them found the method lines ten lines wrong in the
  row that filed them and **six** stale cites into `internal/store/rollups.go` across the three route
  handlers — every cite into the store side of the R8.2 rollup routes is off by nineteen lines, not
  the one the handoff named. The file grew and none of the six moved, and the tier grades the citing
  line rather than the target's content, so all six are green.

**What the pass did not re-open.** The nine rows the first entry graded `validated` and R5.9's second
pass graded at `6bea6dc` are not re-graded here. Nothing in the four landings above touches the
pgbouncer collector, the catalogue entries, `internal/collector/bloat.go`, the R7.5 metric pair, the
R7.6 DTO shape, the events watch or the S4 reader, and a fourth pass that re-certified them would be
certifying them a fourth time on the same instruments. The family counts above are re-measured
because they are the one number in those rows that a landing could silently have changed, and they
have not.

**The ruling: the phase turns ⚠️, and the reasoning is the part worth keeping.** R6.4 stays
`in-progress` on half (b) and the phase is not ✅ — but it is no longer 🔄 either, and the difference
between those two cells is the whole question this pass was asked to rule on. 🔄 means the phase's
work is not done. ⚠️ means the work is done and the divergence is recorded. What R6.4(b) waits on is
a source that carries a client address together with R3.2's load columns, and no work in this
repository produces one: `pg_stat_statements` has no address, no application name and no session
axis, `pg_stat_activity` has the address and none of the load columns, and joining them on
`query_id` would attribute a whole minute's delta to whichever session holds the statement at the
sample instant — the mis-attribution R6.4 exists to remove, arrived at from the store's side and
ruled out in R3.7's cell (1) (`A3's S461`). The producer that would feed the route landed, the mode
that would render the key landed, the PK that makes a multi-pod minute correct landed, the retention
rule that keeps the table bounded landed, and the pipeline that runs all of it every round landed.
What is left is a PostgreSQL view that does not exist.

That is `docs/implementation/deviations.md`'s definition of a deviation and not of an in-progress
phase, and it is the same shape Phase 5 and Phase 6a closed in: work complete, the gap recorded, the
follow-up named with the condition that would clear it. `§5-D22` carries it and stays `open` on the
source — the row says plainly that the precondition it filed was wrong, which is the difference
between a deviation ledger and a wish list. The three mirrors move with the primary, which is the
rule this file's own §2 in the handoff learned the hard way: `docs/implementation/README.md`,
`IMPLEMENTATION.md` §3 and `docs/HANDOFF.md` §2 all read ⚠️ after this commit, and the fourth pass
would not be a close if any of them still read 🔄.

**What does not turn.** Phase 7 stays 🔄 on R5.5 and R5.10, which have no producer and no carrier
respectively. Phase 6b stays 🔄 on A6's half. Neither is touched by this pass and neither is a Phase
8 question.

# Phase 7 — System Insights: OS + DB families, summary cards, compare-5, PNG/CSV export + log source

## Status

🔄 In progress. Both of R8.2's system routes are registered and, as of this commit, both
are served by a source that reads real metrics. `0cced62` landed the aggregate —
`internal/api/system.go`, `internal/api/dto/system.go`, `testdata/api/system.json` and that
route's move into `api/openapi.yaml`'s `paths` — and `d72e464` the `{metric}` sibling. This
commit lands task 6: `internal/api/system_source.go` and its test, R5.3's S7 →
`metrics.k8s.io` → degraded-with-a-note sourcing, replacing the `emptySystemSource`.

Reviewed at `0cced62`. The entry below is R14.2's artifact and A3 wrote it against that
commit; this one's own review is pending, and the page half is A4's and stays open. No
deviation rows in [deviations.md](../deviations.md) carry phase `7`.

## Owners

A2 (sonnet). This commit is the Coordinator executing A2's charter while the slot is
vacated (roster §3); the page half stays A4's.

## Task breakdown

| # | Task | Req | File(s) | Status |
|---|---|---|---|---|
| 1 | `GET /api/v1/insights/system` — handler, query spec, sort keys, paging | R8.2 | `internal/api/system.go`, `internal/api/server.go` | done |
| 2 | The fourteen-family vocabulary and the response DTO | R5.2, R5.3 | `internal/api/dto/system.go`, `internal/api/dto/system_test.go` | done |
| 3 | The endpoint's JSON fixture and its byte check | R16.8 | `testdata/api/system.json` | done |
| 4 | The route's `paths` entry, its schema entry, and its removal from the planned list | R8.1b, R14.7 | `api/openapi.yaml`, `internal/api/openapi_annotations.go`, `api/x-planned-paths.yaml` | done |
| 5 | The `{metric}` sibling route — one family's series | R8.2, R5.7 | `internal/api/system_metric.go`, `internal/api/dto/system_series.go`, `internal/api/dto/system_series_test.go`, `testdata/api/system-metric.json` | done |
| 6 | The metrics source: S7, then `metrics.k8s.io`, then degraded-with-a-note | R5.3 | `internal/api/system_source.go`, `internal/api/system_source_test.go` | done |
| 7 | The page: metric-group tabs, summary cards, chart toolbar, compare-5, PNG/CSV | R5.1, R5.5, R5.6, R10.10 | `web/src/pages/SystemInsights.tsx` (A4's) | in progress |
| 8 | Log-source ingestion behind `--log-source=off\|pods-log` | R5.10 | `internal/collector/logs.go`, `internal/collector/logs_test.go`, `cmd/pgsi/main.go`, `cmd/pgsi/config.go`, `cmd/pgsi/targets.go`, `cmd/pgsi/main_test.go`, `cmd/pgsi/targets_test.go`, `cmd/pgsi/activity_source.go`, `cmd/pgsi/activity_source_test.go`, `cmd/pgsi/budget_test.go`, `internal/collector/naming.go`, `internal/collector/naming_test.go` | done |
| 9 | 30-day retention and 1-minute refresh for the system series | R5.8 | store side | not started |

## Requirement → file → status (R14.8)

The eleven ids the §7.2 row at `requirements.md:414` claims — R5.1–R5.8, R5.10, R9.7,
R10.10 — rowed once each. R5.2 now reads `validated`: that is the reviewer's word, and the
evidence behind it is the DTO's ten DB families (`internal/api/dto/system.go:100`) checked
row-by-row against `testdata/api/system.json` and both checked against the route that serves
them. The three `in-progress` cells cannot read `validated` while their page halves are open,
and R9.7's cell stays `implemented` for the reason in its own row and in A3's S230 — the file
it cites publishes a different set of metric names than the fixture it cites beside it.

| Req | Requirement (abridged) | File(s) | Status |
|---|---|---|---|
| R5.1 | Cloud SQL's summary-card set per cluster: CPU P99\|P50, peak connections, TXID utilization, disk utilization, log errors | `internal/api/system.go:83` serves the aggregate the cards read; the cards themselves are R10.10's page half | **in-progress** |
| R5.2 | The ten DB metric families: transactions, tuples, blocks, temp, deadlocks, backends, sizes, age, WAL, checkpoints | `internal/api/dto/system.go:100`, `testdata/api/system.json` | **validated** |
| R5.3 | The four OS families (CPU, memory, disk, network) with S7 → `metrics.k8s.io` → degraded-with-a-note sourcing, and never a blank chart without a reason | `internal/api/dto/system.go:100` names the four; `internal/api/system_source.go:103`'s `SystemOSQueries` carries their PromQL and `internal/api/system_source.go:206`'s `Tier` picks the source, so the API half is written and only R10.10's page half keeps this row open | **in-progress** |
| R5.4 | Database-count guard: Cloud SQL's 500-database collapse and its 50-database `tuple_size` floor, adopted as configurable limits | a page and store rule; the route carries no threshold — `internal/api/system.go:112`'s `SystemQuery` is the shared `ListQuery` | **not-started** |
| R5.5 | Degenerate paths: an empty replication section on single-instance clusters, topology from S4's `replicationInfo[]` | page half, `web/src/pages/SystemInsights.tsx` | **not-started** |
| R5.6 | Chart toolbar parity: drag-to-zoom, Download PNG, Download CSV, and the Prometheus/Grafana deep link built from the panel's PromQL | page half | **not-started** |
| R5.7 | Compare up to 5 instances on one chart, on the R9.3 label contract | `internal/api/dto/system_series.go:112` carries the base set on every series; the chart that consumes it is R10.10's page half | **in-progress** |
| R5.8 | 30 days of system metrics retained and served, with a 1-minute auto-refresh | store side | **not-started** |
| R5.10 | Log-source ingestion behind `--log-source=off\|pods-log` (default off), feeding R5.1's Log errors card | `internal/collector/logs.go` (S10: `ParseLogSource`, the severity parser, `LogsCollector`), `internal/collector/logs_test.go`, and the flag/target wiring in `cmd/pgsi/main.go`, `cmd/pgsi/config.go`, `cmd/pgsi/targets.go` — the card's numeric value has no route yet (A2's half) and the R5.9 timeline half is gated on an `EventClass` ruling | **in-progress** |
| R9.7 | Export the system family: the full R5.2 set plus parsed `cnpg_*` values re-exported under `pgsi_` | `internal/api/promql_catalogue.go:230` publishes the family under `pgsi_db_*` names (`pgsi_db_xact_commit_total` at `internal/api/promql_catalogue.go:231`); the fixture quotes `pgsi_xact_commit` at `testdata/api/system.json:60` — none of the thirteen `pgsi_*` names its `promql` column uses is in that table, A3's S230 | **implemented** |
| R10.10 | The System Insights page: metric-group tabs with R5.6's toolbar per chart, rendering from R8.2's two routes and not from R8.3's | `web/src/pages/SystemInsights.tsx` (A4's), plus this commit's `web/src/api/fixtures.ts:183` | **in-progress** |

## Validation entry (R14.2)

- **Scope, stated as a file list rather than as "Phase 7 reviewed."** The commit under review is
  `0cced62` — 22 files, 1409 insertions, 47 deletions. Seven of the 22 are the phase's Go and
  fixture half: `internal/api/system.go` (238 lines, new), `internal/api/system_test.go` (618,
  new), `internal/api/dto/system.go` (7 changed), `internal/api/dto/system_test.go` (55/5),
  `testdata/api/system.json` (79, new), `internal/api/openapi_annotations.go` (171/1) and
  `internal/api/server.go` (16/1). Two more are A4's and were read only as far as R16.8's
  pairing reaches: `web/src/api/fixtures.ts` (10 added) and `web/e2e/fleet.spec.ts` (1/1). The
  remaining thirteen are the documents R14.7 pairs with a route — `api/openapi.yaml`,
  `api/x-planned-paths.yaml`, `IMPLEMENTATION.md`, `docs/implementation/README.md`,
  `docs/implementation/deviations.md`, `docs/reviews/finding-index.md` and the five
  `docs/implementation/phases/` files — which are in this phase's scope because a route commit
  that leaves them stale is the defect class R14.7 exists to catch, not because A2 owns them.
- **What was checked, and with which instrument.** The gate, run in a detached worktree at the
  rev: `bash scripts/check-parity-matrix.sh` → `rc=0`, with `path citations: 2493 resolved · 0
  wrong · 0 unresolvable · 0 ambiguous · 4 exempt` and `non-md path citations (report-only):
  842 checked · 0 wrong`. The fourteen-family vocabulary: `internal/api/dto/system.go:100`'s
  `MetricFamilies` map holds exactly four OS keys (R5.3's) and ten DB keys (R5.2's), and the
  fixture's fourteen rows carry the same fourteen groups. The route's sort contract:
  `internal/api/system.go:103`'s `systemListQuerySpec` whitelists `group`, `promql`, `value`
  with `group` as the default, and `internal/api/openapi_annotations.go:2573` cites that range
  (`internal/api/system.go:99-106`) for the same claim — the range covers the declaration at
  `internal/api/system.go:103`, so the cite covers what the annotation asserts. The nullable-sort
  fix: `internal/api/system.go:134`'s `sortableNullableFloat` returns a single space for a nil
  reading, and the claim in its docblock — that `|` (0x7C) sorts above every digit, so the empty
  string made a missing reading sort *last* ascending — is arithmetically right (0x20 < 0x2D <
  0x30-0x39 < 0x7C), and `internal/api/system_test.go:421` pins it. The three finding-index
  retargets the commit carried, checked by diffing the three rows against `1c9eb99` and reading
  each new target rather than by arithmetic: S77's `1c9eb99:internal/api/server.go:507-510` is
  `0cced62:internal/api/server.go:515-518`, S157's `1c9eb99:internal/api/server.go:747` is
  `0cced62:internal/api/server.go:762`, S179's `1c9eb99:api/openapi.yaml:4571` is
  `0cced62:api/openapi.yaml:4698` — every pair byte-identical, so the numbers moved and the text
  did not. S77's and S179's *graded* cells are revved (`1b11199:IMPLEMENTATION.md:857`,
  `requirements.md:192`) and S157's carries `this review`, so the first two are graded at the rev
  their rows name and only the third at HEAD — retargeting a frozen row's cite is the move the
  file's own preamble warns against, and here it is the row's *body* prose that moved, not its
  graded cells.
- **Findings.** Three, in A3's S230 (R9.7's row cites a catalogue that publishes a different
  name set than the fixture beside it — the R5.6 deep link built from the DTO's `promql` field
  points at metrics R9.7 does not export), A3's S231 (the commit reflowed `finding-index.md` and
  `IMPLEMENTATION.md` and updated 25 cites while leaving 129 unrevved cites in those files and
  their siblings pointing at lines that no longer hold what they claim), and A3's S232
  (`docs/reviews/finding-index.md:21`'s prose row count, which the file itself declares and no
  tier checks). All three are the review slot's own artifacts, not A2's code; the phase's code
  produced no finding beyond S230.
- **Open set.** R5.1's card set, R5.5–R5.8 and R10.10's page half — every
  one of them gated on A4's page or on the `{metric}` sibling route's series DTO (task 5). The
  R5.3 tier logic is open for a narrower reason: `internal/api/system.go:177` declares
  `SystemSource` with only `emptySystemSource`, so the S7 → `metrics.k8s.io` → degraded chain
  the requirement describes has no implementation to review yet.

| File | Round that read it | Findings filed | Last commit touching it |
|---|---|---|---|
| `IMPLEMENTATION.md` | this review | S231 | `0cced62` |
| `api/openapi.yaml` | this review | — | `0cced62` |
| `api/x-planned-paths.yaml` | this review | — | `0cced62` |
| `docs/implementation/README.md` | this review | — | `0cced62` |
| `docs/implementation/deviations.md` | this review | S231 | `0cced62` |
| `docs/implementation/phases/phase-3.md` | this review | — | `0cced62` |
| `docs/implementation/phases/phase-5.md` | this review | — | `0cced62` |
| `docs/implementation/phases/phase-6.md` | this review | — | `0cced62` |
| `docs/implementation/phases/phase-7.md` | this review | S230 | `0cced62` |
| `docs/implementation/phases/phase-8.md` | this review | — | `0cced62` |
| `docs/reviews/finding-index.md` | this review | S231, S232 | `0cced62` |
| `internal/api/dto/system.go` | this review | — | `0cced62` |
| `internal/api/dto/system_test.go` | this review | — | `0cced62` |
| `internal/api/openapi_annotations.go` | this review | — | `0cced62` |
| `internal/api/openapi_gen_test.go` | this review | — | `0cced62` |
| `internal/api/promql_catalogue.go` | this review | S230 | `02381ba` |
| `internal/api/queries.go` | this review | — | `0cced62` |
| `internal/api/server.go` | this review | — | `0cced62` |
| `internal/api/system.go` | this review | — | `0cced62` |
| `internal/api/system_test.go` | this review | — | `0cced62` |
| `testdata/api/system.json` | this review | S230 | `0cced62` |
| `web/e2e/fleet.spec.ts` | this review | — | `0cced62` |
| `web/src/api/fixtures.ts` | this review | — | `0cced62` |

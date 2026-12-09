# Phase 7 — System Insights: OS + DB families, summary cards, compare-5, PNG/CSV export + log source

## Status

🔄 In progress. The route half landed first: `internal/api/system.go` now serves
`GET /api/v1/insights/system`, its DTO is `internal/api/dto/system.go` with
`testdata/api/system.json` as the checked-in fixture, and the route moved out of
`api/x-planned-paths.yaml` into `api/openapi.yaml`'s `paths` in the same commit — the
pairing R16.8 asks for, where a fixture, a handler and a `paths` entry arrive together
rather than documenting a response nobody serves.

No validation entry exists yet (R14.2): the phase has code but A3 has not reviewed it, so
the entry lands with their pass. No deviation rows in
[deviations.md](../deviations.md) carry phase `7`.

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
| 5 | The `{metric}` sibling route — one family's series | R8.2, R5.7 | needs a series DTO before it can register | not started |
| 6 | The metrics source: S7, then `metrics.k8s.io`, then degraded-with-a-note | R5.3 | `internal/api/system.go:177`'s `SystemSource` has only `emptySystemSource` | not started |
| 7 | The page: metric-group tabs, summary cards, chart toolbar, compare-5, PNG/CSV | R5.1, R5.5, R5.6, R10.10 | `web/src/pages/SystemInsights.tsx` (A4's) | in progress |
| 8 | Log-source ingestion behind `--log-source=off\|pods-log` | R5.10 | — | not started |
| 9 | 30-day retention and 1-minute refresh for the system series | R5.8 | store side | not started |

## Requirement → file → status (R14.8)

The eleven ids the §7.2 row at `requirements.md:414` claims — R5.1–R5.8, R5.10, R9.7,
R10.10 — rowed once each. No cell here reads `validated`: R14.2 makes a validation entry
the reviewer's artifact and Phase 7 has none, so `implemented` is the highest word the
enum allows until A3 reviews the phase.

| Req | Requirement (abridged) | File(s) | Status |
|---|---|---|---|
| R5.1 | Cloud SQL's summary-card set per cluster: CPU P99\|P50, peak connections, TXID utilization, disk utilization, log errors | `internal/api/system.go:83` serves the aggregate the cards read; the cards themselves are R10.10's page half | **in-progress** |
| R5.2 | The ten DB metric families: transactions, tuples, blocks, temp, deadlocks, backends, sizes, age, WAL, checkpoints | `internal/api/dto/system.go:100`, `testdata/api/system.json` | **implemented** |
| R5.3 | The four OS families (CPU, memory, disk, network) with S7 → `metrics.k8s.io` → degraded-with-a-note sourcing, and never a blank chart without a reason | `internal/api/dto/system.go:100` names the four; `internal/api/system.go:177`'s `SystemSource` has only `emptySystemSource`, so the tier logic is still unwritten | **in-progress** |
| R5.4 | Database-count guard: Cloud SQL's 500-database collapse and its 50-database `tuple_size` floor, adopted as configurable limits | a page and store rule; the route carries no threshold — `internal/api/system.go:112`'s `SystemQuery` is the shared `ListQuery` | **not-started** |
| R5.5 | Degenerate paths: an empty replication section on single-instance clusters, topology from S4's `replicationInfo[]` | page half, `web/src/pages/SystemInsights.tsx` | **not-started** |
| R5.6 | Chart toolbar parity: drag-to-zoom, Download PNG, Download CSV, and the Prometheus/Grafana deep link built from the panel's PromQL | page half | **not-started** |
| R5.7 | Compare up to 5 instances on one chart, on the R9.3 label contract | blocked on the `{metric}` route's series DTO | **not-started** |
| R5.8 | 30 days of system metrics retained and served, with a 1-minute auto-refresh | store side | **not-started** |
| R5.10 | Log-source ingestion behind `--log-source=off\|pods-log` (default off), feeding R5.1's Log errors card | — | **not-started** |
| R9.7 | Export the system family: the full R5.2 set plus parsed `cnpg_*` values re-exported under `pgsi_` | `internal/api/promql_catalogue.go` publishes the names the fixture's `promql` column quotes | **implemented** |
| R10.10 | The System Insights page: metric-group tabs with R5.6's toolbar per chart, rendering from R8.2's two routes and not from R8.3's | `web/src/pages/SystemInsights.tsx` (A4's), plus this commit's `web/src/api/fixtures.ts:183` | **in-progress** |

# Parity burn-down — Cloud SQL Query Insights vs pgsql-insights

Tracks every known gap between what GCP Cloud SQL Query Insights provides and what this
repo actually serves, so the remaining work is a number that moves rather than an opinion.

| | |
|---|---|
| **GCP baseline** | `docs/research/cloud-sql-insights.md` — transcribed from the live GCP docs plus the `cloudsqladmin` v1beta4 discovery document, revision `20261107` |
| **Audit date** | 2026-12-22 |
| **Audit method** | Two passes: the GCP capability inventory extracted from the research doc, and the implementation surface audited from source (`internal/api`, `internal/api/dto`, `internal/store`, `internal/collector`, `web/src/pages`, `web/src/components`) |
| **Scope** | Query Insights and its query-side surface. System Insights is tracked only where a gap is query-adjacent. |

Paths are written as plain text throughout. Backticking a `path:N` form mints a graded
citation in the parity-matrix gate, and a stale line number then costs the commit its rc=0;
this file is a tracker, so it cites nothing it cannot keep true.

## Status legend

`open` — not started · `wip` — a slot is on it · `closed` — landed, with the commit named
`deferred` — the spec or the roster puts it outside v1, so it is not burn-down debt

## Burn-down

| Total | Open | WIP | Closed | Deferred |
|---|---|---|---|---|
| 12 | 9 | 0 | 0 | 3 |

Closed / total = **0 / 9** of the in-scope debt. The three deferred rows are excluded from
the ratio on purpose: counting them would let a doc edit look like progress.

## Gaps

| ID | Gap | Severity | Owner | Status | Closed by |
|---|---|---|---|---|---|
| G1 | `LatencyView.p50Ms` / `p95Ms` / `p99Ms` are declared and **always nil** in every served response. The histogram bucket set exists and the R3.9 fallback is specified, but the fallback is the only thing ever served. GCP serves these three percentiles from a real `DISTRIBUTION` in `us` and they are the headline number of the product — and Phase 3, which owns them, is marked done. | critical | A5 | open | — |
| G2 | `internal/store/series.go` selects `SUM(r.calls) AS calls` and `dto.QuerySeriesPoint` has no field for it, so the value is read from SQLite and dropped. The result is no execution-count-over-time series, while the aggregate `timesCalled` exists on the list row. | major | A5 | open | — |
| G3 | `web/src/components/QueryLoadChart.tsx` draws 4 of the 6 series the DTO carries; `lockTimeSeconds` and `ioTimeSeconds` are carried and never drawn. GCP's load graph series are CPU capacity, CPU+CPU wait, IO wait and Lock wait — so the two undrawn ones are exactly the two GCP shows and this one omits. | major | A6 | open | — |
| G4 | `?db=` and `?user=` on the query-detail route are documented in three places (`internal/api/query_detail.go`, `internal/store/detail.go`, `web/src/pages/QueryDetail.tsx`) and implemented in none: the handler reads only `namespace`/`cluster`, and `web/src/api/client.ts` `QueryDetailParams` has only `{fingerprint, namespace, cluster}`. The page computes `db`/`user` and the client discards them. | major | A2 | open | — |
| G5 | `internal/collector/plans.go` never runs `EXPLAIN ANALYZE` automatically — it emits only `MethodExplain` and `MethodPrepareExecute`. Plan samples therefore carry planner **estimates** with no measured per-operation latency, so estimated-vs-actual comparison, which is the point of query decomposition, is impossible. GCP captures via `auto_explain` with `log_analyze`, giving measured latency, rows, cost, shared hit blocks, loops and plan rows. An `--allow-analyze-write` flag already exists from `2b8cf35`. | major | A5 | open | — |
| G6 | `web/src/components/ChartToolbar.tsx` (drag-to-zoom, Download PNG, Download CSV, View in Prometheus/Grafana deep link) is mounted by `web/src/pages/SystemInsights.tsx` only. The Queries and Query Detail pages have no export at all. | minor | A6 | open | — |
| G9 | Five UI-sortable columns in `web/src/components/QueryTable.tsx` — `recommendations`, `pctLoadByQueries`, `avgRowsReturned`, `loadByCPUMs`, `loadByIOWaitMs` — have no matching API sort key in `internal/api/queries.go`, so sorting by them orders only the current page of a paged list. Conversely `fingerprint`, `namespace` and `pgMajor` are API sort keys with no UI column. | minor | A2 | open | — |
| G10 | Gate-graded docblock contradiction: `internal/api/dto/queries.go` and `web/src/components/Sparkline.tsx` both say "all five values per point" while `internal/api/dto/series.go` carries six (`ioTimeSeconds` added by `5668cb3`). `web/src/components/QueryLoadChart.tsx` correctly says six. | minor | A2 | open | — |
| G12 | No `WaitEventTypeView` rollup table. `web/src/components/RollupTable.tsx` serves the Database, User and ClientAddress views only, while GCP's Enterprise-Plus `Wait event types` tab carries avg time in wait, total time in wait, wait event type count and percent load. `WaitEventsChart.tsx` draws the bars but there is no table behind them. | minor | A2 | open | — |
| G7 | `QueryView.recommendations` is always the empty list — the field exists only because R3.2 names the column — and `analyzeLatency` renders a literal gap placeholder. | — | A5 | deferred | R7.1 index advisor is post-0.1 by spec; GCP's own equivalent is Preview and opt-in |
| G8 | No end-to-end trace view. GCP shows a Gantt of spans with span attributes and a Cloud Trace link; there is no span, `traceparent` or Gantt counterpart here. Parity-checklist row 8 names Tempo/Jaeger as the source and no phase owns it. | — | unassigned | deferred | no phase assigned |
| G11 | `web/src/components/ResourceLoadPanel.tsx` renders the *absence* of the Phase 7 resource chart plus R5.3's four degradation sentences, rather than a chart. | — | A2 | deferred | Phase 7 is in progress; this is its own open half, not new debt |

## What closes a row

A row moves to `closed` only when the change is on `main` and its verification ran — a
passing targeted test for G1/G2/G4, a rendered-and-checked chart for G3/G6, a build output
for G5. A docstring change closes G10 and nothing else. Rows are not closed on a report.

## History

| Date | Change | In-scope closed |
|---|---|---|
| 2026-12-22 | File opened from the two-pass audit. 12 rows: 9 open, 3 deferred, 0 closed. | 0 / 9 |

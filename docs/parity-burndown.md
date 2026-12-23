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
| 12 | 0 | 5 | 4 | 3 |

Closed / total = **4 / 9** of the in-scope debt. The three deferred rows are excluded from
the ratio on purpose: counting them would let a doc edit look like progress.

## Gaps

| ID | Gap | Severity | Owner | Status | Closed by |
|---|---|---|---|---|---|
| G1 | `LatencyView.p50Ms` / `p95Ms` / `p99Ms` are declared and **always nil** in every served response. The histogram bucket set exists and the R3.9 fallback is specified, but the fallback is the only thing ever served. GCP serves these three percentiles from a real `DISTRIBUTION` in `us` and they are the headline number of the product — and Phase 3, which owns them, is marked done. | critical | A5 | closed | `9cb9832` — `latencyHistogram` now computes the three from the same sorted slice the buckets are counted from (nearest-rank, not `histogram_quantile` interpolation) and `detail.go`'s `detailPair` copies them into the view instead of leaving them nil. Verified by `TestPercentilesFromKnownDistributions`, `TestPercentileIsTheNearestRank` and `TestQueryDetailServesHistogram`, all passing at `053f0fa`. The other half of the same docblock — what `Sampled` means now that the percentiles are populated — is ruled in `A3's S438`. |
| G2 | `internal/store/series.go` selects `SUM(r.calls) AS calls` and `dto.QuerySeriesPoint` has no field for it, so the value is read from SQLite and dropped. The result is no execution-count-over-time series, while the aggregate `timesCalled` exists on the list row. | major | A5 | closed | `053f0fa` — **closed on the row's wording, not on its widest reading.** The row names two locations and nothing else: `internal/store/series.go` and `dto.QuerySeriesPoint`. Both now hold — the field exists (`Calls int64`, json tag `calls`, not a pointer because `query_rollup.calls` is `INTEGER NOT NULL` with no sentinel to encode) and `point()` assigns it — so the defect as stated, a value read from SQLite and dropped, no longer exists. The web consumer has not taken the field (`web/src/api/types.ts`'s `QuerySeriesPoint`, `envelope.ts`'s `checkQuerySeriesPoint`, four object literals in `web/src/components/QueryLoadArea.test.tsx`), and none of the three is named here: the tracker assigns the web surface to G3, which names `web/src/components/QueryLoadChart.tsx` and is wip. Grading a row by what it says rather than by what a later commit happens to touch is what keeps G4 open for its `web/src/api/client.ts` half while this one closes without a web half. Verified by `TestSeriesPointConversion/every_field` and `TestQuerySeriesJSONFieldNames`, both passing at `053f0fa`; the field also reaches `api/openapi.yaml` and `testdata/api/query-series.json`, both regenerated. The commit is A1's on A5's file — `A3's S439`. |
| G3 | `web/src/components/QueryLoadChart.tsx` draws 4 of the 6 series the DTO carries; `lockTimeSeconds` and `ioTimeSeconds` are carried and never drawn. GCP's load graph series are CPU capacity, CPU+CPU wait, IO wait and Lock wait — so the two undrawn ones are exactly the two GCP shows and this one omits. | major | A6 | wip | — |
| G4 | `?db=` and `?user=` on the query-detail route are documented in three places (`internal/api/query_detail.go`, `internal/store/detail.go`, `web/src/pages/QueryDetail.tsx`) and implemented in none: the handler reads only `namespace`/`cluster`, and `web/src/api/client.ts` `QueryDetailParams` has only `{fingerprint, namespace, cluster}`. The page computes `db`/`user` and the client discards them. | major | A2 | wip | — (Go half in `b42efc4`: the handler trims both off the query string and `QueryDetail` takes all five values. `web/src/api/client.ts`'s `QueryDetailParams` still carries three fields, so the page keeps computing `db`/`user` and the client keeps discarding them — the exact half this row says is broken, and the reason the row cannot close.) |
| G5 | `internal/collector/plans.go` never runs `EXPLAIN ANALYZE` automatically — it emits only `MethodExplain` and `MethodPrepareExecute`. Plan samples therefore carry planner **estimates** with no measured per-operation latency, so estimated-vs-actual comparison, which is the point of query decomposition, is impossible. GCP captures via `auto_explain` with `log_analyze`, giving measured latency, rows, cost, shared hit blocks, loops and plan rows. An `--allow-analyze-write` flag already exists from `2b8cf35`. | major | A5 | closed | `9cb9832` + `053f0fa`. `9cb9832` put the capture in `plans.go`: `planSQLFor` derives the option through `analyzes()` — a SELECT is always analyzed, anything else only with the flag, which is `internal/api/explain.go`'s own rule, so the automatic and the requested path cannot disagree — and the method becomes `dto.MethodAnalyze` whenever ANALYZE ran. That half alone made the row's stated defect false, because a SELECT is now analyzed whatever the flag says. `053f0fa` is what made the flag mean anything on the collector side: `newRegistry` takes `allowAnalyzeWrite` and passes it into `collector.PlanConfig`, where every registry-built sampler had been reading the zero value `false`. Verified by `TestPlanSQLForIsTheTwoCapturePaths`, `TestPlanCaptureAnalyzedClosesByRollback` and `TestPlanConfigValidAndDefaults`, all passing at `053f0fa`. |
| G6 | `web/src/components/ChartToolbar.tsx` (drag-to-zoom, Download PNG, Download CSV, View in Prometheus/Grafana deep link) is mounted by `web/src/pages/SystemInsights.tsx` only. The Queries and Query Detail pages have no export at all. | minor | A6 | wip | — |
| G9 | Five UI-sortable columns in `web/src/components/QueryTable.tsx` — `recommendations`, `pctLoadByQueries`, `avgRowsReturned`, `loadByCPUMs`, `loadByIOWaitMs` — have no matching API sort key in `internal/api/queries.go`, so sorting by them orders only the current page of a paged list. Conversely `fingerprint`, `namespace` and `pgMajor` are API sort keys with no UI column. | minor | A2 | closed | `b42efc4` — the route's vocabulary goes from ten keys to fifteen; the four load columns route through `sortableFloat` beside their siblings and `recommendations` sorts on the count. Verified by `TestQuerySortKeysAreExhaustive` and `TestFindingsSortKeysAreExhaustive`, both passing at `053f0fa`. The three keys with no UI column are untouched by design and the row's second sentence stays true — the fix was never to delete them. How the five keys got declared without duplicating four of them is `A3's S440`. |
| G10 | Gate-graded docblock contradiction: `internal/api/dto/queries.go` and `web/src/components/Sparkline.tsx` both say "all five values per point" while `internal/api/dto/series.go` carries six (`ioTimeSeconds` added by `5668cb3`). `web/src/components/QueryLoadChart.tsx` correctly says six. | minor | A2 | wip | — (`b42efc4` fixed `internal/api/dto/queries.go`; `web/src/components/Sparkline.tsx` still says "all five per point". **The row's own third sentence went false at `053f0fa`**: adding `Calls` moved the struct from six values per point to seven, so `queries.go` now reads seven, `QueryLoadChart.tsx` still reads six, and the file this row credits as correct is now the second wrong one. The Sparkline fix has to write seven, not six.) |
| G12 | No `WaitEventTypeView` rollup table. `web/src/components/RollupTable.tsx` serves the Database, User and ClientAddress views only, while GCP's Enterprise-Plus `Wait event types` tab carries avg time in wait, total time in wait, wait event type count and percent load. `WaitEventsChart.tsx` draws the bars but there is no table behind them. | minor | A2 | wip | — (Go half in `436a3d1`: `dto.WaitEventTypeView` is now a type the package declares, `GET /api/v1/insights/wait-event-types` serves it under R9.13's five sort keys, `testdata/api/wait-event-types.json` is the fixture its wire keys are pinned against, and `api/openapi.yaml` documents the path. `web/src/components/RollupTable.tsx` still serves the Database, User and ClientAddress views only, so the four columns the row names have an endpoint and no table behind them — the exact half the row says is missing, and the reason the row cannot close.) |
| G7 | `QueryView.recommendations` is always the empty list — the field exists only because R3.2 names the column — and `analyzeLatency` renders a literal gap placeholder. | — | A5 | deferred | R7.1 index advisor is post-0.1 by spec; GCP's own equivalent is Preview and opt-in |
| G8 | No end-to-end trace view. GCP shows a Gantt of spans with span attributes and a Cloud Trace link; there is no span, `traceparent` or Gantt counterpart here. Parity-checklist row 8 names Tempo/Jaeger as the source and no phase owns it. | — | unassigned | deferred | no phase assigned |
| G11 | `web/src/components/ResourceLoadPanel.tsx` renders the *absence* of the Phase 7 resource chart plus R5.3's four degradation sentences, rather than a chart. | — | A2 | deferred | Phase 7 is in progress; this is its own open half, not new debt |

## What closes a row

A row moves to `closed` only when the change is on `main` and its verification ran — a
passing targeted test for G1/G2/G4, a rendered-and-checked chart for G3/G6, a build output
for G5. A docstring change closes G10 and nothing else. Rows are not closed on a report.

The three rows closed by this pass were checked against the tree at `053f0fa` rather than
against the commits' own messages: `go test ./internal/store/... ./internal/api/...
./internal/collector/... ./cmd/pgsi/...` exits 0 there, and the named tests were run
individually. That is the difference between this column and a changelog — the row's
verification is the artefact the "What closes a row" rule names, re-run at the tip, not the
commit message's claim that it ran.

## History

| Date | Change | In-scope closed |
|---|---|---|
| 2026-12-22 | File opened from the two-pass audit. 12 rows: 9 open, 3 deferred, 0 closed. | 0 / 9 |
| 2026-12-22 | Review pass over the three commits since the file opened. Closed: G1 (`9cb9832`), G5 (`9cb9832` + `053f0fa`), G9 (`b42efc4`), G2 (`053f0fa`, on a ruling about whether a Go-only row waits for its web consumer). Moved to wip: G4 and G10, each carrying a landed half and an unlanded one; G3 and G6, A4 active. Unchanged: G12 open, G7/G8/G11 deferred. | 4 / 9 |
| 2026-12-23 | Parity row G12's entire Go surface landed in `436a3d1` — the `WaitEventTypeView` type, the route that serves it, its fixture and the regenerated OpenAPI pair — and the row moved from open to wip. It cannot close yet: `web/src/components/RollupTable.tsx` still serves the Database, User and ClientAddress views only, and `web/` was outside that commit's pathspec while A4 and A6 are live in it. The same commit retargeted the citations its line shifts stranded across ten files. | 4 / 9 |

# Shared-buffer hit ratio below 90 %

**Alert:** `PGSICacheHitRatioLow` · **severity:** `warning` · **for:** `30m`
**URL:** `https://github.com/syst-m/pgsql-insights/blob/main/docs/runbooks/pgsi-cache-hit-ratio.md`

> **Provisional metric names.** `pgsi_query_shared_blocks_hit_total` and
> `pgsi_query_shared_blocks_read_total` are not names the spec fixes. R9.4 names the
> aggregate *members* (execution time, rows, shared block hits/reads, lock time) without
> naming the metrics, and these two were authored in the rule set ahead of the phase that
> chooses them — the chart's own header separates this pair from the spec-named rules for
> exactly that reason. They change when Phase 2 picks the real names, and this runbook
> changes with them.

```promql
sum by (namespace, cluster) (rate(pgsi_query_shared_blocks_hit_total[15m]))
  / sum by (namespace, cluster) (rate(pgsi_query_shared_blocks_hit_total[15m])
    + rate(pgsi_query_shared_blocks_read_total[15m])) < 0.9
  and sum by (namespace, cluster) (rate(pgsi_query_shared_blocks_hit_total[15m])
    + rate(pgsi_query_shared_blocks_read_total[15m])) > 0.1
```

## What it means

Cloud SQL's `insights/aggregate` surface reports a shared-buffer hit ratio and R9.4
requires the equivalent in our aggregate family. The ratio is hits over hits plus reads:
how often Postgres found a block already in `shared_buffers` instead of reading it from
disk. Below 90 % means a growing share of query time is spent on physical IO, which
shows up as execution time rising while query counts stay flat.

The rule carries **no denominator clamp**, and that is deliberate. The form it
replaced clamped the denominator with `clamp_min(…, 1)` and claimed an idle
cluster's clamped ratio of 0 "does not fire" — it did: `0 < 0.9` is true, and the
floor is in units of blocks per second, so it understated the ratio by the whole
denominator for any cluster below 1 block/s. A cluster doing half a block per
second at a **98 % hit ratio** reported 0.5 and fired `warning`. Without a clamp an
idle cluster evaluates `0/0` → `NaN`, and a filter comparison drops `NaN`, so an
idle cluster is silently quiet — the correct silence, because there is no ratio to
report on no traffic.

The `and … > 0.1` volume floor (≈90 blocks per 15 m) removes the noise band where
a tiny nonzero denominator lets one missed block swing the ratio to 0 or 1. The
0.1 is an engineering choice, not a measured calibration — real-fleet threshold
calibration is declared unperformed in the chart's rule header and remains so.

Both sides group by `(namespace, cluster)`, so the alert attributes: the summary
renders as `<namespace>/<cluster>`, where the ungrouped `sum()` the rule used to
carry rendered as `/`.

## First three commands

```sh
# The ratio per database, from the metric.
curl -sG <prometheus-url>/api/v1/query --data-urlencode \
  'query=sum by (datname) (rate(pgsi_query_shared_blocks_hit_total[15m]))' | jq .
# The same number straight from Postgres, to rule out a collection artefact.
psql -h <host> -c 'SELECT datname, blks_hit, blks_read,
  round(100.0*blks_hit/nullif(blks_hit+blks_read,0),2) AS pct
  FROM pg_stat_database WHERE datname IS NOT NULL ORDER BY pct LIMIT 10;'
# How big is shared_buffers on this cluster?
kubectl get cluster -n <ns> <cluster> -o jsonpath='{.spec.shared_buffers}{"\n"}'
```

The second command is the one that settles it. If Postgres reports a healthy ratio and
the metric does not, the bug is in our collection (R9.4's per-(cluster, db, user)
rollup), not in the database.

## Common causes

| Cause | How you tell |
|---|---|
| A working set larger than `shared_buffers` | the ratio is low cluster-wide and stable; the classic cause, and the answer is sizing, not tuning |
| One database with a scan-heavy workload | the first command localises it to one `datname` (R9.3's database label) |
| Sequential scans on a large table | correlates with a rising execution time on one fingerprint (R3.7's attribution) |
| A recent `shared_buffers` change | the ratio drops at a timestamp that matches a config change |
| Metric-name drift (provisional) | the metric does not exist at all, so the ratio is `NaN` and the rule goes quiet rather than firing |

## Remediation

Confirm against `pg_stat_database` before tuning anything. A low hit ratio is a sizing
signal — `shared_buffers` or the working set, not a query change — so getting the number
right first is the whole job.

## Escalation

Not paged. It is a 30-minute trend alert on a capacity property, and one of the two
rules in the set whose metric names are not yet authoritative.

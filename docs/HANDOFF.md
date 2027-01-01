# Session handoff

The state of the build as of **2026-12-28**, and the instructions another developer needs
to pick it up. Read the root `agents.md` for the routing, then `docs/agents.md` for the
roster, then `docs/implementation/README.md` for per-phase status. The previous revision
said 2026-12-18; the standing rule at §5 makes the refresh part of every dispatch and
landing, and the file went seven landings deep (`c17aede`, `3139808`, `1d2c7d1`, `f08b3af`,
`17d7938`, `0fe0781`, `09c9e2b`) without one.

| | |
|---|---|
| `refs/heads/main` | The chain in §7. This file is authored in a detached worktree and lands through the push recipe, so it cannot name its own sha — `git rev-parse refs/heads/main` is authoritative. |
| Working branch | `phase-1a-backend` at `f2fc83f` (293 commits behind `main`; it is a historical branch, not the active one — the count was 159 in the 2026-12-18 revision and 271 in the first 2026-12-23 one, and §7 carries the same measure. Both were measured a few commits back from the tip they described. This row is recomputed as `git rev-list --count f2fc83f..HEAD` from inside the commit: 277 at `968faae`, 278 at `50b5bfc`, 279 at `1b00387`, 280 at `4119a6c`, 281 at `84972b1`, 282 at `ef35f03`, 283 at `82fc747`, 284 at the burn-down commit beside the 2026-12-18 refresh, 285 at that refresh `86d8b1e`, 286 at `bc94f0c` (A5, Phase 7's Go half — R5.4's database-count guard), 287 at `57cae7f` (A2, Phase 5 closes), 288 at `cb2f435` (A4, Phase 7's page half), 289 at `0d9026e` (A4, Phase 6b's web half — the commit the 2026-12-23 revision called "here"), 290 at `741f8b9` (A1, Phase 2 closes), 291 at the status-flip commit, 292 at this file's gates-line correction record, 293 here — the number `refs/heads/main` gives once this lands, which is the only reading that is true of the commit that carries it. and the enumeration stops at 293 rather than running to the present, because the count it carries is `git rev-list --count f2fc83f..refs/heads/main` and that command is the only reading true of the commit that runs it — **326 at `2c7fc0f`**, measured here rather than enumerated — and **342 at `09c9e2b`**, measured in the worktree that revision edited — and **352 at `3a4f6e4`**, measured in the worktree this one is cut from, and **356 at `a1ccd72`, 365 at `4fea688`** -- the latter measured in the worktree this revision is cut from and against `refs/heads/main` directly, both returning 365, so the numbers are readings at named revs and none claims to be the last. The eleven between are the seven `a1ccd72..4fea688` chain §7 names plus this file's own revision, and the gap is why the sentence below stops enumerating. An enumeration that names a final value is a claim about a commit that does not exist yet, which is the one-measure-behind error the cell records, and the fix is to stop enumerating rather than to enumerate one further)  |
| Deployed | `pgsi` **v0.1.7**, image `sha256:5fa722ac6540406fd7e4269b5a01099300dab23d38321bd43010f3b5be2bfd5e`, chart `pgsi-0.1.7`, namespace `pgsi` on the k3s reference cluster. Measured on the cluster 2026-12-29 00:24Z: the pod is `pgsi-57fd8677c4-bd4k5`, 1/1 ready, 0 restarts, running that digest, and its container args are `serve --namespaces=cookbook,databases,freeidp,open-webui --listen=:8080 --shutdown-timeout=10s --log-level=info --auth=none --auth-metrics=none --store=sqlite`. **Re-measured 2026-12-31 08:55Z and every element of that sentence still holds** — same pod `pgsi-57fd8677c4-bd4k5`, 1/1 ready, 0 restarts, the same digest on both the Deployment's `image:` and the running container's `imageID`, and the same seven args — and one element is new: `helm -n pgsi list` reports **revision 13, deployed, chart `pgsi-0.1.7`, at 2026-12-29 02:00:45Z**, which is the roll that applied `467554c` and `a1ccd72`. The pod is older than that roll (it started 2026-12-28T23:51:20Z and has not restarted), so **the monitoring fix landed without a pod restart**, which is why the `pgsi_up` series appears in Prometheus at 02:04 that morning while the process behind it is the one that was already running. **The hand-patched arg the previous row named is gone, and the row's larger error was the namespace count, not the patch.** `--namespaces=open-webui` did exist only because the live Deployment's arg list had been edited in place; the live list is now the chart's own render of `config.namespaces`, and that list is **four** entries — `cookbook`, `databases`, `freeidp`, `open-webui` — not the five the previous row quoted. `ai-api-gateway` came out at `08484b3`, which measured `kubectl auth can-i create roles` as `no` for that namespace against the deploying identity and `yes` for the other four: an allow-list entry the deployer cannot write RBAC in is an entry that cannot be deployed at all, so the entry was weakest exactly where it was least verified. The digest is pinned in `chart/values-default.yaml` and `chart/values.yaml` — `a12a402` moved both, and `chart/values-lab.yaml` carries no pgsi `image:` block at all, so it inherits — and rendered into the three `deploy/plain-yaml` goldens. **Re-measured 2027-01-01 11:25Z and this row is one release behind again, in the direction it has always been behind in: `helm -n pgsi list` reports **revision 14, deployed, chart `pgsi-0.1.8`, appVersion `0.1.8`, at 2027-01-01 11:16:00Z**, the Deployment's `image:` and the running container's `imageID` are both `10.10.111.134:5000/frankellis/pgsql-insights@sha256:a847a98d81aec047a3f809019b789a82f3472868d7e53587fdb2c11bd34daa4f`, the pod is `pgsi-6456bddfbb-mkvrv` (1/1 ready, 0 restarts, started 2027-01-01T11:16:01Z), and the seven container args are unchanged. **What the roll actually changed on the cluster is the alert set, and that is the part worth reading.** `kubectl -n pgsi get prometheusrule pgsi` now reads `helm.sh/chart: pgsi-0.1.8` with **both** ratio rules in `adf5d23`'s form -- grouped by `(namespace, cluster)`, un-clamped, and carrying the `> 0.1` volume floor -- where at 2026-12-29 02:00Z's revision 13 both carried `clamp_min(…, 1)`, no grouping and no floor. **`PGSICacheHitRatioLow` has left the active alert set**: it had been firing since 2026-12-29T01:22:54Z on a value of `0e+00`, which is the fabrication `adf5d23` removed, and it is absent from `/api/v1/alerts` at this measurement. Two rules, not one, and `A3's S491` records that a verification checking only the visibly-fabricating rule would have declared the roll complete over a second ratio rule still stale. What the roll did **not** fix is recorded at `§5-D30`: `PGSILockWaitDominant` is live, grouped, un-clamped and floored, and still cannot fire, because its numerator `pgsi_query_lock_time_seconds_total` is not exported -- the rule is now correctly written against a metric that does not exist. Residual pgsi alerts at this measurement, all for `cookbook`/`cookbook-pg` and none of them addressed by the roll: `PGSIClusterUnreachable` firing since 2026-12-29T02:03:56Z and `PGSICollectorErrors` firing since 2026-12-29T02:04:54Z, plus `PGSIPrimaryUnreachable`, whose series restarted at 2027-01-01T11:17:56Z when the roll replaced it. |
| **v0.1.5, an orphan tag, deliberately not reused** | A kaniko build exists at digest `sha256:c0267d643c552457e0f1713dba53375bbd625034679427cb5cc97da54e084b17` — **single-arch amd64, and built from a sha that predates `3139808`, `1d2c7d1`, `f08b3af` and `17d7938`**. Do not pin it and do not roll it: it carries none of those four fixes, and its arch is the §5-D21 deviation again rather than a multi-arch index. **The name was deliberately not reused for the build that did ship.** `v0.1.6` was cut and rolled instead (`13f48af`), so a published tag keeps one meaning: re-pinning `:v0.1.5` to a later build would make the registry's own history assert that the build deployed was the one that never was. The cost of that is a permanent orphan, and the orphan is measured rather than assumed — 2026-12-29, `GET /v2/frankellis/pgsql-insights/tags/list` returns `dev, v0.1.0, v0.1.1, v0.1.2, v0.1.3, v0.1.4, v0.1.5, v0.1.6, v0.1.7` with no `v0.1.8`, and `GET /v2/…/manifests/v0.1.5` returns `Docker-Content-Digest: sha256:c0267d643c55…` with `Content-Type: application/vnd.oci.image.manifest.v1+json` — a single manifest, not an index, so the amd64-only reading holds. Leave it: deleting a tag whose digest someone may have pulled makes that pull unresolvable, and the tag is harmless because no tracked file names it. **One correction to this row's own previous text**: it claimed `grep -rn c0267d643c55` over tracked files returns nothing, which was false on the face of the row that said it — the row names the digest, so the grep returns exactly this row and nothing else. **A fresh multi-arch build is still required before any further pin**, which means a host with buildx for R11.2's index, or the same §5-D21 record again. |
| Live RBAC the chart does not own | Three objects on the reference cluster were created with `kubectl apply` and carry no `meta.helm.sh/release-*` annotation — measured 2026-12-29, all three still present, each carrying only `kubectl.kubernetes.io/last-applied-configuration` — so `helm upgrade` neither updates nor prunes them: **`RoleBinding/pgsi-view` in `cookbook`, `freeidp` and `open-webui`**, each `roleRef: {kind: ClusterRole, name: pgsi}` with subject `ServiceAccount pgsi/pgsi`, and an **unbound `ClusterRole/pgsi`**. Unbound is measured, not inferred: `kubectl get clusterrolebinding` filtered on `roleRef.name == "pgsi"` returns an empty list. The can-i pair reproduces exactly — `kubectl auth can-i list secrets --all-namespaces --as system:serviceaccount:pgsi:pgsi` is **no**, the same call scoped `-n cookbook` is **yes** — so there is no cluster-wide secret access, and the cluster-wide binding the chart would render is gated on `rbac.allNamespaces` (`chart/templates/clusterrolebinding.yaml`). **The row's own conditional has now fired and the cleanup is overdue rather than scheduled**: it said the three bindings "become redundant the moment `f08b3af`'s per-namespace Roles render", and they did render — four helm-managed `Role/pgsi` + `RoleBinding/pgsi` pairs exist, one per allow-list entry. What they add is not a privilege the chart withholds, which is the part worth stating because the previous reading implied otherwise: `chart/templates/_helpers.tpl`'s `pgsi.rules` grants `secrets [get list watch]` in the core group and every per-namespace Role inherits it, so **removing the three `pgsi-view` bindings would revoke nothing the chart does not already grant**. What they do add is a **second, untracked path to the same privilege**, and that is the hazard: an operator auditing who can read secrets in `cookbook` who checks only helm-managed objects finds the chart's grant and stops, and one who checks only `kubectl get rolebinding` finds an object no release owns and no commit records. **Removing them is the coordinator's action, not a slot's**, and it is listed here rather than in a commit message because no commit records it. |
| Live RBAC the chart owns, and the `pods/proxy` `get` that **was** the S4 round's cause | **The previous version of this row is wrong in both halves, and it is the most dangerous sentence this file has carried: both halves are true of nothing on the cluster and the second half points a reader away from the actual cause.** What it said: that a helm-managed `Role/pgsi` in the `pgsi` namespace "has no `pods/proxy: [create]` rule and the chart source does", and therefore that "the missing rule is not what keeps the instance-status round broken". **Measured 2026-12-29, both halves false.** (1) There is **no Role in the `pgsi` namespace at all** — `kubectl -n pgsi get role` returns `No resources found` — because `f08b3af`'s gate closes the release-namespace pair when the allow list excludes that namespace, which it does. The row described an object that the commit it was written beside had already removed. (2) **All four watched namespaces carry helm-rendered `Role/pgsi` and every one of them carries the `pods/proxy` rule**, with byte-identical rules across all four (md5 of `.rules` is `f580c9cf34a1` for `cookbook`, `databases`, `freeidp` and `open-webui` alike), `verbs: ["create"]` before `2120df8` and `["create","get"]` after `a12a402`'s roll, with `3a4f6e4` now rendering `["get"]` in the chart so the next upgrade is the first in this chain to make a rendered value *less* privileged than the live object. There was never a Role missing the rule. **And the missing verb was the cause.** `c9f1384`'s evidence: client-go's `ProxyGet` issues a plain HTTP GET, which the API server's request-info mapping turns into the RBAC verb `get`, so a `create`-only rule authorises none of it and every S4 round 403s — client-go discards the JSON Status body unless it is `text/*`, which is why the 403 was rendered as `unknown (get pods …)` and named no status. `2120df8` added `get`; `a12a402` pinned it as v0.1.7; the cluster rolled. **The before/after on one variable, measured after the roll:** `pgsi_collector_errors_total{collector="instance-status"}` has **no series at all** for `open-webui-pg` or `freeidp-pg`, where before the roll the same collector failed every round on all three clusters. The one cluster that still has an `instance-status` series is `cookbook-pg`, and its text is not an authorization denial: `… via pods/proxy: the server is currently unable to handle the request … [HTTP 503 ServiceUnavailable] (direct https://10.42.3.114:8000/pg/status: … connect: connection refused)` — the `pods/proxy` leg is authorised and the pod is unreachable, which is the network-policy row below and not this one. (3) **The shadowing hypothesis is closed by measurement rather than by argument.** The row's premise was that `ClusterRole/pgsi` "may not match `pgsi.rules`" and so might have been in force instead. The two differ by **exactly one rule** — the `pods/proxy` verbs, `["create"]` in the ClusterRole against `["create","get"]` in the live Role — and the other eight of nine rules are identical as sets. The ClusterRole has zero ClusterRoleBindings, so it grants nothing to anyone and cannot have shadowed anything, and the `pods [get list watch]` rule the row pointed at as the explanation was never in play. **The rule this leaves, and it generalises past RBAC:** a rule that a chart renders into four live objects *and* into an orphan ClusterRole has to be read in all five places before anyone concludes which one is in force — and a row that names an object must first prove the object exists. |
| `cookbook-pg` is unreachable by network policy, and no pgsi change reaches it | Measured 2026-12-29. `kubectl -n cookbook get networkpolicy` lists five; two decide this. **`default-deny-ingress`** has `podSelector: {}` and `policyTypes: [Ingress]` and **no `ingress:` rules at all** — its own `last-applied-configuration` annotation is the whole spec — so every pod in the namespace denies all ingress. **`apps-to-postgres`** selects `podSelector: {cnpg.io/cluster: cookbook-pg}` and admits exactly one rule: source pods labelled `app In [pantry, feast, cookbook-migrate]` on `port: 5432/TCP`. The pgsi pod's labels are `app.kubernetes.io/{instance,name,part-of,version}` and `helm.sh/chart` — it carries **no `app` key at all** — so it matches no admitting selector, and neither does anything else pgsi runs as. **All nine collectors fail there and every one fails as a connection failure, never an authorization failure**: `pgsi_collector_errors_total{cluster="cookbook-pg"}` carries series for `activity` 28, `locks` 28, `instance-status` 25, `statement` 25, `database`/`io`/`replication`/`wal`/`xmin` 20 each, `bloat`/`sequences` 4, `settings` 1, and the log line is `failed to connect to user=cookbook database=postgres: 10.42.3.114:5432 … connect: connection refused`. The database itself is healthy: `cookbook-pg-1` is `1/1 Running` for 11 days at that IP, declaring `containerPort` 5432, 9187 and 8000, so the thing being reached is up and the path to it is closed. Both paths are closed, not just 5432 — the S4 leg above fails on `:8000` with the same `connection refused`. **This is a permanent constraint on the product's coverage, not a bug to retry.** No grant, no chart change, no collector fix and no amount of re-rolling reaches it; the fix is an `app` label the policy admits or a new ingress rule, and both belong to whoever owns the `cookbook` namespace, which is not this repository. Two honesty notes, because the row is a diagnosis and diagnoses get over-read: the observed symptom is `connection refused`, and I did **not** measure whether the CNI drops or rejects a policy-blocked flow — a drop normally presents as a timeout, so the refusal is worth a second look by whoever owns the policy, and it does not change the conclusion, which is that pgsi matches no admitting rule either way. It is also why `pgsi_up{cluster="cookbook-pg",pod="cookbook-pg-1"}` reads `0`: §8's conjunction, working as specified, on an instance whose every source is closed. |
| Release tags | **Five** annotated tags in this repo: `v0.1.0`, `v0.1.1`, `v0.1.2`, `v0.1.3`, `v0.1.4` — `git tag -l` returns exactly those five, the last two dated 2026-12-19 (`v0.1.3` → `85491a6`) and 2026-12-26 (`v0.1.4` → `12d2cc4`). **The previous row said three and asserted "nothing past `v0.1.2` is a tag in this repo", which was true when written and is not now**: it was the same staleness one landing at a time that the Deployed row kept, in the one place the file's own discipline does not reach because no dispatch updates it. `v0.1.6` and `v0.1.7` are image tags in the local registry only, and `v0.1.5` is the orphan described two rows above, so a reader who checks `git tag` and finds five is not looking at three missing releases. Which of the five carry a GitHub Release is **not** measured here and should not be quoted from this row: the previous row's "all with GitHub Releases" was never checked against `gh` by anyone, and a row that asserts an external system's state without reading it is the defect this file spends its length correcting. |
| Observability — what is scraped, and what is alerting | **The previous revision's two rows here said the opposite of the truth, and both are now rewritten rather than annotated, because a row that describes a state that no longer exists is worse than no row.** Measured 2026-12-31 against the reference cluster's Prometheus API and live alert set. **Scrape: working.** `467554c` shipped `release: prom-operator` on the ServiceMonitor and enabled the rule set; `a1ccd72` set `honorLabels: true` on both endpoints; helm revision 13 applied them at 2026-12-29 02:00:45Z. `pgsi_up` returns **8 series** and the PGSI rules are in the rule set, so Phase 4's ✅ is now true of the cluster and not only of the chart. **The label collision, recorded so it is not re-derived:** before `a1ccd72`, Kubernetes SD's injected `namespace` and `pod` labels **overwrote** pgsi's own, because `honorLabels` defaults to `false` and target labels win — destroying two of R9.3's three identity components, so every series carried the *pgsi pod's* namespace and pod and no per-cluster or per-instance series existed to alert on. Verified after: 8 clean series with `(cookbook, cookbook-pg, cookbook-pg-1)` and friends intact, and the stale pre-fix series expired rather than lingering. **The cluster-scoped series carry no `pod` label and that is correct, not a loss** — pgsi exports `pod=""` for them and Prometheus drops empty labels, because a cluster-scoped target has no instance pod. **Alerting, measured rather than recalled:** `PGSIClusterUnreachable` and `PGSIPrimaryUnreachable` **firing critical for `cookbook` only** — the network-policy row below, correct about the data and wrong about the world, and permanently dark until the `cookbook` namespace owner adds an admitting rule; `PGSICollectorErrors` **pending** for `open-webui` and `freeidp` and **firing** for `cookbook`; and `PGSICacheHitRatioLow` **firing with no `namespace` or `cluster` label, cause not established** — another slot owns it and this row records it as open rather than explaining it. **There is no pending or firing primary alert for `open-webui`**, which is the correction §8's plan-sampler subsection and §3's bullets now carry: the `open-webui-pg-1` flap was real, ran 02:08–07:18 on 2026-12-29, and has not recurred in 49 hours of samples, because `pg_stat_statements` is not installed on any of the three clusters and the code path cannot execute (`A3's S481`). |
| Gate | `bash scripts/check-parity-matrix.sh`, pasted verbatim as this commit's `gates:` line — read the rc there, not here: the message tier grades the very message this row sits in, so any number copied into this row goes stale the moment the message changes. `make lint` and `make render-check` used to have no rc to report on this host because `make` was not on PATH; it is on PATH now, and §5 records when, so both run as real targets — `make lint` was **red**, and red long enough to be written down here as green: `as-built-check` returns rc=2 at `22a73ed`, at `457606a` and at `6bea6dc`, failing `Makefile`'s `lint` target on `docs/architecture.md`'s as-built table, which claimed 31 files and 15 tests where git tracks 33 and 16 and whose second row's collector counts `6bea6dc` moved again. The commit that corrects both rows is the first at which the target exits 0, and the class is the one `22a73ed` deleted its two hand-maintained values for: a number no tier reads rots, and a **gate result** no tier reads rots the same way — `parity rc=0` is not `make lint rc=0`, because the parity gate reads no part of the as-built table. `make render-check` exits 0 under the helm CI pins and 2 under the v3.19.0 this host has, a pinning gap §5 records — while §5 still holds that a green `make lint` is not the recipe.  **Re-measured at `0d6d472`, and the red-that-was-recorded-as-green is closed rather than carried:** `bash scripts/check-parity-matrix.sh` **rc=0** with `5079 resolved, 0 wrong, 0 unresolvable`, and `make lint` — which is `vet lint-go openapi-check cardinality-check sha-check as-built-check palette-check dist-check`, and the parity matrix is not in it — **rc=0**. The two are two claims because the parity gate reads no part of the as-built table, and this is the first revision in four that can report both green at the same rev.
| Agents | The cap is **one opus and two or three sonnets, the coordinator session not counted** — the fourth amendment, 2026-12-16, which raises the sonnet side above the single slot the third amendment set. **Two slots were live in the 2026-12-29 round: A3, this revision's author, dispatched for the refresh, and A4, which landed `3a4f6e4` — the chart's `pods/proxy` half of `2ca1eb0`'s spec amendment — while A3 was writing.** A3's dispatch also closed the two rulings the 2026-12-28 round owed; both are prose in §8 and neither is outstanding. Every other slot is idle and none is being resumed. **The row's own lesson applies to itself and is worth stating plainly:** this sentence has named a live slot wrongly in both directions twice, saying "the roster is empty" while spawns were running and then "one slot is live" while a second was committing — so the durable form is the measurement, `git log -1 --format=%h -- <the slot's pathspec>`, and not the list. The claim this row used to carry — "the roster is empty, no slot is live and none is dispatched" — was true of the round it was written in and false of the one that followed it, which is the same staleness §5's standing rule exists to prevent. The count is not written here and should not be: it is the one figure a handoff cannot carry about itself, and `git rev-list --count 741f8b9..refs/heads/main` is the only reading true of the commit that runs it. The six slots' last commits are a per-slot fact this file cannot carry about itself, and the revision that named them by sha was five landings stale the day it landed — `a1-backend` at `741f8b9`, `a2-api-metrics` at `57cae7f`, `a4-frontend` at `0d9026e`, `a5-query-store` at `bc94f0c`, `a6-insights-ui` at `bc57215` — so the durable form is the measurement, not the list: `git log -1 --format=%h -- <the slot's pathspec>` from the rev being described. Measured at `17d7938` that gives `internal/collector` and `internal/store` at `17d7938` (A1), `chart` and `cmd/pgsi` at `f08b3af` (A4), `web` at `c17aede` (A4/A6), `internal/api` at `30af305` (A2, older than every commit in this round), and A3's own last commit before this one at `49605d8` — and the two opus slots are both resumable rather than spawnable because no sonnet holds them. The previous revision named A4 as the one live spawn; that dispatch finished. Like the row above it this one cannot name itself: `git rev-parse refs/heads/main` is authoritative. §4 is the roster; the cap admits a subset of it, and which slots are live is state that §3 carries. **What the next dispatch picks up is named in §3, and it is not a phase**: Phase 8 closed ⚠️ at `0d6d472`, so §3's remaining items are R6.4(b) on a source that does not exist, Phase 7's R5.5 and R5.10, the externally blocked buildx/skill pair — and, as of this revision, **a fresh image build from the final sha before any pin** and **the roll-time RBAC cleanup** the header's four new rows name. None of the five is a dispatch a slot can pick up: three wait on a PostgreSQL view or a Post-0.1 gate, one waits on a host with buildx, and one is a coordinator action on a cluster no slot may mutate. |

**Citation convention in this file.** Every path here is written **without a line number**.
A backticked `path:N` is a graded citation and the parity matrix resolves it on every push,
so a file that cites line numbers has to keep them all true forever. This file is in that
scan set — the checker reads every tracked `.md`, `.yml`, `.go` and `.css` file rather than a
named list — so the rule is enforced here, not merely stated: the one violation the file
carried is visible in the checker's citation count, and removing it is what proves the
sentence above is true rather than aspirational. This file states locations, not offsets, and
therefore mints zero citations.

---

## 1. What exists

**Specification.** `requirements.md` at the root (v0.3.0) is the shell — §4 decisions, §6
deviations, §7 the roster — with the other eight sections decomposed into
`docs/requirements/`. It decomposes Cloud SQL Query Insights + System Insights into
numbered requirements (R1–R16) and maps each to a phase and an owning slot. This is the
contract; the gate grades it.

**Documentation.** `README.md` (product front door), `docs/architecture.md` (the high-level
design, as-built vs target), `docs/ENVIRONMENT.md` (the reference k3s + CNPG cluster),
`docs/research/` (the three research documents), `docs/reviews/` (the two round-1 reviews
plus the v0.3.0 review and the 449-row finding index), `docs/runbooks/` (27 runbooks — the
directory's 28th entry is its own `README.md`, the index, not a runbook),
`docs/compatibility-matrix.md`, `docs/licenses/` (the regenerated license audit), and
`docs/implementation/` (one file per phase, the decisions log, the deviations ledger, the
conventions file).

**Code.** `cmd/pgsi` (the binary), `internal/` — `api` (HTTP handlers + DTOs + OpenAPI
annotations), `collector` (the CNPG/PG collectors + registry + sink), `query` (normalizer,
fingerprints, top-N), `store` (in-memory + SQLite query store, retention, rollups),
`kube` (discovery), `metrics` (the Prometheus export), `pgtest` (the harness) — `api/`
(the OpenAPI document + `embed.go` + the planned-paths manifest), `web/` (the React + TS +
Vite SPA, embedded into the binary via `go:embed`), `chart/` (the Helm chart +
`values-default.yaml` + `values-lab.yaml` + the PrometheusRule + the ServiceMonitor),
`deploy/plain-yaml/` (the rendered golden), `.github/workflows/` (`ci.yml`, `release.yml`,
`dependabot.yml`), `Makefile`, `.golangci.yml`, the root `agents.md` (`960c31a`), `scripts/` (the parity checker, the
OpenAPI checker, the license generator, the pin tool).

**Skills.** `.claude/skills/deploy/` (the nine-step publish-and-rollout script) and
`.claude/skills/spec-implement/` (the spec-tracking and phase-implementation protocol).

## 2. Phase status

The authoritative table is `docs/implementation/README.md`; the root `IMPLEMENTATION.md`
is its shell. Legend: ⬜ not started · 🔄 in progress · ✅ done · ⚠️ done with deviations.

| Phase | Scope | Owner | Status |
|---|---|---|---|
| 0 | Packaging, `go.mod`, Makefile, multi-arch Dockerfile, chart skeleton, CI, license audit | A4 | ⚠️ |
| 1a | Discovery + kube client + `/api/v1/clusters` + `/healthz` + `/readyz` | A1 | ⚠️ |
| 1b | Embedded SPA + Fleet page + the visual-regression harness | A4 | ⚠️ |
| 2 | Collector framework, PG version matrix, the collectors, `/metrics` v1, scheduler budget | A1 | ✅ |
| 3 | `pg_stat_statements` collector, normalizer, query store, top-N API, rollups | A5 | ✅ |
| 4 | ServiceMonitor/PodMonitor, PrometheusRule, cardinality assertion, live scrape | A2 + A4 | ✅ |
| 5 | Full API surface, OpenAPI, auth, the PromQL pair, Cluster Overview page | A2 + A4 | ⚠️ |
| 6a | Active queries, blocking chain, wait events, terminate, their pages | A1 | ⚠️ |
| 6b | Query Insights UI, percentiles, plan capture, tags, load graphs | A6→A4 | 🔄 |
| 7 | System Insights: OS + DB families, summary cards, compare, export, log source | A2 | 🔄 |
| 8 | Pooler insights, bloat/autovacuum/TXID recommenders, events timeline | A1 | ⚠️ |
| 9 | Docs site, runbooks, README, screenshots, lab profile, the release | A4 | ✅ |

Four phases are ✅ — **2**, **3**, **4** and **9** — and **six** are ⚠️ (done with deviations,
recorded in `docs/implementation/deviations.md`): **0**, **1a**, **1b**, **5**, **6a** and **8**. The
remaining two — 6b and 7 — are 🔄. Phase 8 turned at `0d6d472` on the reasoning in
`docs/implementation/phases/phase-8.md`'s fourth pass: R6.4 half (b) waits on a source no work in
this repository produces, which is a recorded deviation rather than open work. Every cell above is A3's ruling; the four
flips the 2026-12-18 revision carried (1a→⚠️, 4→✅, 6a→⚠️, 9→✅) come from the commit that added
S306–S319.

**The two flips this revision carries, and the shape of the defect behind them.** Phase 2 turns ✅
because `741f8b9` closed it. `docs/implementation/phases/phase-2.md` already read `✅ Done (A1)` —
A1 flipped the primary and deliberately left the mirrors, because only this slot may flip a phase
status — so the flip is consistency, not the act that closes the phase. It was verified against the
tree rather than against the phase file's own text, which is the discipline the whole wave has been
running on: gofmt clean, `go build`, `go vet` and `go test` all rc=0 with 15 packages `ok`, the
parity gate rc=0 and byte-identical to `741f8b9`'s own line, all 31 of the phase file's requirement
rows reading `implemented` counted rather than asserted, and the four artifacts the close names
present — `cmd/pgsi/fleet_scaling_test.go` for R13.2, `--metrics-prefix` threaded from the flag
table into the hub's `WithPrefix` for R9.2/R9.3, `cmd/pgsi/enable.go` for R3.15's Go half, and the
sequences, xmin and settings collectors behind R2.10, R5.11 and R3.16.

Phase 5's cell here turns 🔄 → ⚠️, which is a catch-up and not a new ruling: `57cae7f` flipped it
in both other mirrors and missed this one. The defect generalises and is worth more than either
flip. **A phase status has four copies** — the phase file as the primary, then
`docs/implementation/README.md`, the root `IMPLEMENTATION.md` and this table — **and a slot closing
a phase has to move all four or the mirrors disagree.** Phase 2 was found because the dispatch
enumerated the cells by hand; Phase 5 was found only by measuring all four rather than by being
told about two, and the copy that was stale is the one this file's own §2 preamble names as
authoritative. Whoever closes the next phase should read that as the instruction, not as a note.

**Phase 7 does not turn, and the reason is not the pathspec question** this revision also rules on.
Its two open rows are R5.5, whose `replicationInfo[]` topology source has no producer anywhere in
the tree, and R5.10, whose card value `requirements.md`'s own R5.10 row rules has no carrier at all
— "the Phase 8 artefact legitimately has no consumer, and this row names no carrier" — until R5.1's
Phase 7 work names one. Neither is blocked by anything a grant could unblock, so a ratification
could not have flipped it. Phase 8 stays 🔄 untouched: A1's close was Phase 2 only and never
reached it. **Phase 8 turned ⚠️ on 2026-12-26 at `0d6d472`**, and the turn supersedes the ruling this
paragraph carried an hour earlier. `e87834a` ruled it stays 🔄 on R6.4 half (b), blocked on a
*source*; that ruling's reasoning stands and its conclusion did not. `fd83c78` landed the flag,
`734c855` the producer, `3301123` the `SnapshotSink` seam and `7d8a8e6` the attachment that made
the statement-to-store pipeline run, and `ea5fa18` closed the two defects the survey filed beside
the producer — `pod` in `dimension_rollup`'s PK (`A3's S459`) and the table's retention rule
(`§5-D28`). R5.9 validated, half (a) running end to end, and the rollup producer landed: ten of
eleven ids `validated`, and the eleventh blocked on a PostgreSQL view that does not exist. That is a
deviation, not open work, so the three mirrors — `docs/implementation/README.md`, the root
`IMPLEMENTATION.md` and this table — all read ⚠️, which is the rule this section's own Phase 5
paragraph learned: **a phase status has four copies and a slot closing one has to move all four.**

## 3. Open work

**Live now, and the round that ran since the 2026-12-28 revision.** A3 (opus, this slot) only —
the 2026-12-29 dispatch, for the refresh this revision is. **A4 landed `3a4f6e4` while this
revision was being written** — the chart commit that drops the `pods/proxy` `create` verb
`2ca1eb0`'s amendment rules out — so the divergence that commit recorded is closed, and the tip
this file describes is `3a4f6e4`, not the `2ca1eb0` the dispatch named. The 2026-12-28 dispatch's
two rulings were delivered in `bd66b40` and are in §8, so nothing is owed from that round.

**Nine landings sit above `bd66b40`, the refresh this file's previous revision is.** The dispatch
that sent this work named five of them, three more were already above it, and the ninth landed
mid-write. §7's chain has to be the chain, and a chain that stops mid-stack names nothing. None
of the nine opens a phase or flips a cell in §2 — they are fixes, two pins and one spec amendment:

- **`13f48af`** — pin **v0.1.6**, digest `sha256:c8a40b66…`, in both values files, built from
  `bd66b40`. The commit is also where the **`v0.1.5` skip** is decided and recorded: the tag
  already existed in the registry from a build made before `3139808`, never rolled and never
  git-tagged, and reusing a published tag is the mutable-tag hazard. The header's orphan row is
  that decision's ledger entry.
- **`08484b3`** — `ai-api-gateway` out of `config.namespaces`. `make deploy` aborted outright on
  it: `kubectl auth can-i create roles` is `no` for that namespace against the deploying identity
  and `yes` for the other four, and since `f08b3af` the chart renders a Role per allow-list
  entry, so an entry the deployer cannot write RBAC in cannot be deployed. The allow list is
  **four** namespaces now, which is what the Deployed row renders.
- **`5cebc4b`** — `--store="sqlite"` passed the quote characters to the binary and the v0.1.6
  roll CrashLoopBackOffed five times. Helm's `| quote` inside a YAML list item puts literal
  double quotes *inside* a plain scalar rather than making them syntax, so Go's flag package
  received `"sqlite"` with the quotes and `cmd/pgsi` tried to open a database file named that.
  The live Deployment had never shown it because its `--store=sqlite` was an unquoted hand patch.
- **`c9f1384`** — the S4 `pods/proxy` failure is an **authorization denial, not a malformed
  path**. client-go discards a JSON Status body unless it is `text/*`, so a 403 was rendered as
  `unknown (get pods …)` and named no status; the collector now names the status and runs R1.7's
  transport selection in both directions.
- **`2120df8`** — grant `pods/proxy: [create, get]` beside `create`. `ProxyGet` issues an HTTP
  GET, the API server maps that to the RBAC verb `get`, and a `create`-only rule authorises none
  of it, so every S4 round 403'd on all three clusters. **This is the commit that unblocked the
  instance-status round**, and §8's `can-i` subsection is the artefact that hid it.
- **`b07c109`** — `internal/kube/client_test.go` imported `k8s.io/client-go/rest` twice,
  `ST1019`, and `make lint` was **red** at `2120df8`. This is the class §8's as-built bullet
  records arriving by a third route: a landed commit turning `make lint` red while the parity
  gate stayed rc=0, because the parity checker runs no linter.
- **`a12a402`** — pin **v0.1.7**, digest `sha256:5fa722ac…`, in both values files and the three
  goldens, built from `b07c109`. Its message is careful to call the `get` grant "a leading
  hypothesis, not a proven fix", which was right at the time and is now settled: after the roll
  `pgsi_collector_errors_total{collector="instance-status"}` has **no series** for `open-webui-pg`
  or `freeidp-pg`.
- **`2ca1eb0`** — `requirements.md`'s R12.1 and R12.9 amended: `pods/proxy` reads `get`, and
  `create` comes out rather than staying beside it, because nothing in the tree posts, patches or
  deletes through a pod proxy and R12.9 described the grant as a read. The commit records the
  divergence honestly — the shipped grant is `get` plus a `create` the enumeration does not
  authorise — and names A4's chart commit as the resolution. **It also names two claims in this
  file as contradicted by the same measurement and leaves them uncorrected, because HANDOFF was
  not in that commit's pathspec**; both are corrected in the header above, and the more dangerous
  of the two is called out there as such.
- **`3a4f6e4`** (A4) — the chart's half of that divergence, landed while this revision was being
  written: `pods/proxy` renders `verbs: ["get"]`, `create` is gone, the `2120df8` comment that
  had justified keeping it is rewritten rather than left to contradict the requirement it cites,
  and the three goldens regenerate in the same commit. Chart-only, so it takes effect on the next
  `helm upgrade` with no image rebuild and no version bump — which means **the tree and the
  cluster disagree on one verb right now**: the chart renders `["get"]` and the live Role still
  carries `["create","get"]`. That is the intended direction and not a regression, and it is the
  first time in this chain where a rendered value is *less* privileged than the live object, so a
  reader diffing the two should expect the diff to shrink rather than grow.

Five landings sit above the `3139808` the 2026-12-28 revision's prose stopped at, and all five are
that round's fixes rather than phase work:

- **`1d2c7d1`** — the S4 instance-status round reached the instance server. It was wired to
  `kube.Client.GetDirect` where the port table's always-HTTPS `:8000` row says `Get`; the
  collector existed, the target existed, and the round failed on transport. `17d7938`'s message
  measures the symptom: `instance-status` / `inventory` / `k8s-events` error counters climbing
  on the live cluster while both instances exported `pgsi_up … 1`.
- **`f08b3af`** — the chart watched **zero clusters**. The rendered Deployment passed
  `--namespaces=<release namespace>` and no CNPG `Cluster` lives in `pgsi`, so discovery found
  nothing to collect. The user's ruling was per-namespace Roles plus an explicit allow list
  rather than cluster-wide, which is what `config.namespaces` + `roles-per-namespace.yaml` now
  render. The commit also retired `values-default.yaml`'s symlink to `values.yaml` (the §5-D5
  deviation, reversed by measurement rather than by plan) and retargeted six line cites by
  hand because the `+409`-line insertion into `values.yaml` moved every cite below it.
- **`17d7938`** — `UpTracker` had one slot per instance and two or three writers per slot, so
  the exported `pgsi_up` was whichever `Observe` finished last. The slot is now keyed per
  `(instance, Source)` and the render is the conjunction, which is the reading of R9.12 A3
  ruled on the same day — see §8's `pgsi_up` ruling for the reasoning and its consequence.
- **`0fe0781`** (A6) — a fixture payload's alerts were judged against `new Date()`, so a fixture
  stamped 2025 or 2026 rendered every rule as firing. They are now judged at the fixture's own
  instant, and a demo render's unmatched id resolves the row it was handed where a live render's
  stays unresolved.
- **`09c9e2b`** (A4) — the `pgsi.rules` helper's own comment cited its include at a line the
  helper had left and named two of the three templates that include it. Comment-only, but it is
  the commit that closed `main`'s render breakage — §8's render-check bullet is the lesson, and
  it is the reason this file now names `make render-check` as a gate the recipe has to run.

What is left after those five is the queue the 2026-12-28 revision carried, **with one item closed
and two added**:

- **Closed: "a fresh image build from the final sha before any pin."** Two builds shipped above
  it — `13f48af` pinned v0.1.6 from `bd66b40` and `a12a402` pinned v0.1.7 from `b07c109` — so the
  pin is no longer waiting on a build. What is still open is the other half of the same item:
  both are **amd64-only single manifests**, the §5-D21 deviation, and a multi-arch index still
  needs a host with buildx. The kaniko route cannot produce one and no dispatch can.
- **Still open: the roll-time RBAC cleanup.** The header's "Live RBAC the chart does not own" row
  now records that the condition it was waiting for has fired — the per-namespace Roles have
  rendered — so the three orphan `RoleBinding/pgsi-view` objects and the unbound
  `ClusterRole/pgsi` are overdue rather than scheduled. It remains a coordinator action on a
  cluster no slot may mutate.
- **`A3's S480` is re-measured and downgraded from live to latent. The alert that dispatched it is
  not firing.** §8's plan-sampler subsection now carries the four measurements that establish this:
  `pgsi_up{pod="open-webui-pg-1"}` has read 1 in every sample for 49 hours (its 310 zeros are all
  between 02:08 and 07:18 on 2026-12-29), no `PGSIPrimaryUnreachable` is pending for `open-webui`,
  and `pg_stat_statements` is **not installed on any of the three CNPG clusters** — so the collector
  returns its `SetupNotInstalled` state with no error and the code path cannot execute at all.
  **The defect is real, the mechanism is confirmed from the PostgreSQL documentation on all six
  majors, and the fix is gated on R3.15** — the enablement product flow that has never run. Ruled
  in R2.8/R3.2/R3.10's cells and `§5-D29`; the code is A1/A5's. **Do not build against it before
  R3.15 ships**: a change validated on a cluster where the path cannot execute has not been tested.
  Filed as `A3's S481`–`A3's S486`.
- **Closed: the scrape and rule path.** The previous revision's bullet here — and the §8 subsection
  this one now corrects — said the reference cluster's Prometheus loads neither the ServiceMonitor
  nor the PrometheusRule. **It loads both now.**
  `467554c` shipped `release: prom-operator` and enabled the rule set; `a1ccd72` set `honorLabels`
  on both endpoints; helm revision 13 applied them at 2026-12-29 02:00:45Z. Measured 2026-12-31
  against the Prometheus API: `pgsi_up` returns 8 series and PGSI rules are in the rule set. Phase 4's
  ✅ is now true of the cluster and not only of the chart. **What is not closed is the row below**,
  because the label collision `a1ccd72` fixed was destroying R9.3's identity and is not re-derivable
  by anyone who has not read it.
- **Added: the `honorLabels` collision, so it is not re-derived.** Before `a1ccd72`, Kubernetes SD's
  injected `namespace` and `pod` labels **overwrote** pgsi's own, because `honorLabels` defaults to
  `false` and target labels win. That destroyed two of R9.3's three identity components on every
  series: `namespace` became the pgsi pod's namespace (`pgsi`, for every cluster) and `pod` became
  the pgsi pod's name, so `pgsi_up{namespace="pgsi",pod="pgsi-…"}` was the only shape the metric
  had and no per-cluster or per-instance series existed to alert on. Verified after the fix: 8
  clean series, `(cookbook, cookbook-pg, cookbook-pg-1)` and friends intact, and the stale pre-fix
  series expired rather than lingering. **One thing that looks like a loss and is not:** the
  cluster-scoped series carry **no** `pod` label, because pgsi exports `pod=""` for them and
  Prometheus drops empty labels. That is correct — a cluster-scoped target has no instance pod —
  and a reader who counts labels will otherwise file it.
- **Closed while this revision was being written: `make lint` silently graded golden freshness and
  reported it under the wrong target (`A3's S486`).** `Makefile:464-465` were tab-indented recipe
  lines at EOF with only comments between them and the `dist-check` recipe at `:449-450`, so GNU
  make attached them to `dist-check`; `lint` at `:112` depends on `dist-check`, so a stale golden
  failed `make lint` misattributed to `Makefile:448: dist-check`. **Fixed at `46fa608`, which landed
  between this revision's base and its landing** — and it reached the same correction independently:
  the dispatch that filed this named `:462-463`, which are the `##` comment lines, and `46fa608`'s
  own message makes the same point about them without having read `A3's S486`. Where it went further
  is the verification: `make -n dist-check` shows the attachment, but a stale golden with `web:`
  stubbed shows the consequence, `FAIL: deploy/plain-yaml is stale or untracked` under
  `make: *** [Makefile:450: dist-check] Error 1`. Re-verified after the rebase: `make -n dist-check`
  at `46fa608` expands to the `web/dist` check alone. **The line-count-neutrality of that fix is
  what makes this row safe to read** — 491 lines before and after, so no `Makefile:N` cite moved.
- **Open, and not this slot's: `PGSICacheHitRatioLow` fires with no `namespace` or `cluster` label.**
  Measured in the live alert set 2026-12-31 at value `0`. **Cause not established and deliberately
  not explained here** — another slot owns it, and a handoff that guesses at an unexplained firing
  teaches the next reader to trust the guess.

**The previous revision's text, kept because its findings are still indexed — and its roster claim is not.** **The roster is empty** (that sentence was true of the 2026-12-26 round; §3's opening paragraph above is the current state, and the two must not be read together as one claim). No slot is live and none is dispatched, and the close-out pass this revision records is the last of the round: A5's three store-side landings, A1's four wiring landings, and A3's record of both — the closures at `0d6d472`, the Phase 8 fourth pass that turns the phase, and this refresh. Every spawn the previous version named had reported, so none is being resumed. Two of this round's outputs are not phase work and would be lost if they lived only in a commit message: the closure record, and the six stale cites into `internal/store/rollups.go` that measuring one filed row found (`A3's S470`) — reported for A2, not edited, because `internal/api/` is not this slot's pathspec.
Two of this round's outputs are not phase work and would be lost if they lived only in a commit message. **A red gate recorded as green:** `make lint` was rc=2 at `22a73ed`, at `457606a` and at `6bea6dc`, `as-built-check` failing on two rows of the as-built table, and the Gate row above recorded the target as exiting 0 anyway. The parity gate cannot see it, because it reads no part of that table — which is why `parity rc=0` and `make lint rc=0` are two claims and not one (`A3's S453`).
**A red gate recorded as green, and the class it generalises to.** `make lint` was rc=2 at `22a73ed`, at `457606a` and at `6bea6dc`, `as-built-check` failing on two rows of the as-built table, and the Gate row above recorded the target as exiting 0 anyway. The parity gate cannot see it, because it reads no part of that table — which is why `parity rc=0` and `make lint rc=0` are two claims and not one (`A3's S453`). **`make lint` is rc=0 at `0d6d472`**, so the class is closed rather than merely reported, and the gate row above now names the rev rather than the defect.
**Two defects A1 filed and `1f93d98` fixed, kept because the shape recurred.** `A3's S451` — the S4 reader's `lastFailedWALTime` docblock names a serialiser that is measurably not the one that put the value on the wire; no behaviour turns on it, and the row carries the measurement so the next reader need not repeat it. `A3's S452` — `cmd/pgsi/main.go` carried three stale collector-count paragraphs and not the two A1's landing message reported. Both are `fixed` in the index. **The shape they share is the one this round kept finding: a comment that was true when written and is read as current now**, which is why `A3's S466`, `A3's S467` and `A3's S468` are filed against A2's files rather than left for the next reader.
review-slot commits. Phases 5, 6b's web half and 2 are now done in the phase files, and Phase 7 is
half-and-half — its Go half is `bc94f0c`'s and its page half is `cb2f435`'s, with R5.5 and R5.10
still open. Every spawn the previous version named had reported, so none is being resumed; the two
opus slots are both resumable rather than spawnable because no sonnet holds them.
**To resume after an interruption:** read `git log -1 --format=%H` for the tip, then this section; resume a slot that has reported by message rather than re-spawning it, and wait for the notification from one that has not — a running spawn has no result worth guessing at.
**Queued — and the queue changed character on 2026-12-23.** The parity file's in-scope set is empty, so §3 is no longer a list of rows in flight; what is left is work the tracker never carried as in-scope debt. **§5-D21 / R11.2 multi-arch** stays open until a buildx build produces the multi-arch index and the chart is re-pinned to it, which needs a host with buildx — this sandbox has no docker daemon, and the kaniko route builds one architecture, which is what §5-D21 exists to record. **The three deferred rows** — G7 (R7.1's index advisor, post-0.1 by spec), G8 (no phase owns the trace view) and G11 (Phase 7's own open half) — are deferred, not queued: none can be picked up until its owning phase or its spec gate moves. **The deploy skill's missing `make render` step** is recorded in `1a17be7`'s commit message and was never added to the skill's step list; the `~/.claude/skills` directory is read-only from this checkout and the repo's own copy under `.claude/skills/deploy/` carries no `make render` step either, so both halves need a host that owns the skill's authoring tree rather than a slot. **Phase work** — **Phase 8 closed ⚠️ at `0d6d472` — the flag landed at `fd83c78`, the producer at `734c855` + `3301123` + `7d8a8e6`, and what is left of it waits on a PostgreSQL view rather than on a dispatch.** The framing this paragraph used to carry — pooler insights, the bloat, autovacuum and TXID recommenders and the events timeline, four ids — was both too narrow and too pessimistic: pooler insights is R6.1-R6.5 plus R10.11 and all six read `implemented`, and the events timeline's four missing producers are not missing. 6b, 7 and 8 are 🔄 in §2 and none of them is parity debt, which is the distinction the burn-down's closing makes visible: 9 / 9 says the known Query-Insights gaps are gone, not that the phases are done.

**Phase 8 closed ⚠️ at `0d6d472`, and the queue this section carried is empty.** The phase carries eleven ids under requirements.md's §7.2 row for Phase 8, and `docs/implementation/phases/phase-8.md` rows them once each. **Ten read `validated` and one does not**, and the split is the whole of what is left:

- **Ten ids validated.** Nine on the instruments the entry at `22a73ed` names — R6.1-R6.3, R6.5, R7.2, R7.4, R7.5, and R7.6 on a ruling rather than an artifact — and **R5.9 on a second pass at `6bea6dc`**, whose section is appended to the phase file rather than merged into that entry, because the entry certifies a tree at `22a73ed` and rewriting it would make it certify one it never saw. The artifact is the S4 reader: one HTTPS GET per instance pod against the port table's always-HTTPS 8000 row, decoding `lastFailedWAL` and its time and emitting at most one `EventBackup` per round, tested against all three live-probe captures including the single-instance document whose "nothing failed" answer is the key's absence.
- **One id open, on a source and not on work.** R6.4 half (a) is wired and running end to end: the flag registered, `bogus` exiting 2 naming the three spellings (re-measured at `0d6d472` with `--auth=none`, because without it the rc=2 arrives for the auth reason and proves nothing), the pre-projection rewrite at `cmd/pgsi/activity_source.go`, four mode tests. Half (b)'s **producer landed** — `734c855` at the store layer, `3301123` the `SnapshotSink` seam, `7d8a8e6` the attachment that made `PutSnapshots` and through it `PutDimensionRollups` have their first non-test caller — and the three defects filed beside it closed on measurement: `dimension_rollup`'s PK now carries `pod` (`A3's S459`), R5.4's write gate is reachable through the `(namespace, cluster, bucket)` batch unit (`A3's S460`), and the table finally has a retention rule on `query_rollup`'s cutoff (`§5-D28`, `A3's S458`). What half (b) waits on is a **source**: a client address carrying R3.2's load columns. `pg_stat_statements` has no address, no application name and no session axis; `pg_stat_activity` has the address and none of the load columns; and a `query_id` join would attribute a whole minute's delta to whichever session holds the statement at the sample instant, which is the mis-attribution R6.4 exists to remove. R3.7's cell (1) rules the two sourceless dimensions recorded rather than zeroed (`A3's S461`). No store-side wiring produces that source, so this is a recorded deviation and not open work — which is what turned the phase.
- **Blocked, and not by a pathspec.** R7.1 and R7.3, and R7.6's *suppression clause* rather than the row. Not R14.8's `blocked`, which names work a dispatch could unblock. The same Post-0.1 dependency is why the Recommendations route still reads `component: null` in the web route table (`A3's S449`).
- **Ruled this round, and where it lives.** The collector `instance-status` carries a name §3.3's schedule table has no row for, and the ruling is that the name stands and the table gains none — five of the sixteen collector constants have no row, the table is a schedule and not a name registry, and a collector with no row takes its interval from the row naming its source. It is prose in requirements.md's R2.1 cell, not a new id (`A3's S450`), because the taxonomy admits no R17.

**So the restart queue is not Phase 8's.** Three things genuinely remain, and none of them is in-scope phase work:

1. **R6.4(b) on a source.** Needs a PostgreSQL view that carries a client address together with R3.2's load columns. Nothing in this repository produces one and no dispatch can.
2. **Phase 7's R5.5 and R5.10.** R5.5's `replicationInfo[]` topology source has no producer in the tree; R5.10's card value has no carrier until R5.1's Phase 7 work names one.
3. **The three externally blocked items, and two of them are not fixable from a slot.** **§5-D21 / R11.2 multi-arch** needs a host with buildx — this sandbox has no docker daemon and the kaniko route builds one architecture, which is what §5-D21 exists to record. **The deploy skill's missing `make render` step** lives in `.claude/skills/deploy/`, which is writable from this checkout, but the `deep-coder` spec that owns the step does not exist as a tracked file here — `.claude/agents/` holds the six slot definitions and nothing named `deep-coder`. A previous session recorded `~/.claude/skills` as read-only from this checkout; that is true of the *global* skills directory and not of the repo's own copy, so the next session should not re-derive it — read the repo copy, and if the step is genuinely absent from it, the gap is in the repo's skill and is fixable.
Nothing here is the user's approval of anything: the standing authorizations are the push policy and the cap that §5 and §4 record, and every other decision needs asking. **The 2026-12-23 round** is two commits, both A4's: `cb2f435`, Phase 7's page half — the SystemInsights plot, the series half of R8.2's contract, the chart and the powered toolbar, its cites recrawled in one `--all-extensions` pass — and `0d9026e`: the Wait Events page switched to its own route (`GET /api/v1/insights/wait-events` through a page-local `useWaitEventsFetch` under R10.22's hold frame), `WaitEventsResponse` mirrored into the client and its golden imported under R16.8's drift check, the chart reading the rollup's own cells instead of regrouping rows, and Phase 6b's web half closed. Phase 6b was A4's the moment the cap went to six and A6 took the two directories back. The bullets below that follow are the 2026-12-15 round's deliveries, kept as the record of what each slot closed then.
The §2 table is A3's own state rather than a transcription of the other slots' reports — A3 owns the only hand that may flip a phase status or close a finding row — and its commit ruled the four phases above and added the 14 rows S306–S319.

- **A1** — R13.2's fleet artifact landed in `d829a55` under §4-D26, and `2487ab3` adds the
  inventory collector that gives R5.9's four dead event kinds — phase-transition, fencing,
  promotion, backup — a producer, which also repairs the report-only cite the `metrics.prefix`
  commit orphaned in `cmd/pgsi/sink_bundle_test.go`. R9.6's blocker is closed (the `cmd/pgsi`
  assignment landed in `dff8232`) and Phase 1a's validation rows are closed; Phase 8's R5.9 row
  stays A3's to flip, and A1 flags that file's cite for it as stale.
- **A2** — R9.2/R9.3 `metrics.prefix` is **done** and landed in this chain: a `Hub.prefix`
  field, a `WithPrefix` option, a `Hub.Prefix()` accessor, `BuildInfoWithPrefix` with
  `BuildInfo()` delegating to it, and a `RenderContext` threading one resolved value through
  all seven argument-taking renders. Every renderer maps the empty prefix to
  `collector.DefaultPrefix`, so an unconfigured hub emits byte-identical output. The
  `/api/v1/explain` handler is **landed** — `2b8cf35` brought the `--allow-analyze-write`
  flag and the `ExplainSource` type, `5f660ba` the handler itself. Phase 7's half stands.
- **A3** — **delivered**, and the work spans more than its own pathspec. The `Makefile`
  lint-target ruling is filed as S306: the parser counts 40 cited lines above the
  `helm-package` comment, not the 50 the comment claimed, and the `:21 … :317` list it
  carried was hand-typed against a Makefile that ended at :317. The four phase rulings are
  in §2. The 14 rows S306–S319 include one **blocking** finding (S319) and three defects in
  A3's own prior work, all self-reported. S319 is the substantive one: `is_done` compared a
  label against a tuple of glyphs, so it returned False for every glyph and the release
  branch could never read `✅ done` — fixed by making the tuple hold labels, which is the
  only value that site can take. The `Makefile` edit itself sits in A2's pathspec, not
  A3's: comment-only, and it implements a ruling the coordinator commissioned, but the
  roster's pathspec rule does not license it.
- **A4** — the `web/dist` rebuild and the plain-yaml golden regeneration are **done**, and
  both turned out to be defects rather than scheduled work: the goldens still rendered the
  0.1.1 chart after the 0.1.2 bump, which made `make render-check` red — visible in CI only
  once a commit without `[ci skip]` landed — and `web/dist` was three commits behind
  `web/src`, so the published v0.1.2 image embedded a bundle with no R4.7 link in it. Phase
  6b's `web/` half and Phase 8's rendering were **already built** at `75c0b6e` and
  `7531f5e`, not at `02f9cca` — that sha is the v0.1.2 deploy commit, and the phase-6.md
  prose this file said was still unbuilt had already been corrected. R10.17's
  command palette, the last item on its list, landed in `0bc4cb3`, its cite repairs in `f70756e`.
- **A5** — Phase 5's three remaining R8.2 routes: `recommendations` (needs R7.1, Post-0.1 and
  unscheduled) and `explain` (needs A1 + A2 files) stay blocked; `search` **landed** in `33c8834`
  on 2026-12-15. Its Phase 8 ask — the `Events` store method — is closed, and `6217a1a` puts the
  `(namespace, cluster)` pair on the five views this package builds.

## 4. The roster, and how to restart it

The cap is **one opus and two or three sonnets, spawned, with the coordinator session not
counted** (the fourth amendment, 2026-12-16; `docs/agents.md` §1 records all four). That
supersedes the 2026-12-05 rule this file restated until now — four agents including the
session — which itself superseded the 2026-11-22 "6 total, 3 sonnet + 3 opus". Because the
session is no longer counted, "max N" now means **N spawns**, not **N−1**: three or four
processes run, the session plus one opus and two to three sonnet spawns. The roster the table lists is the one the earlier cap
filled:

| Slot | Model | Owns (the commit pathspec) |
|---|---|---|
| Coordinator | sonnet (this session) | runs the push recipe; may commit any path |
| A1 | opus | `cmd/pgsi`, `internal/api/server.go`, `internal/api/dto`, `internal/collector/`, discovery/kube |
| A2 | sonnet | `internal/api/*.go` except `server.go` and `dto/`, `api/`, `internal/metrics/`, `ci.yml`, root `Makefile`, `.golangci.yml` |
| A3 | opus | `docs/agents.md` §3, `docs/implementation/**`, `docs/reviews/finding-index.md`, `IMPLEMENTATION.md`, `scripts/check-parity-matrix.py` |
| A4 | sonnet | `web/`, `chart/`, packaging incl. root `Dockerfile`, docs, `release.yml` |
| A5 | opus | `internal/query/`, `internal/store/`, the `pg_stat_statements` collector |
| A6 | sonnet | `web/src/pages`, `web/src/components` |

The table is the roster, not the running set: the cap admits **four** of the six spawned slots at a time —
one opus and up to three sonnets, which is what the fourth amendment's wording comes to — so which four are
live is state, recorded in §3. **This round the roster is empty** — no slot is live and none is dispatched — and the six sit at the revs their last commits landed on, which §3 names rather than this paragraph: `git rev-parse refs/heads/main` is authoritative and a paragraph that enumerates six revs is stale the moment the seventh lands, which is the error §3's queue paragraph records.
**A slot is a standing role, not a process**, so the roster survives any turn and work resumes by continuing it.

Two ownership axes exist and they are not the same list: a slot's **Now owns** column is the
commit pathspec (who may commit a path), while `requirements.md` §7.2's **Owner** column is
the requirement owner. The practical consequence: **only A3 may flip a phase status or close
a finding row.** A1/A2/A4/A5 produce evidence and route it to A3; they cannot grade their
own work.

**To restart the process on another machine:**

```bash
git clone git@github.com:syst-m/pgsql-insights.git && cd pgsql-insights
git checkout main                      # 02f9cca or whatever main is then
claude                                 # the coordinator session
```

Then, from the coordinator session, spawn the four the cap allows — one opus and up to three
sonnets, chosen from `a1-backend | a2-api-metrics | a3-review | a4-frontend | a6-insights-ui`
(A5 is the second opus and stays unspawnable while the first is live) — with the `Agent` tool,
each in its own detached worktree at main:

```bash
git worktree add --detach /tmp/pgsi-aN-<sha7> <sha>
```

and dispatch each one a task that names its pathspec, its attribution line, and the gate
recipe. To resume a slot that already ran, `SendMessage` to its **task id** — that restores
its context; a new `Agent` call starts a fresh window. The type string is not a send address.

This instruction used to read "spawn the five slots … `subagent_type: a1-backend |
a2-api-metrics | a3-review | a4-frontend | a5-query-store`" — the spawn set of the
2026-11-22 cap, two amendments behind the one in force. `a6-insights-ui` folded into
`a4-frontend` on 2026-12-05 and **un-folded on 2026-12-23**, when A6 took `web/src/components/Sparkline.tsx`
off A4's plate so A4 could keep G3 and G6 — the fold was the answer to a sonnet shortage and the un-fold is
the answer to that shortage ending. All six definitions are in `.claude/agents/` and **one of them is live this
round** — **A4**, the Phase 6b completion and Phase 7's page half — while A3, which the 2026-12-18 revision
left as the live spawn, sits at `86d8b1e` along with the round that revision described: A2's G12 Go surface,
A6's G10 Sparkline half and A4's G3/G6 pair are all on `main`. S367 named the
header's Agents row and §4's cap paragraph; this paragraph was the third instance of the same stale count, which
the finding missed, and the count has moved a seventh time since — four spawns in the first 2026-12-23 revision,
one in the second, none in the 2026-12-18 one, and one in this one.

**Attribution is the committing model's own**, not a fixed string:
`Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>` from an opus slot,
`Co-Authored-By: Claude Sonnet 5.5 <noreply@anthropic.com>` from a sonnet one. A
cherry-pick or amend preserves the authoring slot's line, so a coordinator landing an opus
slot's commit signs it as opus.

## 5. The push recipe and the gate set

**Never commit directly onto a dirty shared tree.** The recipe is: build the commit in a
detached worktree at the target rev, run the gates **inside** that worktree, and push only
on rc=0.

```bash
h=<sha>
git worktree add --detach "/tmp/pgsi-x-${h:0:7}" "$h"
cd "/tmp/pgsi-x-${h:0:7}" && bash scripts/check-parity-matrix.sh   # capture rc
git merge-base --is-ancestor refs/heads/main "$h"                  # ancestry, before pushing
git push origin "${h}:refs/heads/main"                             # unpiped — never pipe it
git update-ref refs/heads/main "$h" <old>                          # CAS: fails if main moved
# Clear the index artefact the update-ref leaves behind, scoped to this commit's own paths.
# Never `.`: a bare checkout reverts every other slot's in-flight work to HEAD. (S404)
git -C <main checkout> show --name-only --format= "$h" > "/tmp/pgsi-x-${h:0:7}.paths"
git -C <main checkout> restore --staged --worktree --pathspec-from-file="/tmp/pgsi-x-${h:0:7}.paths"
git worktree remove --force "/tmp/pgsi-x-${h:0:7}"
```

On a CAS failure, **never force-push**. Rebuild the commit on top of the new main (the
"redo clause") — force-pushing discards whoever moved the ref.

**`<old>` is the ref's value read before the commit is built, not after it** (A3's S404, Ruling 3).
A slot that commits in the shared checkout moves `refs/heads/main` as a side effect of `git commit`, so
reading `<old>` afterwards turns the CAS into `update-ref main "$h" "$h"` — a compare against a value the
commit itself produced, which cannot fail. Building in the detached worktree, as the block above says, is
what keeps the two apart; a slot that commits in place has to read the ref first (or reset it back to the
parent before pushing, which is what `5c0fb31` did) for the assertion to mean anything. **Ruling 4 (`419a799`, this round): the unpiped push on line 203 is the stronger guard — a non-forced push the remote accepts *is* the remote's own compare-and-set, and it checks a ref the local `update-ref` cannot see — so Ruling 3's reason (ii) retires and the worktree stands on reason (i) alone.**

**A commit's tree is not its subject.** `git commit` records the **index**, and a linked
worktree's index can hold a different rev's content than the HEAD it is detached at — so a
commit whose subject names one file can carry eleven paths and silently revert work that had
already landed. This happened: the commit that added the deploy skill's no-docker section also
reverted the two roster commits preceding it, while its own blast-radius line still read "one
file". After committing, and before pushing, compare `git show --numstat --format= HEAD` with
the blast-radius line you just wrote. The parity tier grades that line's presence and shape and
never its truth (the finding index's S341), and it reads only HEAD's message — so while the
commit is HEAD the mismatch passes, and once anything lands above it, it is uncatchable.

**The seven gates** the recipe runs: the parity matrix, `golangci-lint`, `go build`,
`go vet`, `gofmt`, `licenses-check`, `check-openapi`. Two traps:

- `make lint` is **not** the recipe. The root `Makefile`'s `lint` target expands it to `vet lint-go openapi-check
  cardinality-check sha-check as-built-check palette-check` — four checks the recipe skips,
  and the parity matrix is not in it. A green `make lint` is not a green push, and vice versa.
- **The toolchain this file described went stale on 2026-12-16, and A4's push narrowed it.** It
  claimed `make` is not on PATH and that `make lint`, `make render-check`, `make licenses-check`
  and `make deploy` each exit rc=127; `/home/cmux/.local/bin/make` (GNU Make 4.3) and `helm`
  v3.19.0 both appeared that morning, and all four now exit 0 (`make deploy` on a dry run) —
  except `make render-check`, which the Makefile leaves unpinned: 2 on helm v3.19.0, 0 on v4.3.1.
- **`golangci-lint` is not installed here either.** The two paths this file used to name —
  `~/go/bin/golangci-lint` (v1.64.8) and `/tmp/gobin/golangci-lint` (v2.14.0, which exits rc=3
  on a v1 config) — are another host's; neither exists in the sandbox image. Install the
  Makefile's own pin, `GOLANGCI_LINT_VERSION` = v1.64.8, the version `.golangci.yml` is written
  for, into a throwaway `GOBIN` rather than into a shared `~/go/bin` that other slots may own.
- **`make licenses-check`'s missing-binary rc is 1, not 2.** The `return 1` in
  `scripts/gen-licenses.py`'s missing-binary branch is what the "go-licenses is not on PATH"
  cause line prints from. This file said rc=2, so a slot that reads rc=1 reports a mismatch
  instead of recognising the branch it is standing in. (This sentence used to cite the file
  with a line number, which the convention above forbids; the line number is dropped, not
  corrected — it was right.)

**The commit message is itself a gate input.** The final paragraph must be valid git
trailers, which means a `Blast radius:` line (which contains a space and so is not a valid
trailer token) gets its **own** paragraph with blank lines on both sides, and only then
`Co-Authored-By:` + `gates:` as the closing paragraph. The `gates:` line must be the
**literal key pasted verbatim from the checker's own emit** — a prose summary of it is a
claim about the check, not the check. And because the message tier reads commit messages,
the pre-commit emit goes stale the moment your own message adds citations: the working
method is commit → re-run → amend with the emitted line → re-run to confirm a fixed point.

**Refreshing this file is part of the recipe, not a closing act** (the user's standing
instruction, 2026-12-23). Every dispatch and every landing updates the header's Agents row, §3's
live set and §7's chain in the same round — not at the end of a session — because a handoff that
describes a state which no longer exists is worse than none: it gets read as current. The failure
mode is the one this revision fixes. The file said "No spawn is live right now" while four spawns
were running, and three slots had committed files outside their pathspec without flagging it — A2
took two of A5's files and one of A1's, A1 took an A2 and an A5 test file plus two of A4's cite
retargets, and A4 had `docs/reviews/finding-index.md` modified, which is A3's file. `A3's S439`
records the pattern in the index and §3 is where the next session looks for who owns what, so the
two have to agree: `docs/parity-burndown.md` carries row state, this file carries slot state and
the commit chain, and neither gets refreshed without the other in the same commit.

## 6. Deploying

Use the skill: `.claude/skills/deploy/scripts/deploy.sh`. No flag = dry run; `--execute`
runs it. Nine steps: pre-flight → version → source commit → build+publish → digest → pin
the chart → roll out → verify → commit/tag/push. **CI is secondary** — the primary
artifacts are the image in the registry and the pod running on k3s; CI is printed, not run
(`--watch-ci` opts in).

Three things the flags table does not show:

- **`BRANCH` defaults to `phase-1a-backend`.** In a detached worktree
  `git rev-parse --abbrev-ref HEAD` returns the literal string `HEAD`, which never matches,
  so the script falls back to its default and pushes the release to a stale feature branch
  while `main` stays behind. Always run `BRANCH=main .claude/skills/deploy/scripts/deploy.sh --execute`.
- **`CO_AUTHOR` is the only lever on the deploy commit's message.** The stock template emits
  a subject plus a `Co-Authored-By:` line and **no `Blast radius:` paragraph**, which fails
  the S184 tier. Write the paragraph into `CO_AUTHOR` and keep it **unbackticked** — a path
  without `:N` is not a citation, so the prose mints zero graded cites and cannot go red.
- **`--skip-gate`** is the documented remedy when the gate is red for an unrelated reason,
  and the skill requires saying so in the commit message. The deploy commit carries
  `[ci skip]`, so CI never grades its message — verify the skip by running the checker at
  the *new* commit yourself.

## 7. Git state

One branch is local — `main` — and `origin/main` sits at the same rev, which is what the push recipe's CAS `update-ref` guarantees. Measured 2026-12-31 at `a1ccd72` and again 2027-01-01 11:25Z: local `main` == `origin/main` == `4fea688`, and `git rev-list --left-right --count main...origin/main` reads `0 0` both times. The first measurement was true of the rev it named and is nine landings stale of the rev that exists, which is the same one-measure-behind error the working-branch row records; a handoff that carries a rev in its git-state paragraph should carry the rev and the date side by side, or carry only the command. The row above names the rev because the ref moved twice while this revision was being written — `2ca1eb0` when the dispatch was issued and `3a4f6e4` when A4's chart commit landed — which is the reason the recipe reads `<old>` immediately before committing rather than at the start of a session. **And it moved twice more, both of them chart commits, between that measurement and this one.**

**The chain from `46fa608` to `4fea688`**, six links, each verified by ancestry (`git merge-base --is-ancestor`) rather than taken from a landing message. It opens at the commit the previous paragraph names as its own tip and it is the round in which the monitoring path stopped being theoretical: `95cf245` (A3, spec) ruled R2.8/R3.2/R3.10's three statement-collector divergences and recorded that the alert the work was dispatched to chase was **not firing** -- `§5-D29`; `adf5d23` (A4) found the cache-hit alert fabricating its own fires and rewrote **both** ratio rules as grouped, un-clamped and volume-floored; `6a7b549` (A4) retargeted `Alerts.tsx`'s three stale `prometheusrule.yaml` cites and re-transcribed the two rules that rewrite left behind; `b40646b` (A1+A5) landed the per-database fan-out, the `dbid` scope and the decoupling that stopped one `EXPLAIN` error costing a whole round, measured live as two snapshots (`postgres` 44 rows, `open-webui` 250) with no error; `055817f` (A1) removed `specFor`'s vestigial `cfg`; `12eb3b8` (A2) re-grounded the R6.2 ratio clamp's rationale on a precedent `adf5d23` had un-written. Then three more: `d140b80` (A4) rebuilt `web/dist`, which was one web commit stale so the embedded bundle still rendered the pre-`adf5d23` alert expression; `67043ba` (deploy) rolled **v0.1.8**, chart `pgsi-0.1.8`, revision 14 -- which is the first roll since revision 13 to carry the rule changes, and it is the measurement the Deployed row above records; and `4fea688` (A1, R1.1) fixed the untrusted-authority subtest that was resolving the host's kubeconfig, so CI had never actually run that assertion. **The gap this chain closes is the one the 2026-12-29 → 2027-01-01 window left open: three days between `adf5d23` and the roll that shipped it, during which a fabricated alert fired continuously.** §8 carries the rule that closes it.

**The chain from `3a4f6e4` to `46fa608`**, four links, each verified by ancestry rather than taken from a landing message. It is short and it is entirely about the monitoring path, which is why the header's observability rows and §3's bullets were two landings stale: `5b52a03` (A3, the handoff refresh that found the RBAC row pointing away from the cause and four more rows stale — the row that filed `A3's S480`'s scrape-gap half as still open) → `467554c` (A4, **the reference cluster never selects pgsi**: the chart now ships `release: prom-operator` and the rule set is enabled, which is the commit that put `pgsi_up` into Prometheus for the first time in 37 days) → `a1ccd72` (A4, `honorLabels: true` on both monitor endpoints — the scrape that `467554c` opened was destroying R9.3's instance identity on every series, because `honorLabels` defaults to `false` and Kubernetes SD's injected `namespace`/`pod` won). **Helm revision 13 applied both at 2026-12-29 02:00:45Z**, which is why the `pgsi_up` series in Prometheus starts at 02:04 that morning and why every measurement of the scrape path before that instant is a measurement of an empty vector. **And a fourth link landed between this revision's base and its landing:** `46fa608` (the `Makefile` EOF block attached to `dist-check`'s recipe — `A3's S486`, fixed by a slot working the same finding from the dispatch side, independently of the row). **`git rev-parse refs/heads/main` is authoritative for whatever sits above it**, including the commit that carries this paragraph.

**The chain from `bd66b40` to `3a4f6e4`**, nine links, each verified by ancestry rather than taken from a landing message. §3 carries what each one did; this is the order and the shape, newest last: `13f48af` (pin v0.1.6, and the decision to skip the `v0.1.5` name) → `08484b3` (`ai-api-gateway` out of the allow list — a deployer permission boundary, not a cluster fault) → `5cebc4b` (Helm's `| quote` inside a YAML list item put literal double quotes into the `--store` flag value) → `c9f1384` (the S4 `pods/proxy` failure named as an authorization denial) → `2120df8` (`pods/proxy: get` granted — **the commit that unblocked the instance-status round**) → `b07c109` (a duplicate import that had `make lint` red at `2120df8`) → `a12a402` (pin v0.1.7) → `2ca1eb0` (R12.1/R12.9 amended: the subresource reads `get`) → `3a4f6e4` (A4, the chart's half: `create` comes out). **Two of the nine are the shape §8 keeps recording**: `b07c109` is a landed commit turning `make lint` red while the parity gate stayed rc=0, and `3a4f6e4` is a chart change whose goldens had to regenerate in the same commit or `make render-check` would have gone red — the wiring gap §8's `render-check` bullet describes, closed by the author rather than by a gate.

**The chain from `0d6d472` to `09c9e2b`**, each link verified by ancestry and by gates rather than taken from a landing message. The five A3 landings that closed the 2026-12-23/26 round (`49605d8` → `89f621f` → `059628a` → `12d2cc4` → `5e8f6bf`) are the deploy chain, not phase work, and the middle two are the image story the header's rows carry: `059628a` is the build **v0.1.4 was running** until `13f48af` pinned v0.1.6, and `12d2cc4` is the kaniko pin of it that also carries the note that it is 91 commits behind main at the time it was cut. From there the chain is six fixes and three docs commits, newest last:

- `d82d5d4` (A1) — the direct transport verifies, and the CA question that went with it.
- `625a5e9` (A3) — `9fa6cce` invalidated twelve graded cites and the gate saw one; the class `A3's S474` records, and the reason the content tier's blast radius is specified in §8 rather than assumed.
- `4ce9337` (A3) — R2.5 named a schema that does not exist; the cell now says "resolved, not named", and no fifth state was minted.
- `2b3c3f8` (A4) — a fixture renders only where fixture mode asked for it, and a failed fetch says so (R10.22).
- `c17aede` (A4) — the merged bundle was a splice of two builds, not a build.
- `3139808` (A1 + A5) — `pg_stat_statements` is an extension, not a schema: `A3's S471` closed and `A3's S472` narrowed. This is the fix for the wrong-schema query the two rows above measure.
- `1d2c7d1` (A1) — the S4 instance-status round wired to `kube.Client.Get` rather than `GetDirect`.
- `f08b3af` (A4) — the chart's `config.namespaces` allow list, the per-namespace Roles, and the RBAC that follows them.
- `17d7938` (A1) — `UpTracker`'s per-`(instance, source)` slots and the conjunction on render, under the R9.12 reading ruled in §8.
- `0fe0781` (A6) — fixture alerts are judged at the fixture's own instant rather than at `new Date()`, so a 2025/2026 fixture payload no longer renders all-firing, and a demo render's unmatched id resolves the row it was given while a live render's stays unresolved (R10.26, R10.5, R10.10).
- `09c9e2b` (A4) — the `pgsi.rules` helper's comment cited its own include at a line the helper had left, and named two of the three templates that include it; it now names all three and says which one matters once `config.namespaces` is set. **This is the commit that closed `main`'s render breakage** — see the render-check bullet in §8.

**Then `bd66b40`, the handoff refresh that carried the 2026-12-28 revision** and the base of the chain above — which is the one commit in that position the chain it opens cannot name about itself, so `git rev-parse refs/heads/main` is authoritative for whatever sits above the newest link here.

**The chain before `0d6d472`, kept because it is the record of how that rev was reached.** Every link was verified by ancestry and by gates rather than taken from a landing message: `30af305` (A5, `dimension_rollup`'s PK description gains `pod` — the four comments predate `A3's S459`'s column) → `6b3c0f1` (A5, the three `rollups.go` cites land on the assertions they name) → `f0ecd7c` (A5, the retention log line renders every `PurgeReport` field) → `7d8a8e6` (A1, `attachStatementSink` — the wiring A5's three landings reported and left unowned, and the first non-test caller `PutSnapshots` has ever had) → `ea5fa18` (A5, `pod` joins `dimension_rollup`'s PK, `A3's S459`, and retention finally deletes the table, `A3's S458`) → `3301123` (A5, the `SnapshotSink` seam and `PutSnapshots`) → `734c855` (A5, R3.7's dimension producer over the `(namespace, cluster, bucket)` batch unit, `A3's S460`) → `786f6a5` (A3, R3.7's producer contract ruled — the write half, and two of its four dimensions have no source, `A3's S461`) → `408077f` (A3, the survey that filed `A3's S457`-`A3's S462`) → `bc3c2b7` (A3, the third pass on R6.4) → `e87834a` (A3, the R6.4 ruling: half (a) measured, half (b) blocked on a write path with no producer, `§5-D22` filed) → `457606a` (A3, Phase 8 reviewed at the tree rather than at the entry) → `0d6d472` (A3, **this round's close-out**: `§5-D28` closed and `§5-D22` narrowed, the five closures recorded at the revs that closed them, and `A3's S463`-`A3's S470` filed) → **and the handoff refresh that carries this paragraph**, which is the one commit the chain cannot name about itself, so `git rev-parse refs/heads/main` is authoritative.
The historical chain from `76b9b84` forward — `76b9b84` → `b5fc481` → … → `968faae` → `50b5bfc` → `1b00387` → `4119a6c` → `84972b1` — is superseded by the chains above and is not re-listed here: a handoff that carries two chains names neither, and the one a reader acts on is the one that ends at `main`.

**And the two sentences this paragraph used to begin with are broken, filed rather than patched.** The old first line ended mid-clause — "…which is what the push recipe's CAS" — and the next line restarted the same clause ("push recipe's CAS `update-ref` guarantees."), so the paragraph began with a fragment that resolves to nothing and repeats itself; a third line ("five rows below are remote-only refs") was an orphan with no subject, left when a sentence above it was edited. All three are now gone and the paragraph reads as prose, because the file's own §5 rule is that a handoff describing a state that no longer exists is worse than none, and a sentence that cannot be read is a weaker version of the same defect. `A3's S475`.

Five of the six refs the table below lists are remote-only
(`refs/remotes/origin/*`, no local counterpart), so the sentence this replaces — "Every
local branch is pushed" — now describes exactly one branch and says nothing about the five
labels the table goes on to enumerate. The remote also carries refs the table does not list
(the Dependabot branches and `docs/industry-landscape`); the table's subject is the
project's own branches, not everything the remote holds. What each listed ref is:

| Branch | Rev | What it holds |
|---|---|---|
| `main` | — | The live branch. The push recipe keeps the local ref and `origin/main` equal through a CAS `update-ref`, so neither drifts without the other. |
| `phase-1a-backend` | `f2fc83f` | The historical working branch, **352** behind `main` measured at `3a4f6e4`, the tree this revision is cut from (`git rev-list --count f2fc83f..HEAD`; the ref's value once this commit lands is one more, which is why the number names its rev rather than standing alone) (the same measure as the header's, `git rev-list --count f2fc83f..refs/heads/main`, recomputed from inside this commit — the cell and the header agree at 293 here, where the 2026-12-18 revision had the cell at 271 against a header reading 279, which was the same drift in two places rather than two measures). Superseded; kept for the record. |
| `pre-split-backup` | `b43fbdf` | A pre-split snapshot. Its two commits are both content-present on `main` — `b43fbdf` patch-identical, `4e10ed4` re-committed as `3c18f45` + `362e8d3` (documented at `docs/agents.md`'s over-inclusion rule). Kept as the backup its name says it is. |
| `a4-s261-s266` | `a9b591f` | A label on a commit already in `main` (0 commits ahead). |
| `push-a4` | `e0c88e9` | A label on a commit already in `main` (0 commits ahead). |
| `push-a5` | `701bc44` | A label on a commit already in `main` (0 commits ahead). |

Worktrees are per-task and transient, not a standing inventory, and listing them here is
what made the last two inventories wrong: six paths were named and the main checkout was
described as being on `phase-1a-backend`, while the branch had already moved to `main`. The
durable half is the rule, not the list — one detached worktree per slot at
`/tmp/pgsi-<slot>-<sha7>`, created at the rev the commit is cut from, and collapsed the
moment its commit lands: `git worktree remove --force <path>`. A detached worktree is a
checkout, not a rev — `git rev-parse --abbrev-ref HEAD` there returns the literal string
`HEAD`, which is what breaks the deploy script's branch detection (§6).

### Gates-line corrections, re-measured at each rev rather than inferred

Two commits in the 2026-12-23 wave carry a `gates:` line that does not describe their own
tree, and neither the gate nor the author's own re-measurement caught either, because the
gate grades the tree and never compares a *landed* message against a fresh run — it returns
rc=0 both ways. The landed messages are not edited for one stale reference, which is A2's own
precedent in this same chain: `4e2cd46` corrected the row's sha while leaving `b5af04a`'s
message spelling the pre-rebase one. The correction is recorded here instead, in the doc that
carries the chain.

**`57cae7f` (A2, Phase 5 closes) — one clause stale.** Its line closes `blast radius 33
scanned, 33 present, 0 defects, 7 exempt`. A fresh run of the parity checker at that exact
rev emits **`34 scanned, 34 present, 0 defects, 6 exempt`**. Its other seven clauses are
correct and were measured at that rev.

**`cb2f435` (A4, Phase 7's page half) — four clauses stale, and the wave's worse instance.**
Its `gates:` line is **byte-identical to `0d9026e`'s**, its own child: the later commit's
measurement spliced into the earlier commit's message. Against a fresh run at its own rev it
misstates path citations (4626 claimed, 4617 true), non-md path citations (1597 claimed,
1582 true), the message tier's cite count (103 claimed, 91 true), and the blast radius
(36/36/0/4 claimed, 35/35/0/5 true). `0d9026e` is correct, and those four figures are
`0d9026e`'s.

The census over the wave's five commits, each re-measured in its own clean detached worktree
rather than argued from a neighbour: `bc94f0c` correct, `57cae7f` one clause, `cb2f435` four
clauses, `0d9026e` correct, `741f8b9` correct and byte-identical. So the claim that `57cae7f`
was the wave's only stale line was wrong, and wrong in the direction that matters — the
second instance is the one that misstates four clauses rather than one.

**The third instance, and the first that inflates: `010f3cf` (A3's own, the `A3's S450`-`A3's S454` round).**
Its `gates:` line carries `path citations 4862 resolved`; a fresh run of the same script at that
exact rev emits **4859**, still `rc=0`, and every other clause matches. The direction is the
novelty: `57cae7f` and `cb2f435` wrote stale-*low* or neighbour-*high* figures, this one wrote a
count three *higher* than its own tree holds. Which tree 4862 described cannot be reconstructed
from the repository — the candidates are a run against a dirty worktree whose extra cites did not
survive the commit, or a run before the final edit that removed them — and that is the point: the
line was recorded without being re-measured against the tree the commit actually carries. The
correction is recorded here rather than amended into the landed message, for the same reason as
`57cae7f` and `cb2f435` and under the same precedent (`d72ffec` → `436a3d1`): the recipe forbids
force-pushing a landed commit to fix a stale reference. Three instances in one wave, one of them
this slot's own, is the pattern worth more than any single row: **a gates line is a measurement of
a tree, and every one of the three was a measurement of a tree that no longer existed by the time
the commit landed.** The mitigation is the one §8's blast-radius bullet already states — run the
gate after the commit exists, splice, amend, re-run to a byte-identical fixed point — and all
three instances predate that rule being followed strictly.

**The mechanism, which is not the obvious one.** The blast-radius tier walks the last forty
messages reachable from `HEAD`, so its `scanned / present / exempt` counts are a property of
the *window*, and a commit is in that window only once it exists. `57cae7f`'s figures are
byte-identical to its parent `bc94f0c`'s, which is the signature of a gate run *before* the
commit was made: the cite tiers read the working tree, which already held the commit's
content, while the history tiers could not see the commit at all. Recomputing the tier's own
exemption rule over the window at each rev gives 33/33/7 at `bc94f0c`, 34/34/6 at
`57cae7f`, 35/35/5 at `cb2f435`, 36/36/4 at `0d9026e`, 37/37/3 at `741f8b9` — each new
commit adds one graded message and evicts one exempt one, until the exemptions run out. The
effect is visible on this round: `741f8b9` reads 37/37/3 and the status flip that follows it
reads 38/38/2, and the number moves again with every commit after that.

The rule this leaves is one sentence, and it is the whole of both defects: **the gate must be
run after the commit exists, not before.** `gates: PENDING`, commit, run, splice, amend,
re-run to a byte-identical fixed point. The re-run is not ceremony — it is the only run whose
history tier sees the commit it is grading, which is why the fixed point has to be reached
after the commit and not before it.

**The shared checkout is a hazard, and the rule for it is not "clean it up".** The checkout at
`/home/cmux/workspace/git/pgsql-insights` is on `main` at the tip and carries **82 dirty entries**,
classified by blob hash rather than by eye — every on-disk file hashed and compared against the
candidate revs it could plausibly be reverting to. The split is **45 / 35 / 2**, not the 43 / 37 the
dispatch that sent this work carried:

- **45 are pure reversions.** Their on-disk content is byte-identical to `0d9026e`, so against the
  tip they read as *deleting* the code that landed at and after it — Phase 2's collectors, `cmd/pgsi`
  and the metrics prefix. A blanket `git add -A && git commit` there reverts a landed phase.
- **35 carry third content** — matching no rev the file has ever had on `main`, so they are neither a
  reversion nor a forward state. They are the residue of interrupted runs or unlanded third-party
  edits, and they concentrate in `web/src/components/` and the `docs/implementation/phases/` records.
- **2 are staged deletions of files that exist at the tip** — `web/src/components/SystemMetricChart.tsx`
  and its test, the component `cb2f435` landed as Phase 7's page half. These are the worst of the
  three: `git add -A` would not merely revert Phase 2, it would **remove Phase 7's chart from the
  tree**, and a subsequent build would fail on an import rather than look wrong.

The rule that follows. **The 45 are safe to restore against the tip's own paths** — for each one,
`git checkout refs/heads/main -- <that path>` recovers the landed state and destroys nothing, because
its on-disk content is already a superseded rev. **The 35 and the 2 are not, and need owner
reconciliation before anyone touches them.** The roster is empty, so the standing inference is that
they are interrupted-session residue rather than live work — but that is a **ruling, not an
assumption**, and it is recorded as one here rather than acted on: the third-content entries
include files in `web/` that A4 owns and phase records that A1, A2 and A4 all touch, so a
`git checkout .` or a blind `git checkout <tip> -- <every dirty path>` would clobber whatever a
half-finished edit was doing. The cheapest correct next move is to diff the 35 against the tip path
by path, ask the owning slot which of them is its work, and discard only what no slot claims. **No
blanket operation over this tree is safe, in either direction, until that reconciliation has
happened.**

**These figures are a measurement of a moving tree, and the counts moved once already while this
paragraph was being written.** The first pass recorded the checkout at `741f8b9` with 80 entries
split 43 / 35 / 2. The push that landed this file's own four commits advanced the tip, and the count
is now 82 split 45 / 35 / 2. Two entries were added and they are not third-party work: they are
files *this round's own commits* changed, which were clean when the first pass measured them and read
as dirty the moment the tip moved past them. Nothing about the rule changed — the classes are
defined by *which rev the content matches*, not by a count — and the two are as safe to restore as
the other 45, since their on-disk content is simply the rev their own commit replaced.

The lesson is the one §7's gates subsection exists to record: **a figure quoted from a measurement
is true of the rev it was measured at, and a paragraph that names a rev and a count goes stale the
moment the tree moves.** Quote the classification rule and re-measure the counts rather than
quoting the counts alone, which is why the rule above is written against `refs/heads/main` and not
against a sha.

## 8. Known gotchas

The failure modes that have actually cost time on this repo, in one place. The two rulings the
2026-12-28 round owed were **delivered**, both as prose in this section rather than in a commit
message — the `pgsi_up` conjunction reading, in the first subsection, and the D-log question in
the `D`-numbered-logs subsection — which is the point: a ruling that lives only in a commit
message is a ruling the next session re-derives and gets a different answer from.

### `pgsi_up` is a conjunction, and the harshness is the spec working

**Ruling (A3, 2026-12-28, on `17d7938`'s reading of R9.12): confirmed, and the implementation
matches the text it rested on.** R9.12 says the family is `pgsi_up{namespace,cluster,pod,instance_role}`,
"one series per discovered instance, `1` when our last collection round for that instance
succeeded, `0` otherwise", and adds that the label set carries the full R9.3 set *including
`pod`* so that "a per-instance alert and a per-cluster one are both writable". Three things
follow from that sentence and none of them is optional:

1. **The series is per instance, and the value is a single boolean.** There is no `source` label
   and no per-source series, so a round that fails for any reason on the instance has to make
   that one boolean `0`. `17d7938` therefore made no contract change and had none to make: the
   label set, the series set and the HELP text are untouched, and only the derivation of the
   value moved — from "whichever `Observe` happened to land last" to a rule the requirement
   already states.
2. **"Last collection round for that instance" is one round over the instance's sources, not one
   per source.** The pre-fix code's shape is the proof: a last-writer-wins slot cannot answer
   "did the round succeed" when two or three concurrent targetSets write the same slot, because
   the answer it returns is a property of goroutine scheduling. A conjunction is the only
   aggregation that gives the slot a deterministic value at all, so the question is not whether
   to aggregate but *how* — and `or` would have inverted the meaning ("any source worked"),
   which is not what "our last collection round … succeeded" reads as.
3. **`0` covers the discovered-but-not-yet-collected instance**, which is what makes the
   chart's primary alert fire on a fresh pod. `Track` rebuilds the series set from discovery and
   carries an existing row forward, so the series exists before any round completes and reads
   `0` until one does.

**The consequence, stated before the roll rather than after it, and under the alert's real
name.** The chart ships **`PGSIPrimaryUnreachable`** — `pgsi_up{instance_role="primary"} == 0`,
`for: 5m`, severity `critical` — and **`PGSIClusterUnreachable`**,
`min by (namespace, cluster) (pgsi_up) == 0`. Both are `critical` and both are
`pgsi_up`-driven, so both inherit the conjunction. Eight Go comments and tests name the first
one `PGSIPrimaryDown`, which the chart does not ship (`A3's S478`); the expression they quote is
correct, the name is not, and an operator who greps for it finds nothing. once `1d2c7d1`'s rewiring is
deployed, `open-webui-pg-1`'s S4 slot no longer latches a failure it never really had, so the
per-instance series should come back to `1` there; while any source really is failing — the
cluster-scoped `inventory`/`k8s-events` case `17d7938`'s message names — the instance reads
`0` and the chart's primary alert fires. **That firing is R9.12's semantics
doing its job, not a regression, and it is not to be "fixed" by loosening the conjunction.**
Two operators need to know it in advance: a `critical` alert can now fire because *one*
collector on the instance is broken, and the cluster-scoped rule reads
`min by (namespace, cluster) (pgsi_up)`, so one bad instance drags the whole cluster's value to
`0` and fires the cluster alert with it. The remedy is not a metric change: the chart has no
per-source up family, so "which collector broke" is answered by
`pgsi_collector_errors_total{collector,cluster,namespace}` and by `PGSICollectorErrors`, not by
`pgsi_up`. If a
future round wants per-source granularity it is an R9.12 amendment — a new label, a new series
set, and every PromQL in `chart/templates/prometheusrule.yaml` retyped — and the taxonomy
admits it as a cell amendment, not as a new id.

**The one place the harshness is arguably too harsh, recorded so it is not discovered later.**
S4 (`GET https://<pod>:8000/pg/status`, `docs/requirements/architecture.md`'s data-sources
table) is not reachable on every CNPG pod: the `:8000` status server has been present on the
reference cluster's pods and is the source R5.5 and R5.9 name, but a deployment where the
instance manager does not expose it makes *every* instance of that cluster read `0` and every
primary alert fire, with nothing about the pod actually broken. R9.12 does not say whether a
source that cannot exist for this deployment counts as "observed", and the honest reading of
"our last collection round … succeeded" is that it does not — a round that was never scheduled
for this pod is not a failed round. That is a question for the next round that wires
per-cluster source capability, and the answer to write down when it is ruled is a *per-pod
source set*, not a per-source label.

### The checker's content tier, and the four things it does not grade yet

**`grade_cite` is stricter than it reads, and the `chart/values-default.yaml:349` case is not
evidence that it is lenient about content.** Form A's content tier has been in the checker since
`A3's S257`: a cite whose grammar binds a claim to it — a cite immediately followed by a
backticked parenthetical holding the symbol it names, or a cite immediately preceded by a
backticked span naming it — has to have that string somewhere in the cited lines, and the tier
fails otherwise. What it does not
grade is the other three quarters: `claims` is `()` for a cite the grammar binds to no claim,
which is the measured majority (2388 of 3164 form-A cites at the rev S257 landed, and the tree
has grown since). `chart/values-default.yaml:349` is one of those: the sentence is "The file has
a second `repository:` at `chart/values-default.yaml:349` (the curl sidecar) that a whole-file
`sed` would also rewrite", and the parenthetical does not *follow* the cite — it follows the
quoted `"repository:"`, a few tokens earlier — so `CLAIM_ADJ` finds no adjacent string and no
parenthetical binds, `claims` is empty, and the cite was graded on offsets alone. The line at
`:349` was a comment ("Escape hatch: arbitrary extra manifests rendered verbatim under this
release"), non-blank, so it passed. `f08b3af` retargeted it to `:407`, which is
`repository: curlimages/curl`, and that is the fix the sentence always needed.

**The ruling: do not tighten the grammar, and the reason is a measurement rather than a preference.**
The content tier's granularity is fixed by its design — a *per-cite* exemption table keyed
`(citing file, cited path, "start-end")`, one row silencing the content check for that one cite
while still grading its offsets — so any widening has to be able to name the cites it newly
fails. Four versions were measured against HEAD (`17d7938`) over the whole tracked tree, each
counting (token, cite) pairs the version would newly grade and how many of those the cited line
does not in fact contain:

| Version of the rule | Pairs it would newly grade | Of those, cites it would fail at HEAD |
|---|---|---|
| any backticked literal earlier on the line binds the next cite | 2568 | 433 |
| …restricted to a literal and a cite inside one clause | 970 | 271 |
| …restricted further to a dotted or key-shaped literal joined to the cite by a linking phrase (`at`, `is`, `in`) | 60 | 27 |

The third is the version worth building and even it is not clean: of its 27, nineteen sit in
`docs/reviews/finding-index.md` rows that are **frozen at the rev they name** by this index's own
rule, and several of those are correct rows that *quote a wrong cite in order to file it* — this
section's own `A3's S474` row is one, its sentence names
`chart/values-default.yaml:349` and the tier passes it, because the row is describing the defect.
A gate that failed those would be failing the registry that records the class.

- **So: no change to `grade_cite`, and no new failing tier.** Widening `CLAIM_ADJ` to admit prose
  is the tempting move and the wrong one for the reason `A3's S391` and `A3's S401` each paid for
  once — `CLAIM_ADJ`'s guard rejects any candidate containing a space, which is exactly why prose
  never binds, and admitting it makes the tier fail correct cites for the shape of how they were
  written. The measurements above say the same thing for every syntax-only alternative: there is
  no version of "this token belongs to that cite" that a regex can draw, because the relationship
  is semantic.
- **What to do instead, and it costs nothing:** put the cite *immediately after* the literal when
  the sentence quotes one, so the existing adjacent shape binds it and the tier grades it. That is
  a prose discipline, not a checker change, and it is the only fix that needs no exemption table.
- **If a detector is still wanted, make it report-only.** A lint that prints
  "quoted literal + linking phrase + cite, literal absent from the target: N" with N measured at
  **27** at HEAD, excluded-by-default for `docs/reviews/finding-index.md`, would have caught this
  class without ever being able to turn a correct tree red. That is the same tiering the non-md
  path citations already use ("baselined", reported not failed), and it is the shape a checker in
  this repo should take when it cannot yet be strict without being wrong.
- **Whatever is done to the md tier has to be mirrored into the message tier or it is decorative.**
  `check_commit_citations` calls the same `grade_cite` and the same `claims_for`, so the tiers
  cannot drift in *behaviour* — but the *exemption* tables are separate (`CONTENT_EXEMPT` for
  the tree, `MSG_CITE_EXEMPT` keyed by sha for messages), and a new content rule can pass the
  tree and fail forty landed messages at once. Those messages are not amendable; they are
  ancestors of HEAD. So the order is: measure, widen, measure again, and only then decide whether
  the newly-failing message cites need exemption rows or the rule needs to be narrower.
- **And the checker must be able to fail after the change, which is the part that has gone wrong
  before.** A tier that passes because it found nothing is indistinguishable from a tier that
  found nothing to check. The mutation test is to retarget a known-good cite at a non-blank,
  unrelated line in the shape being graded and confirm the gate goes red; `625a5e9` and
  `f08b3af` each had to do that by hand. A3's own tooling failed this test once — the parity
  parser printed `mismatches: 3` and exited `0` — which is the same report-without-enforcing
  class this slot files in other people's code, and the reason the rule is written down here.

**The second half of the same question, and it is the half that has an unambiguous answer:
`make render-check` should be wired in, as a gate on the file set rather than as a step every
commit runs.** The instance is `0fe0781` — parity rc=0 on a tree whose rendered goldens no longer
matched the chart, because a recrawl retargeted a citation inside `deploy/plain-yaml/*.yaml`
instead of in the template that renders it (`A3's S479`). Two properties make this worth wiring
where the claims-tightening is not worth attempting: the tier already exists and is correct, so
there is nothing to design; and the failure it catches is one no other tier can see, because the
parity checker reads no rendered YAML and `make lint`'s eight targets do not include it. The
shape is the one this repo already uses for the non-md path citations — gate on the *file set*:
any commit whose diff touches `chart/`, `deploy/plain-yaml/` or a path a recrawl rewrote must run
`make render-check`, and a commit that touches none of them is not slowed. Blast radius: the
goldens are regenerated by `f08b3af` and `09c9e2b` in this round alone, so the gate would have
been exercised twice in two days and would have caught `0fe0781` at the commit that caused it
rather than at the one that fixed it. The cost is one target on three pathspecs, and the reason
it has not been done is the same reason `make lint`'s green was once recorded as the recipe's green
— the recipe names seven gates and this is not one of them.

### Two `D`-numbered logs share one id space, and one cite in the tree reads the wrong table

**The structure is a split, not a mirror — and the split is deliberate.** R14.2 puts every
phase's deviations in the spec's `§5`, which is the `D`-numbered log `§5-D13` and `§5-D14` are
cited from and the one the README points at as `IMPLEMENTATION.md §5-D14`; the per-phase
validation entries live in `§3` instead. A slot that confuses the two writes a validation entry into the deviation log,
which is how the `§3`/`§5` question keeps coming back. `docs/implementation/README.md`'s index
names both files as the detail behind `§4` and `§5`, and the *content* of each is identical to
the section it mirrors — measured 2026-12-28: all 23 `§5` rows are byte-identical between
`IMPLEMENTATION.md` and `docs/implementation/deviations.md` (the deviation row §5-D6 sits in the middle of the sequence in both, which is why a naive diff of the two blocks "differs" while
every row matches), and 26 of the 27 `§4` rows match.

**The one row that does not match is `A3's S476`.** `IMPLEMENTATION.md §4` carries **D27**
(2026-12-22, G3's load chart and the reference palette's six categorical slots);
`docs/implementation/decisions.md` stops at **D26**. The file that claims to be `§4`'s detail is
one row behind the section it mirrors, and a reader who follows the index's link gets the older
answer. Nothing in the gate saw it, because the d-id tier reads only the two `D` *tables* to
build its id sets and never compares the two copies: `§4 defines 27 ids · §5 defines 23 ids`
is printed from the aggregate, and a missing mirror row is invisible to it.

**The rule, so the next slot does not re-derive it:** the root `IMPLEMENTATION.md` sections are
the canonical text for both logs, and the two files under `docs/implementation/` are mirrors that
have to move in the same commit as the row they mirror — the same four-copies discipline §2
applies to a phase status, which this file already learned the hard way when Phase 5 turned in
two mirrors and not the third. A slot adding a `D` row therefore edits both, and a slot reading
one should read both when the row is recent.

**And the collision that is not a mirror problem: the same number names two different
decisions in the two logs.** `IMPLEMENTATION.md §4`'s §4-D13 is "Split Phase 1 into 1a + 1b and move the SPA from Phase 5 to
Phase 1b"; `§5`'s §5-D13 is "two rulings on `api/openapi.yaml`'s path and `api/embed.go`". Both
are correct in their own log and the ids are only unique *within* a section, which is why the
parity checker's d-id tier fails a bare mention of either that is not namespaced. The live consequence
is a cite that points at the wrong table: `docs/implementation/README.md` and
`docs/implementation/phases/phase-5.md` each write "the web UI moved from Phase 5 to Phase 1b
— see §5-D13", where the decision they mean is **§4-D13**. The tier cannot catch it because
`§5` does define a §5-D13. The fix is two words at the three places that mean the phase split — the 1b row and the 5 row of
`docs/implementation/README.md`, and and `docs/implementation/phases/phase-5.md`'s line about the
`R10.x` page half — and it is filed as `A3's S477` rather than made here, because
`docs/implementation/phases/` is a slot's pathspec and the slot that owns it should be the one
to move it. **The other three `§5-D13` mentions are correct and must not be "fixed"**: the one
that lists Phase 5's own deviations alongside `§5-D14` and `§5-D15`, and the one about the
document moving to the path R8.1 names, both mean `§5`'s own §5-D13 and read right. That asymmetry is
the whole hazard — the same token, four mentions, three of them right — so a mechanical
find-and-replace over the token would break the correct ones. What matters is that a reader who
follows `§5-D13` looking for the phase split lands on an OpenAPI path ruling and reasonably
concludes the document is broken.

### `kubectl auth can-i` is not a subresource probe, and the inversion it produces cost a round

**The artefact, so nobody re-derives it.** `kubectl auth can-i`'s usage line is
`VERB [TYPE | TYPE/NAME | NONRESOURCEURL]`. In the slash form the second segment is a resource
**name**, not a subresource. No rule in this chart carries `resourceNames`, so a name the rules
never constrain is ignored and the question degrades to *"can this identity verb the resource at
all"* — and then to the resource's own verbs. Measured 2026-12-29 against
`system:serviceaccount:pgsi:pgsi` in `open-webui`, whose live `Role/pgsi` grants
`pods [get list watch]` and `pods/proxy [create, get]`:

| probe | answer | why |
|---|---|---|
| `auth can-i get pods/proxy` | **yes** | degrades to "get the pod named `proxy`"; `pods` has `get` |
| `auth can-i create pods/proxy` | **no** | degrades to "create the pod named `proxy`"; `pods` has no `create` |
| `auth can-i get pods/zzz-not-a-pod` | **yes** | the same yes, for a name that is not a pod |
| `auth can-i get pods/https:open-webui-pg-1:8000` | **yes** | the same yes again — the name is ignored |
| `auth can-i get pods --subresource=proxy` | **yes** | the real question, answered from the `pods/proxy` rule |
| `auth can-i create pods --subresource=proxy` | **yes** | ditto, `create` is in the live rule |
| `auth can-i get pods/log --subresource=log` | **yes** | the `pods/log [get list]` rule |

**The inversion is therefore not a cluster subtlety and was never one.** The pair
`get → yes / create → no` reads as the exact inverse of a rules listing that grants
`pods/proxy: [create]`, which is why it was reported as unexplained and two slots were sent to
work around it. It is an argument-parsing artefact: the slash form asks about a *pod named
`proxy`*, and `pods` happens to have `get` and not `create`. **The rule for this repo is
`can-i <verb> <resource> --subresource=<sub>`.** The slash form is a valid probe only of a pod
whose name you meant.

**And the correction the round still owes, because the artefact's own write-up is stale.**
`2ca1eb0`'s message and the first draft of the RBAC row above both record
`can-i get pods --subresource=proxy` as answering **no**, "matching the `[create]` rule
exactly". That was true of the cluster *before* `a12a402` rolled, when the live rule was
`create`-only. On the cluster as it stands it answers **yes**, and so does the slash form —
which means the artefact is now visible only on `create`, the one verb `pods` lacks. A row that
records a measurement without naming the rev it was taken on is the defect this whole file is
about, and it reached the file through a commit message that was correct when written.

### The plan sampler re-submits captured SQL, and a missing relation aborts the round (`A3's S480`, re-measured `A3's S481`)

**The defect is real and it is not live. Read this paragraph before acting on anything below it,
including the four paragraphs that follow, which were written on 2026-12-29 and describe a state the
cluster has not been in for two days.** Re-measured 2026-12-31 against the reference cluster's
Prometheus and the CNPG instances, the "live incident" framing this subsection carried is false in
four places, and the correction is worth more than the finding because the fix is gated on a
product flow nobody has run:

1. **The flap is historical and closed.** `pgsi_up{pod="open-webui-pg-1"}` over 2026-12-29 01:00Z
   → 2026-12-31 08:50Z at 60 s step carries 3285 samples, **310 of them 0, and every one falls
   between 02:08 and 07:18 on 12-29**. The series has read 1 in every sample since — unbroken for
   49 hours — and a 15 s-step re-query of the window the original measurement named
   (12-29 20:00Z → 12-30 06:00Z, 2401 samples) contains **zero** zeros.
2. **No alert is pending for it.** `/api/v1/alerts` holds `PGSIClusterUnreachable` and
   `PGSIPrimaryUnreachable` **firing for `cookbook` only** (the NetworkPolicy row below, correct
   about the data and wrong about the world), `PGSICollectorErrors` pending for `open-webui` and
   `freeidp` and firing for `cookbook`, and `PGSICacheHitRatioLow` firing with no `namespace` or
   `cluster` label — **cause not established, another slot owns it, and it is recorded here as open
   rather than explained**. Nothing says `open-webui`'s primary is unreachable.
3. **The code path cannot run on this fleet.** `pg_stat_statements` is **not installed in any
   database of any of the three CNPG clusters** — `pg_extension` holds only `plpgsql` in
   `postgres`, `open-webui` and `template1` on `open-webui-pg-1` (PG 16.15) and on both replicas,
   `installed_version` is empty for it in `pg_available_extensions`, and `freeidp-pg` and
   `cookbook-pg` (both 17.1) are the same. So `CollectStatements` takes its `!installed` branch and
   returns a `SetupNotInstalled` sample with **no error**, which is exactly why `pgsi_up` reads 1.
   This is `docs/research/live-probe.md` §1's 2026-11-20 measurement still holding, and `§5-D7`'s
   "measured absent on all three reachable" — the extension has never been installed by anything
   this repository shipped.
4. **The two events this subsection conflated are twelve minutes apart.**
   `pgsi_collector_errors_total{cluster="open-webui-pg",collector="statement"}` increments on every
   60 s sample from 01:23 to 02:03 on 12-29 — 90 → 131, **41 consecutive rounds** — while no other
   collector's counter moves in that window except the chronic `settings`. Then from 02:15 to 07:20
   **every** collector on that cluster errors: a whole-instance connectivity outage, and that — not
   the statement collector — is what held `pgsi_up` at 0 for the 310 samples. The statement-only
   failure and the instance outage are different events with different causes.

**What survives all of that, and it is most of the finding.** The 42P01 mechanism is real and is now
confirmed from the documentation rather than inferred: `pg_stat_statements` **tracks statistics
across all databases of the server** — the PG13–18 pages carry the sentence verbatim on all six
majors — while the *view objects* are per-database. So one connection opened on `postgres` reads
rows whose `dbid` names another database, and `EXPLAIN` of one of those rows raises
`relation "…" does not exist`, which `isPermissionDenied` does not match. The 41-round window above
is a statement-only failure of precisely the shape that mechanism predicts, and the rows the store
still holds prove the extension *was* installed during some earlier window: the top stored row's own
text is `… FROM public.pg_stat_statements WHERE query NOT LIKE $1 AND query NOT LIKE $2`, so
`pg_extension` had a row naming `public` when pgsi read it. **The defect is latent, not live, and
the reason it is dormant is that R3.15 — the enablement product flow — has never run.** The fix is
ruled (`§5-D29`, and R2.8/R3.2/R3.10's cells), the code is A1/A5's, and **nothing should be built
against it until R3.15 ships**, because a change validated on a cluster where the path cannot
execute is a change that has not been tested.

**The defect as filed, filed and not fixed, because `internal/` is not this slot's pathspec.** On the
reference cluster the `statement` collector fails on `open-webui-pg` every few minutes with
`pgxopener: query: ERROR: relation "chat_message" does not exist (SQLSTATE 42P01)`. Measured
2026-12-29 in the live pod's logs and metrics: the failure is continuous, not occasional — the
error text repeats at 23:52:24, 23:57:26, 00:03:25, 00:08:26, 00:13:26, 00:18:28 and 00:24:25Z,
seven lines with `repeated` attrs of 0/4/5/4/4/4/5, and
`pgsi_collector_errors_total{cluster="open-webui-pg",collector="statement"}` climbed
monotonically 36 → 44 across a 7.5-minute sampling window. **Two of those numbers do not survive
the 2026-12-31 re-measurement and are kept only because they are the record of what was measured:**
the pod's logs no longer reach that far back (the oldest retained line is `E1229 06:56:22`, kubelet
having rotated), and the counter's own history puts the statement-only window at 01:23–02:03Z rather
than 23:52–00:24Z. The timestamps above are what the investigator read at the time, not what the
cluster confirms now.

**The mechanism is in the tree and is not mysterious once you know to look for it.** The
statement round reads `pg_stat_statements`, and `PlanSampler.sample` then re-submits the captured
statement text to the server — `EXPLAIN (FORMAT JSON) <raw>`, or `PREPARE` + `EXPLAIN EXECUTE`
for a parameterised one — so the collector executes application SQL that the target database
happened to run at some point. When that text names a relation the session cannot resolve, the
server raises 42P01. `PlanSampler.failed` is the single place the two outcomes are told apart,
and it classifies on one string: `isPermissionDenied` returns true only when the error text
contains `permission denied`, which is SQLSTATE 42501. **42P01 does not match**, so the capture
falls through to `return nil, count, err`, `sample` propagates it, and `CollectStatements`
rolls the transaction back and returns the error — the whole round is lost, not the one plan.
`sample`'s own docblock states the contract: the error is "only for a failure R3.10 does not
turn into a state … a query that fails for a reason other than a missing table privilege", and
"the caller in `CollectStatements` treats it like any other query failure and aborts the round".
The classification is therefore correct against its own spec and wrong against the cluster: the
spec anticipated a privilege problem and the cluster produced a catalogue problem, and the two
are the same shape — the captured text names something the pgsi session cannot see.

**What I could not establish, and it is part of the finding rather than a gap in it.**
`chat_message` appears **nowhere in this tree** — `grep -rn chat_message` over the whole
worktree returns zero hits, so the reference comes from the target database's own object graph,
not from any SQL pgsi writes. The likeliest reading is a `pg_stat_statements` row whose table was
dropped or renamed after the statement was recorded, since the view retains statement text until
it is reset; I did not verify that, because verifying it means connecting to a user database.
What is verified is the consequence, and the consequence does not depend on the cause.

**The consequence, measured rather than argued.** `pgsi_up` is a conjunction over an instance's
source slots, so a failing source holds the instance at `0` — §8's first subsection, and
`upState.up` is exactly that loop. Sampled every 5 s for 7.5 minutes,
`pgsi_up{cluster="open-webui-pg",instance_role="primary",pod="open-webui-pg-1"}` read `0` in 69
samples and `1` in 21, flipping six times, while the replica `open-webui-pg-2` and the
cluster-scoped `pod=""` series read `1` in every sample. So the primary of a **healthy** cluster
is held down by a collector that cannot read one database's plan samples. `pgsi_collector_errors_total`
is keyed `(collector, cluster, namespace)` and does not separate the two pods, so which pod's
round fails is not measured here; the up flip is on the primary's series and that is the fact
that matters.

**And the half that is not true, which is the reason this is worth a row.** The dispatch that
filed this described the failure as firing `PGSIPrimaryUnreachable` as a `critical` alert
against a healthy primary. **No alert can fire, because nothing evaluates one.** Measured
2026-12-29 against the reference cluster's Prometheus: `pgsi_up` returns an empty vector, the
metric-name index holds 2363 names and not one contains `pgsi`, the 55 active targets span eight
namespaces with **none in `pgsi`**, and `/api/v1/rules` returns 275 rules across 50 groups with
**zero** `PGSI` rules. The `pgsi` Service's labels are `app.kubernetes.io/*` and
`helm.sh/chart` while the Prometheus CR's `serviceMonitorSelector` is
`{release: prom-operator}`, so the chart's `metrics.serviceMonitor` block and its PrometheusRule
are both outside what this Prometheus loads. Two ServiceMonitor and PodMonitor listings were
attempted and both came back `Forbidden` for this host's identity — **and the first pass read
that empty output as "there is no ServiceMonitor", which is the `cmd 2>/dev/null | head` trap in
the bullet list below reached by a different route**: the empty output was an error being
filtered by a grep. The effect is established by the Prometheus API rather than by the RBAC
listing, which is the stronger evidence anyway.

**So the severity is one tier lower than reported and the coverage gap is one tier higher.** The
primary is held at `0` by a real defect and no one is told, because the scrape path and the rule
path are both missing — which is a Phase 4 item (ServiceMonitor, PrometheusRule, live scrape,
marked ✅) whose ✅ is true of the chart's rendering and says nothing about the reference
cluster's Prometheus. That is the same class §8's `make lint` bullet records: **an artefact
exists, and no tier reads whether it is in force.** Filed as `A3's S480`; the fix belongs to A1
(`internal/collector`) and the scrape gap to whoever owns the reference cluster's monitoring
stack, and neither is a slot's to make here.

### A rule can be correctly written and still cannot fire, and a roll must verify every rule it touched (`A3's S490`, `A3's S491`)

Three things the 2027-01-01 round measured about `chart/templates/prometheusrule.yaml`, and none of them is
visible from the chart alone.

**One: `promtool check rules` passing is not evidence a rule does anything.** `PGSILockWaitDominant` has
passed every `promtool` run the repo has ever done and it cannot fire: its numerator
`pgsi_query_lock_time_seconds_total` is not exported by anything. Measured on the reference cluster's
Prometheus (v2.55.1, `revision 6d7569113f`): the metric returns zero series, the whole `pgsi_*` name set is
**15 names** — `query_execution_time_seconds_total`, `query_rows_total`, `query_shared_blocks_hit_total`
and `query_shared_blocks_read_total` are present, `lock_time` is not — and the rule is `inactive` in
`/api/v1/rules`, because `sum(rate(<absent>))` yields no series and so does the whole expression. The cause
is a naming-table row whose source key is a column that does not exist on any supported major
(`§5-D30`, `A3's S490`). **The gate that would catch this class does not exist**: `naming_catalogue_test.go`'s
biconditional covers the `cnpg_*` side, and nothing tests that a declared `pgsi_*` family is ever emitted.
Until that test exists, "the rule set validates" and "the rule set works" are different claims and only the
first is measured.

**Two: the two ratio rules are one change and must be verified together.** `adf5d23` rewrote *both*
`PGSICacheHitRatioLow` and `PGSILockWaitDominant` — grouped by `(namespace, cluster)`, un-clamped, volume-
floored — and the cluster sat three days on revision 13 with neither change shipped, during which
`PGSICacheHitRatioLow` fired continuously on `0e+00`, the exact fabrication the commit removed. A post-roll
check that looked only at the visibly-fabricating rule would have declared the roll complete over a second
ratio rule still ungrouped and still clamped. The roll landed at 2027-01-01 11:16Z (revision 14, chart
`pgsi-0.1.8`) and both rules now read the shipped form; the verification is four `kubectl exec` calls
against the running Prometheus and costs nothing:

```sh
NS=monitoring; POD=prometheus-prom-operator-kube-prometh-prometheus-0
# what the rules object actually holds, not what the chart says it holds
kubectl -n pgsi get prometheusrule pgsi -o json | jq -r '.spec.groups[].rules[] |
  select(.alert|test("Ratio|LockWait")) | "\(.alert): \(.expr)"'
# which rules are loaded, and whether any is not inactive
kubectl exec -n $NS $POD -c prometheus -- wget -qO- 'http://localhost:9090/api/v1/rules' \
  | jq -r '.data.groups[] | select(.name|test("^pgsi")) | .name, (.rules[] | "  \(.name) \(.state) \(.health)")'
# and which are firing
kubectl exec -n $NS $POD -c prometheus -- wget -qO- 'http://localhost:9090/api/v1/alerts' \
  | jq -r '.data.alerts[] | select(.labels.alertname|test("^PGSI")) | "\(.labels.alertname) \(.state) \(.value)"'
```

The cluster's Prometheus is reachable from this host and its API is enough for all three; no port-forward and
no `promtool` are needed to read rule state.

**Three: `make rules-check` has a route that works here, and the patch that adds it is ruled to land
line-count-neutral (`A3's S492`).** The target had never once run on this host — no `promtool` on `PATH`, no
docker daemon — so its `else docker run` branch died with `docker: command not found` from inside a `set -e`
chain, which reads as a promtool failure rather than as "no route configured". The `PROMTOOL_POD=<ns>/<pod>`
route pipes the rendered rules document into a running Prometheus over stdin (that pod's filesystem is
read-only and `/dev/shm` is not) and returns `SUCCESS: 16 rules found`, which agrees with `/api/v1/rules`:
`pgsi.critical` 5 + `pgsi.warning` 11. **The patch is not landed as written**, because it makes three
mid-file insertions into a file whose own comments state, four times, that it does not take them
(`12eb3b8:Makefile:427-429`, `:446-447`, `:460`, `:468-470`: "appends here, never mid-file, because a
mid-file insertion retargets every `Makefile:N` cite"). Measured over every unrevved `Makefile:NNN` cite in
the tracked tree: the +21 shift puts **5 on a blank line, which fails the gate, and 40 on a different
non-blank line, where the gate passes and the cite is now wrong**. `46fa608` is the house precedent — its
`S486` fix is recorded as "line-count-neutral (491 lines before and after), so no `Makefile:N` cite moves".
The three-route chain fits the two lines the existing `if/else` occupies, since a `;`-separated `elif` chain
needs no line of its own, and the two new `?=` variables plus the comment belong at EOF where the file's
rule permits them. **Retargeting the 5 is not the fix**: a green gate over 40 wrong cites is worse than a red
one, and the sweep reaches `chart/values.yaml`, `web/src/styles/base.css`, `.github/workflows/*` and
`.claude/skills/deploy/` — four slots, not one.

### The checker's own traps, from the round that filed them

The bare `` `:N` `` cite inherits the path *and the rev* of the line's first anchored cite (`A3's S121`/`S122`),
which makes it a live hazard in any row that opens with a rev-pinned cite: writing `` `12eb3b8:Makefile:428` ``
and then `` `:466` `` in the same sentence grades `:466` against `12eb3b8:Makefile`, and a bare `` `:589` ``
after a `docs/…:40` cite grades 589 against a 499-line file. This round's own S492 and S495 rows each committed
it once and the gate caught both (10 wrong cites, then 4, then 0). The rule for prose that discusses cite drift:
**spell the path out every time**, because the inheritance is invisible at the point of writing and the failure
arrives at the gate as a number that does not match the file you meant.

### The gotchas themselves

- **zsh eats `:w`.** `"$M:web/src/…"` fails because `:w` is a zsh modifier; brace it as
  `"${M}:web/src/…"`. `:d` is not a modifier, so `"$M:docs/…"` works — which is why the bug
  looks intermittent.
- **`head` truncates, and `cmd 2>/dev/null | head` makes `$?` head's.** Never capture an rc
  through a pipe.
- **BSD sed needs `sed -i ''`** on macOS; GNU `head -n -N` does not exist here.
- **`awk -F'|'` on a `| a | b |` row leaves `$NF` empty** — the last cell is `$(NF-1)`.
  Reading `$NF` yields an empty status for every markdown table row, which reads as "nothing
  is open" rather than as a broken extraction.
- **`git show HEAD:path` reads the checked-out branch, not `main`.** Resolve first:
  `M=$(git rev-parse refs/heads/main)`, then `git show "$M:path"`.
- **A case-sensitive grep for `queryId` misses `queryID` and `queryid`.**
- **A commit message wraps at ~80 columns**, so a scripted `.replace()` whose search string
  spans a wrap must include the newline in the string.
- **The message tier is a window, not a census** — it reads the last 40 commit messages, so
  landing a commit adds its citations *and evicts the oldest message's*.
- **A citation's range must cover its claim**, and a range's end moves with its start —
  `515-510` (end before start) is its own failure mode, reported on its own line.
- **An unrevved citation on a finding-index row is graded against a rev, not against the
  working tree.** The S121 rule pins a ledger row's unrevved cites to the rev its own
  `filed in` or `fixed by` cell names — the first of those two cells that carries one, read
  from those two cells and from nowhere else in the row, so a sha mentioned in the row's
  prose does not move it — and the checker then resolves the cite against *that rev's* blob.
  The rule is right: a row documenting a fix should be graded at the commit it documents, not
  at a tree that has moved on. Its cost is that a stale line number in such a row keeps
  passing, because it is checked for existence and blankness at a rev where the file was
  shorter and the line held something else. The instance this round hit is S368's cite into
  this file's `head`/`$?` bullet: at the rev its own `fixed by` cell names, the handoff was
  312 lines and 278-279 were two rows of the branch table, and the cite read as a pass. No
  prefix test or grep can see it — the citation is syntactically perfect, and only the
  content tier's rev resolution exposes it. Where the target's line is the thing that moves,
  which is the case for every line in this file, retarget with the rev pinned: rev:path:N.
- **The blast-radius tier's counts belong to a sliding window, and the window moves when the
  commit you are grading comes into existence.** The tier walks the last 40 commit messages
  reachable from HEAD, so its scanned / present / exempt figures are a property of the window
  and not of the commit, and a commit is inside the window only once it exists. Measured over
  three consecutive revs of this file's own chain: 37/37/3 at `741f8b9`, 38/38/2 at the
  commit that landed directly above it, 39/39/1 one further on — each new commit adds one
  graded message and evicts one exempt one until the exemptions run out. `57cae7f` carries the
  signature in its own message: its gates line says 33/33/7 and a fresh run at that exact rev
  emits 34/34/6, because the emit was captured before the commit existed while the cite tiers
  were already reading the tree the commit would have. **Run the gate after the commit, not
  before.** gates: PENDING, commit, run, splice, amend, re-run to a byte-identical fixed
  point. The re-run is not ceremony — it is the only run whose history tier sees the commit it
  grades, which is why the fixed point has to be reached after the commit rather than before
  it. §7's gates subsection carries the census behind this and the two landed messages it
  corrects. The gate cannot enforce this and should not be asked to: a checker reading a tree
  has no way to know whether a number inside a message was measured before or after that
  message's own commit, and a rule that tried would be reading the reflog rather than the
  repository.
- **`make render-check` is in neither the parity gate nor `make lint`, and `main` was render-broken
  for one commit because of it.** Measured 2026-12-28: `make lint` expands to `vet lint-go
  openapi-check cardinality-check sha-check as-built-check palette-check dist-check` — eight
  targets, and `render-check` is not one — while `scripts/check-parity-matrix.sh` reads no
  rendered YAML at all. At `0fe0781` the two disagreed: the parity gate was rc=0 on a tree whose
  `deploy/plain-yaml/*.yaml` no longer matched what the chart renders. The cause was a recrawl
  retargeting a citation *inside the generated goldens* instead of in the source template, so the
  goldens drifted from the chart and only the renderer could see it. `09c9e2b` fixed the source
  and regenerated, and the coordinator measured `make render-check` rc=0 at `09c9e2b` — on the
  helm v4.3.1 pin, not the v3.19.0 this host has (§5's pinning gap: the same target exits 2 here
  for a reason that is not this defect). **The rule for the next session:**
  `make render-check` is a required step on any commit that touches `chart/`,
  `deploy/plain-yaml/`, or anything `scripts/recrawl-cites.py` rewrites, and a recrawl must never
  be aimed at a generated path — the goldens are an artifact of the chart, so a citation inside
  one is a citation of the template that renders it. This is the third instance of the class §5
  records for `make lint` (a gate result no tier reads rots) with the twist that here the missing
  tier *exists* and simply is not wired into the recipe.
- **Stale worktrees are how a session ends up reading a tree that no longer exists.** Measured
  2026-12-28 at `09c9e2b`: `git worktree list` registers **16** worktrees, of which most are
  detached checkouts from earlier sessions — `/home/cmux/wt/*`, `verify-a1-*`, `verify-a4-*`,
  `pgsql-insights-a1`…`a5`, and several `/tmp/pgsi-*` slot worktrees whose commits have since
  landed at revs far below the ones they sit on. This has now misled three separate readers in one
  session, including the coordinator reading a dirty worktree instead of the ref. The durable
  rule is the one this file's §7 already states — one worktree per task, collapsed the moment its
  commit lands — and the operational addition is to **check the ref, not the directory**:
  `git -C /home/cmux/workspace/git/pgsql-insights rev-parse refs/heads/main` before trusting any
  tree, and `git worktree prune` plus `git worktree remove --force <path>` for the stale ones.
  A slot that finds a worktree it did not create should leave it and report it rather than clean
  it: a stale worktree is residue, and residue can be somebody's in-flight work.
- **A landed commit can turn `make lint` red without the parity gate seeing it — twice this wave.**
  The parity checker reads no part of `docs/architecture.md`'s as-built table, so a commit that adds
  files under a counted directory leaves the table's derived digits stale and only
  `as-built-check` (inside `make lint`) fails. `6bea6dc` did it to the Store row and the Collectors
  row (`A3's S453`: rc=2 at three consecutive revs, one written down as green), and `fd83c78` did
  it again — its two new collector files (`internal/collector/attribution.go` and its test) made
  `make lint` red the moment it landed, and `bc3c2b7` fixed it with
  `python3 scripts/gen-as-built-table.py --write`. The rule: **run `make lint`, not only
  `bash scripts/check-parity-matrix.sh`, on every commit that adds or removes a tracked file**, and
  regenerate the as-built table in the same commit that adds the file, not the one after. The
  second half of the lesson is about the table's Status column, which the generator leaves alone by
  design ("authored, not derived" — the checker grades the derived digits only): four rows are
  stale (Kubernetes client and CNPG discovery read "in flight (Phase 1a)" with both closed;
  Collectors reads "in flight — Phase 2" with Phase 2 done; SPA pages reads "8 of 14" with 15
  components on disk), and the ruling is to **fix them and name the staleness class in the
  generator's docstring rather than let the column rot silently** — a column no tier reads is the
  same defect as a gate result no tier reads (`A3's S453`'s own class), and the fix is the same
  fix: write the truth down where a reader will meet it.

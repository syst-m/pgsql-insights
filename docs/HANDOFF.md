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
| Working branch | `phase-1a-backend` at `f2fc83f` (293 commits behind `main`; it is a historical branch, not the active one — the count was 159 in the 2026-12-18 revision and 271 in the first 2026-12-23 one, and §7 carries the same measure. Both were measured a few commits back from the tip they described. This row is recomputed as `git rev-list --count f2fc83f..HEAD` from inside the commit: 277 at `968faae`, 278 at `50b5bfc`, 279 at `1b00387`, 280 at `4119a6c`, 281 at `84972b1`, 282 at `ef35f03`, 283 at `82fc747`, 284 at the burn-down commit beside the 2026-12-18 refresh, 285 at that refresh `86d8b1e`, 286 at `bc94f0c` (A5, Phase 7's Go half — R5.4's database-count guard), 287 at `57cae7f` (A2, Phase 5 closes), 288 at `cb2f435` (A4, Phase 7's page half), 289 at `0d9026e` (A4, Phase 6b's web half — the commit the 2026-12-23 revision called "here"), 290 at `741f8b9` (A1, Phase 2 closes), 291 at the status-flip commit, 292 at this file's gates-line correction record, 293 here — the number `refs/heads/main` gives once this lands, which is the only reading that is true of the commit that carries it. and the enumeration stops at 293 rather than running to the present, because the count it carries is `git rev-list --count f2fc83f..refs/heads/main` and that command is the only reading true of the commit that runs it — **326 at `2c7fc0f`**, measured here rather than enumerated — and **342 at `09c9e2b`**, measured in the worktree this revision edits, so the numbers are readings at named revs and none claims to be the last. An enumeration that names a final value is a claim about a commit that does not exist yet, which is the one-measure-behind error the cell records, and the fix is to stop enumerating rather than to enumerate one further)  |
| Deployed | `pgsi` **v0.1.4**, image `sha256:73ab05f741f67b5e561c95ee220a561cc7a5cef8d7450b2006dab93983ef7350`, namespace `pgsi` on the k3s reference cluster. Measured on the cluster 2026-12-28: the pod is `pgsi-76d49dbf4b-gsxp2`, 1/1 ready, running the digest above, and its container args are `serve --namespaces=open-webui --listen=:8080 --shutdown-timeout=10s --log-level=info --auth=none --auth-metrics=none --store=sqlite`. **Three of those args are not the chart's and will not survive the next `helm upgrade`:** the running `chart/templates/deployment.yaml` renders `--namespaces=<join of the allow list>` only when `config.namespaces` is non-empty and falls back to the release namespace when it is empty, so `--namespaces=open-webui` exists only because the arg list was hand-patched on the live Deployment — one of the four real CNPG clusters is being collected, and the upgrade silently replaces that with the allow list `chart/values-default.yaml` renders (five namespaces: `ai-api-gateway`, `cookbook`, `databases`, `freeidp`, `open-webui`). The row used to say v0.1.2 and a digest that appears nowhere in the tree; both readings were ten landings stale, which is the failure mode this file exists to prevent. |
| **v0.1.5, built and not shipped** | A kaniko build exists at digest `sha256:c0267d643c552457e0f1713dba53375bbd625034679427cb5cc97da54e084b17` — **single-arch amd64, and built from a sha that predates `3139808`, `1d2c7d1`, `f08b3af` and `17d7938`**. Do not pin it and do not roll it: it carries none of the four fixes above, and its arch is the §5-D21 deviation again rather than a multi-arch index. The tree carries no `v0.1.5` reference and no trace of the digest (`grep -rn c0267d643c55` over tracked files returns nothing), so the digest lives only in the build that produced it. **A fresh build from the final sha is required before any pin**, which means a host with buildx for R11.2's multi-arch index, or the same amd64-only §5-D21 record again. |
| Live RBAC the chart does not own | Three objects on the reference cluster were created with `kubectl apply` and carry no `meta.helm.sh/release-*` annotation, so `helm upgrade` neither updates nor prunes them: **`RoleBinding/pgsi-view` in `cookbook`, `freeidp` and `open-webui`**, each `roleRef: {kind: ClusterRole, name: pgsi}` with subject `ServiceAccount pgsi/pgsi`, and an **unbound `ClusterRole/pgsi`**. Measured 2026-12-28: `kubectl auth can-i list secrets --all-namespaces --as system:serviceaccount:pgsi:pgsi` is **no** and the same call scoped `-n cookbook` is **yes**, so there is no cluster-wide secret access today — the ClusterRole grants `secrets [get list watch]` and has no ClusterRoleBinding anywhere, and the cluster-wide binding the chart would render is gated on `rbac.allNamespaces` (`chart/templates/clusterrolebinding.yaml`). These three bindings become redundant the moment `f08b3af`'s per-namespace Roles render, because that commit mints one `Role` + one `RoleBinding` per allow-list entry from the shared `pgsi.rules` helper and gates the `pgsi`-namespace pair off when the allow list excludes the release namespace. **Removing them is the coordinator's action at roll time, not a slot's**, and it is listed here rather than in a commit message because no commit records it. |
| Live RBAC the chart owns and the roll will rewrite | The helm-managed `Role/pgsi` and `RoleBinding/pgsi` in the `pgsi` namespace (both annotated, the only two on that namespace) were rendered from a `pgsi.rules` that predates the `pods/proxy` rule `chart/templates/_helpers.tpl` now carries, so the live Role has no `pods/proxy: [create]` rule and the chart source does. The next upgrade rewrites both; that is the intended direction, not a regression. Note what it does **not** fix: the `pgsi.rules` comment scopes `pods/proxy` to reading a pod's *metrics* surface, S4 is an HTTPS GET straight against the pod on `:8000` rather than through the API server, and the chart helper grants `pods [get list watch]` alongside it — so the missing rule is not what keeps the instance-status round broken. |
| Release tags | `v0.1.0`, `v0.1.1`, `v0.1.2` — all published, all with GitHub Releases. Nothing past `v0.1.2` is a tag in this repo: `v0.1.3`, `v0.1.4` and the unshipped `v0.1.5` are image tags in the local registry only, so a reader who checks `git tag` and finds three is not looking at a missing release |
| Gate | `bash scripts/check-parity-matrix.sh`, pasted verbatim as this commit's `gates:` line — read the rc there, not here: the message tier grades the very message this row sits in, so any number copied into this row goes stale the moment the message changes. `make lint` and `make render-check` used to have no rc to report on this host because `make` was not on PATH; it is on PATH now, and §5 records when, so both run as real targets — `make lint` was **red**, and red long enough to be written down here as green: `as-built-check` returns rc=2 at `22a73ed`, at `457606a` and at `6bea6dc`, failing `Makefile`'s `lint` target on `docs/architecture.md`'s as-built table, which claimed 31 files and 15 tests where git tracks 33 and 16 and whose second row's collector counts `6bea6dc` moved again. The commit that corrects both rows is the first at which the target exits 0, and the class is the one `22a73ed` deleted its two hand-maintained values for: a number no tier reads rots, and a **gate result** no tier reads rots the same way — `parity rc=0` is not `make lint rc=0`, because the parity gate reads no part of the as-built table. `make render-check` exits 0 under the helm CI pins and 2 under the v3.19.0 this host has, a pinning gap §5 records — while §5 still holds that a green `make lint` is not the recipe.  **Re-measured at `0d6d472`, and the red-that-was-recorded-as-green is closed rather than carried:** `bash scripts/check-parity-matrix.sh` **rc=0** with `5079 resolved, 0 wrong, 0 unresolvable`, and `make lint` — which is `vet lint-go openapi-check cardinality-check sha-check as-built-check palette-check dist-check`, and the parity matrix is not in it — **rc=0**. The two are two claims because the parity gate reads no part of the as-built table, and this is the first revision in four that can report both green at the same rev.
| Agents | The cap is **one opus and two or three sonnets, the coordinator session not counted** — the fourth amendment, 2026-12-16, which raises the sonnet side above the single slot the third amendment set. **One slot is live: A3, this revision's author, dispatched 2026-12-28 for the refresh plus two rulings — the `pgsi_up` reading and the D-log question §8 rules on.** Every other slot is idle and none is being resumed: A4's and A1's three landings above (`1d2c7d1`, `f08b3af`, `17d7938`) had reported before this slot was spawned, and a6 (frontend) may land a `web/`-only commit alongside this one. The claim this row used to carry — "the roster is empty, no slot is live and none is dispatched" — was true of the round it was written in and false of the one that followed it, which is the same staleness §5's standing rule exists to prevent. The count is not written here and should not be: it is the one figure a handoff cannot carry about itself, and `git rev-list --count 741f8b9..refs/heads/main` is the only reading true of the commit that runs it. The six slots' last commits are a per-slot fact this file cannot carry about itself, and the revision that named them by sha was five landings stale the day it landed — `a1-backend` at `741f8b9`, `a2-api-metrics` at `57cae7f`, `a4-frontend` at `0d9026e`, `a5-query-store` at `bc94f0c`, `a6-insights-ui` at `bc57215` — so the durable form is the measurement, not the list: `git log -1 --format=%h -- <the slot's pathspec>` from the rev being described. Measured at `17d7938` that gives `internal/collector` and `internal/store` at `17d7938` (A1), `chart` and `cmd/pgsi` at `f08b3af` (A4), `web` at `c17aede` (A4/A6), `internal/api` at `30af305` (A2, older than every commit in this round), and A3's own last commit before this one at `49605d8` — and the two opus slots are both resumable rather than spawnable because no sonnet holds them. The previous revision named A4 as the one live spawn; that dispatch finished. Like the row above it this one cannot name itself: `git rev-parse refs/heads/main` is authoritative. §4 is the roster; the cap admits a subset of it, and which slots are live is state that §3 carries. **What the next dispatch picks up is named in §3, and it is not a phase**: Phase 8 closed ⚠️ at `0d6d472`, so §3's remaining items are R6.4(b) on a source that does not exist, Phase 7's R5.5 and R5.10, the externally blocked buildx/skill pair — and, as of this revision, **a fresh image build from the final sha before any pin** and **the roll-time RBAC cleanup** the header's four new rows name. None of the five is a dispatch a slot can pick up: three wait on a PostgreSQL view or a Post-0.1 gate, one waits on a host with buildx, and one is a coordinator action on a cluster no slot may mutate. |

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

**Live now, and the round that ran since the 2026-12-18 revision.** A3 (opus, this slot) only —
the 2026-12-28 dispatch, for the refresh this revision is plus two rulings the spec could not
answer; the three landings above — A1's two and A4's one — had already reported when this slot
was spawned, so
the "resume a slot that has reported" rule below has nobody to resume, and a6 (frontend) may land
a `web/`-only commit alongside this one without either of them touching the other's pathspec.
Five landings sit above the `3139808` the previous revision's prose stopped at, and all five are
this round's fixes rather than phase work — none of them opens a phase or flips a cell in §2:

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

What is left after those five is the queue the previous revision carried, unchanged in size and
with two items added: R6.4(b) on a source no PostgreSQL view carries, Phase 7's R5.5 and R5.10, and
the externally blocked pair — **plus a fresh image build from the final sha before any pin**
(the header's v0.1.5 row), **plus the roll-time RBAC cleanup** the header's two RBAC rows
name. Neither of the two additions is a dispatch a slot can pick up: the build needs a host with
buildx, and the RBAC cleanup is a coordinator action on a cluster no slot may mutate.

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

One branch is local — `main` — and `origin/main` sits at the same rev, which is what the push recipe's CAS `update-ref` guarantees. Measured 2026-12-28: local `main` == `origin/main` == `09c9e2b`.

**The chain from `0d6d472` to `09c9e2b`**, each link verified by ancestry and by gates rather than taken from a landing message. The five A3 landings that closed the 2026-12-23/26 round (`49605d8` → `89f621f` → `059628a` → `12d2cc4` → `5e8f6bf`) are the deploy chain, not phase work, and the middle two are the image story the header's rows carry: `059628a` is the build **v0.1.4 is running**, and `12d2cc4` is the kaniko pin of it that also carries the note that it is 91 commits behind main at the time it was cut. From there the chain is six fixes and three docs commits, newest last:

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

**Then the handoff refresh that carries this paragraph**, which is the one commit the chain cannot name about itself, so `git rev-parse refs/heads/main` is authoritative.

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
| `phase-1a-backend` | `f2fc83f` | The historical working branch, **342** behind `main` measured at `09c9e2b`, the tree this revision is cut from (`git rev-list --count f2fc83f..HEAD`; the ref's value once this commit lands is one more, which is why the number names its rev rather than standing alone) (the same measure as the header's, `git rev-list --count f2fc83f..refs/heads/main`, recomputed from inside this commit — the cell and the header agree at 293 here, where the 2026-12-18 revision had the cell at 271 against a header reading 279, which was the same drift in two places rather than two measures). Superseded; kept for the record. |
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

The failure modes that have actually cost time on this repo, in one place — and, at the foot of
the section, the two rulings the 2026-12-28 round owes, because a ruling that lives only in a
commit message is a ruling the next session re-derives and gets a different answer from.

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

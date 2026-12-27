/* The Query Detail page (R10.7).
 *
 * R10.7's sentence lists five blocks and this file is the shell that composes
 * them: the **header** (fingerprint, database, user, first-seen), the **per-minute
 * load chart** (`components/QueryLoadChart.tsx`), the **latency panel**
 * (`components/LatencyHistogram.tsx`), the **plan samples list with a JSON/plan
 * viewer** (`components/PlanList.tsx` + `PlanViewer.tsx`), and the
 * **recommendations** (`components/RecommendationList.tsx`). Each is its own file
 * with its own test; the page owns the composition and the URL, nothing else —
 * which is the charter's split restated: "you write pages and components; A4 owns
 * the build that bundles them and the routes that mount them."
 *
 * ── the payload is the list row plus five fields ──────────────────────────
 *
 * `dto.QueryDetailView` is `QueryView` embedded **plus** `user`, `firstSeen`,
 * `latency`, `plans`, `planChanges`, and the OpenAPI document composes it with
 * `allOf` over `QueryView` rather than re-listing R3.2's sixteen columns. The
 * consequence for this page is that the embedded half is the same object the
 * Queries list renders per row — so the header renders it with the same
 * formatters the table uses, and there is no second copy of the row shape here to
 * drift (the failure `dto/queries.go` names as its own reason for embedding).
 * Everything new on this page is exactly those five fields.
 *
 * ── A3's ruling, and the one function that absorbs it ─────────────────────
 *
 * The route addresses `(namespace, cluster, fingerprint)` plus optional `?db=`
 * and `?user=`; with both omitted the header's `database` and `user` name the
 * highest-`total_exec_ms` `(datname, usename)` pair that fingerprint has in that
 * cluster, ties broken lexicographically (`requirements.md:203`, A3's ruling on
 * the question `internal/api/query_detail.go:91` routed). Two things follow, and
 * both are handled by keeping param extraction in one exported function:
 *
 *   - the two optionals arrive in `UrlState` when A4 widens it (the standing ask;
 *     `QueryUrlPatch` on the Queries page already declares `database`/`user`), so
 *     `detailParamsFrom` reads them through the same widening cast that page uses
 *     and needs no other change when they become real fields;
 *   - the store's selection rule is the *server's* answer, not this page's: the
 *     page renders whatever `QueryDetailView` names, which is the point of the
 *     embedding. Nothing here re-ranks rows.
 *
 * ── mounting ──────────────────────────────────────────────────────────────
 *
 * `routes.ts:202-214` holds the entry (`page: "query-detail"`,
 * `requirement: "R10.7"`, `path: "/c/:ns/:name/queries/:fingerprint"`) and its
 * `component:` is this file — the file-plus-entry pair that replaced the old
 * `App.tsx` if-chain. The flip A4 owed this file has happened.
 *
 * ── R5.6 on the load card ────────────────────────────────────────────────
 *
 * The load block is the one on this page with an export story, so it is the one
 * that mounts R5.6's `ChartToolbar`: drag-to-zoom over the six frames, a CSV of
 * the plotted minutes, a PNG of the column, and the R9.5 deep link. The toolbar
 * renders the card head and the plot frame, so the section keeps only the
 * `data-panel` and `aria-labelledby` attributes this page's contract with its own
 * tests needs, and the chart renders with `renderCard={false}`.
 *
 * Two of the four controls need a decision from the page rather than from the
 * component. The un-zoomed window is the span the series covers
 * (`seriesWindow`), not the URL's range: the samples are per minute and the store
 * answers what it has. And a zoom that outlives its data — the series refetches
 * to a shorter span — is dropped back to the full window rather than clamped into
 * it, because a clamped window is a range the reader never chose and never saw
 * change.
 */

import { useMemo, useState, type ReactElement } from "react";

import type { QueryDetailView, QuerySeries, QuerySeriesPoint } from "../api/types";
import { buildPath, type PageProps } from "../routes";
import type { UrlState } from "../state/urlState";
import { useQueryDetail } from "../state/useQueryDetail";
import { seriesParamsFor, useQuerySeries } from "../state/useQuerySeries";
import { formatTimestamp, utcTitle } from "../lib/format";

import {
  ChartToolbar,
  PER_QUERY_EXECUTION_METRIC,
  perQueryPromql,
  PROMETHEUS_METRICS_QUERY_PATH,
  type TimeWindow,
} from "../components/ChartToolbar";
import {
  exportLoadPng,
  loadCsvTable,
  loadEmptyNote,
  minutesLabel,
  QueryLoadChart,
  seriesWindow,
  sliceSeries,
} from "../components/QueryLoadChart";
import { LatencyHistogram } from "../components/LatencyHistogram";
import { PlanList } from "../components/PlanList";
import { RecommendationList } from "../components/RecommendationList";
import { StatePanel, type FetchPhase, type PanelCopy, type PanelState } from "../components/StatePanel";

/** The pre-response and failed frames' copy, in `StatePanel`'s table shape.
 *  The page's payload is one fingerprint's detail, so the two states the frame
 *  can be in are named for it — "Could not load the queries" (the list page's
 *  wording) would be about a page the reader is not on. The three keys the
 *  frame can never reach carry the same sentence as `loading`, so the record
 *  type-checks against `StatePanel`'s without the page inventing states it
 *  cannot render; the `StatePanel` call below only ever passes `loading` or
 *  `error`. */
const QUERY_DETAIL_COPY: Record<Exclude<PanelState, "ready">, PanelCopy> = {
  loading: {
    title: "Loading query detail",
    body: "Reading GET /api/v1/insights/queries/{fingerprint} for the fingerprint this URL names.",
  },
  empty: {
    title: "Loading query detail",
    body: "Reading GET /api/v1/insights/queries/{fingerprint} for the fingerprint this URL names.",
  },
  partial: {
    title: "Loading query detail",
    body: "Reading GET /api/v1/insights/queries/{fingerprint} for the fingerprint this URL names.",
  },
  unavailable: {
    title: "Loading query detail",
    body: "Reading GET /api/v1/insights/queries/{fingerprint} for the fingerprint this URL names.",
  },
  error: {
    title: "Could not load the query detail",
    body: "GET /api/v1/insights/queries/{fingerprint} did not answer for this fingerprint.",
    action: "Retry",
  },
};

/** Everything the R10.7 route is addressed by, in one shape.
 *
 *  The three required parts are R8.2's route (`query_detail.go:69` takes the
 *  fingerprint as a path segment and `namespace`/`cluster` as required query
 *  parameters, because R3.4 makes a fingerprint canonical *within* a cluster);
 *  the two optional ones are A3's ruling, which exists so a viewer filtered to
 *  one user in R10.6's table gets a detail page whose header agrees with the
 *  filter they arrived through. */
export interface QueryDetailUrlParams {
  namespace: string;
  cluster: string;
  fingerprint: string;
  /** A3's `?db=`. Absent until `urlState.ts` grows the field (the ask on A4 that
   *  `QueryUrlPatch.database` on the Queries page already declares). */
  db?: string;
  /** A3's `?user=`. Same status as `db`. */
  user?: string;
}

/** The single place this page turns URL state into route params.
 *
 *  Exported and alone on purpose. The coordinator's instruction on the A3 open
 *  item was to keep param extraction in one function so a ruling that changes the
 *  route's parameter set is a one-line change; the ruling came in (optional
 *  `?db=`/`?user=`) and this is the function that changed. Every future
 *  discriminator — a pod, an instance role, a window — lands here and nowhere
 *  else in the page.
 *
 *  Returns null when the triple is incomplete: a detail page with no fingerprint
 *  has nothing to render, and `buildPath` already refuses to build one (it returns
 *  `/` for a cluster with no `/`), so the page can ask the same question the
 *  router asks rather than keeping a second rule. */
export function detailParamsFrom(state: UrlState): QueryDetailUrlParams | null {
  const fingerprint = (state.row ?? "").trim();
  if (fingerprint === "") return null;
  // `state.cluster` is the `namespace/name` form R10.16's URLs use (`null` on a
  // fleet-scoped URL, which is why the detail page's params can be absent at all);
  // `buildPath` splits it the same way, so the two directions of the route agree by
  // construction rather than by two copies of the split rule.
  const clusterId = state.cluster ?? "";
  if (clusterId === "" || !clusterId.includes("/")) return null;
  const [namespace = "", cluster = ""] = clusterId.split("/");
  if (namespace === "" || cluster === "") return null;

  // `db`/`user` are read through a widening cast because `UrlState` does not
  // declare them yet. The Queries page uses the identical pattern for
  // `database` (`currentDatabase`), so this is the house way of reading a field
  // the URL carries and the type does not — and it deletes itself when A4 widens
  // the type, at which point `state.db` typechecks directly.
  const extra = state as UrlState & { db?: string; user?: string };
  const db = extra.db?.trim() || undefined;
  const user = extra.user?.trim() || undefined;

  return { namespace, cluster, fingerprint, db, user };
}

export interface QueryDetailPageProps extends PageProps<QueryDetailView> {
  /** This fingerprint's per-minute series, from R8.11's batched route requested
   *  with one `fingerprints=` value.
   *
   *  A prop, not a field on `QueryDetailView`, because the DTO cannot inline it:
   *  `web/src/api/types.ts:644` says so outright — "There is no `points`/`series`
   *  field here… `QuerySeries` is declared in `internal/api`, which imports this
   *  package, so referencing it from here is an import cycle. Ask the series
   *  endpoint for the chart instead of expecting it on this object."
   *
   *  The page now asks. It calls `useQuerySeries` with a batch of one — the
   *  fingerprint the URL names, which is `web/src/api/client.ts:501-502`'s "the
   *  one R10.7's detail chart reuses with a batch of one" — and this prop is the
   *  caller's override, the same role `fixtureOverride` plays for the payload.
   *  When neither has one, the load panel renders R10.13's one-line explanation
   *  rather than a blank frame. */
  series?: QuerySeries;
}

/** R10.7's Query Detail page. */
export function QueryDetailPage(props: QueryDetailPageProps): ReactElement {
  const { state } = props;

  // The extraction is one function (A3's ruling lives in it) and it is memoised
  // because `useQueryDetail.ts:92-101` makes params identity load identity: a
  // fresh object per render is a fresh `load` per render, and `load` calls
  // `setState`, so that is a render loop and not merely an extra request.
  const params = useMemo(() => detailParamsFrom(state), [state]);
  // The page's own extraction, not the hook file's `detailParamsFrom`: the two
  // agree on the required triple, and this one also carries A3's optional
  // `?db=`/`?user=`, which `client.ts:430`'s `QueryDetailParams` accepts
  // structurally and the route documents. Importing the hook's version would
  // shadow this exported one and drop the two optionals A3 ruled on.
  const { state: detail, refresh } = useQueryDetail(props.cfg, params);
  // Three states, distinguishable on screen (2026-12-27): the caller's pin
  // (`fixtureOverride`), the hook's payload — `null` until the fetch lands,
  // *or failed*, told apart by `phase` and `error` — and nothing. The page used
  // to render `?? FIXTURE_QUERY_DETAIL` for both null cases, so a failed fetch
  // and an in-flight fetch both drew a header around the fixture's SQL.
  const view: QueryDetailView | null =
    props.fixtureOverride ?? (props.cfg.source === "fixture" ? detail.detail : null);

  // R8.11's batch of one, for the load chart. Memoised under the same rule as the
  // params above: the fingerprint array is the fetch params' first argument, so
  // building it inline in the render body would hand the params a fresh array on
  // every render even when nothing else changed.
  const seriesParams = useMemo(
    () => seriesParamsFor(params === null ? [] : [params.fingerprint], state),
    [params, state],
  );
  const { state: seriesData } = useQuerySeries(props.cfg, seriesParams);
  // The batch envelope is keyed by fingerprint; this page wants the one entry
  // whose fingerprint matches the payload it is rendering, not the first entry in
  // the envelope — the two differ as soon as the URL and the payload disagree.
  const series =
    props.series ??
    seriesData.series?.data.find((entry) => entry.fingerprint === (view?.fingerprint ?? params?.fingerprint));

  // ── R5.6's load window ────────────────────────────────────────────────────
  //
  // The un-zoomed window is the span the samples cover, so it is derived from
  // the data rather than from `state.range`: the URL's range is the request's
  // window and the store answers what it has, which is not the same interval.
  //
  // A zoom outlives its data whenever the series refetches to a shorter span.
  // It is dropped rather than clamped into the new full window, because a
  // clamped window is a range the reader never drew and never saw change — the
  // toolbar's own `Reset zoom` restores `fullWindow`, and dropping makes the two
  // agree instead of disagreeing after a refetch.
  const points = useMemo<readonly QuerySeriesPoint[]>(() => series?.points ?? [], [series]);
  const fullLoadWindow = useMemo<TimeWindow>(() => seriesWindow(points), [points]);
  const [zoom, setZoom] = useState<TimeWindow | null>(null);
  const loadWindow = useMemo<TimeWindow>(
    () =>
      zoom !== null && zoom.start >= fullLoadWindow.start && zoom.end <= fullLoadWindow.end
        ? zoom
        : fullLoadWindow,
    [fullLoadWindow, zoom],
  );
  // The chart takes the slice, not the whole series: R5.6's zoom is the page's
  // decision and the chart's only knowledge is what it is handed. The CSV takes
  // the same slice, so an export carries the minutes the frames are drawing and
  // not the minutes the store happened to answer.
  const plot = useMemo<QuerySeries | undefined>(
    () => (series === undefined ? undefined : { ...series, points: sliceSeries(points, loadWindow) }),
    [loadWindow, points, series],
  );
  const loadCsv = useMemo(() => loadCsvTable(plot?.points ?? []), [plot]);

  // Every hook above runs before this return: a hook below an early return is a
  // different hook count between renders, which is the rule `Fleet.tsx:66-67`
  // states for its column menu. A detail URL with no fingerprint has nothing to
  // render and no fixture to render either — `useQueryDetail` answers `idle` for
  // null params and never fetches (`useQueryDetail.ts:123-127`), so the page says
  // so instead of drawing a header around the fixture.
  if (params === null) return <NoSuchQuery {...props} />;

  // The frame before the first response, and the frame after a failed one: the
  // breadcrumb and the fingerprint the URL names are known — the URL is the
  // request's own key — and everything below them is R10.12's loading or error
  // panel. There is no fixture header to draw around any more: the page used to
  // render `FIXTURE_QUERY_DETAIL`'s SQL under this URL's breadcrumb, which is
  // the 2026-12-27 defect in its most literal form (a page titled with a query
  // that was never fetched).
  if (view === null) {
    const phase: FetchPhase = props.fixtureOverride !== undefined ? "ready" : detail.phase;
    return (
      <div className="page" data-page="query-detail" data-fingerprint={params.fingerprint}>
        <header className="page-head">
          <div>
            <p className="breadcrumb">
              <a className="cluster-link" href="/">
                Fleet
              </a>
              <span aria-hidden> / </span>
              <a className="cluster-link" href={buildPath("cluster", state.cluster ?? "", null)}>
                {state.cluster ?? ""}
              </a>
              <span aria-hidden> / </span>
              <a className="cluster-link" href={buildPath("queries", state.cluster ?? "", null)}>
                Queries
              </a>
              <span aria-hidden> / </span>
              <span>Query Detail</span>
            </p>
            <h1 className="page-title mono" title={params.fingerprint}>
              {params.fingerprint}
            </h1>
          </div>
        </header>
        <StatePanel
          state={phase === "error" ? "error" : "loading"}
          error={detail.error ?? undefined}
          onAction={refresh}
          copy={QUERY_DETAIL_COPY}
        />
      </div>
    );
  }

  // R10.24's trail is literally "Fleet → Cluster → Query Detail". The Queries
  // list sits between the cluster and the detail — it is the page that links here
  // (R10.6's row click patches `page: "query-detail"`), and R10.16's path
  // `/c/:ns/:name/queries/:fingerprint` spells the same level — so the crumb
  // renders four levels: the spec's three plus the list the route passes through.
  const clusterId = `${view.namespace}/${view.cluster}`;

  // Nothing to plot: no series at all, or a series with no samples in it. Both
  // cases hand the toolbar no children, which is what disables Download PNG — a
  // frame holding only R10.13's sentence has nothing to photograph — and both
  // disable the zoom and the deep link, which then name their own reason
  // (R10.12) instead of arming a gesture over an empty frame or linking a window
  // of `1970-01-01T00:00:00Z` for both bounds.
  const empty = plot === undefined || plot.points.length === 0;
  const promql = empty ? "" : perQueryPromql(PER_QUERY_EXECUTION_METRIC);

  return (
    // The extracted params are on the element so the extraction is observable
    // without exporting a test-only render: this is the value `useQueryDetail`
    // passes to `client.ts:439`'s `fetchQueryDetail` as `params.fingerprint`, and
    // a page that parsed the URL into a local and never used it is the bug a test
    // should catch. The value shown in the header is the payload's own
    // fingerprint, so the two agree only if the extraction is right.
    <div className="page" data-page="query-detail" data-fingerprint={params.fingerprint}>
      <header className="page-head">
        <div>
          <p className="breadcrumb">
            <a className="cluster-link" href="/">
              Fleet
            </a>
            <span aria-hidden> / </span>
            <a className="cluster-link" href={buildPath("cluster", clusterId, null)}>
              {clusterId}
            </a>
            <span aria-hidden> / </span>
            <a className="cluster-link" href={buildPath("queries", clusterId, null)}>
              Queries
            </a>
            <span aria-hidden> / </span>
            <span>Query Detail</span>
          </p>

          {/* R10.7's header is four fields. Three come from the embedded
              QueryView (fingerprint, database) and the detail-only half (user,
              firstSeen); the fourth is the page title. The SQL text is the
              natural title — a page titled with a SHA-256 is not scannable — so
              the title is the statement and the fingerprint is a labelled field
              under it, which is also what makes the header's own copy auditable:
              the two halves of the payload are both visible, not one. */}
          <h1 className="page-title" title={view.query}>
            {view.query}
          </h1>

          <dl className="detail-header" data-testid="detail-header">
            <dt>Fingerprint</dt>
            <dd className="mono" title={view.fingerprint}>
              {view.fingerprint}
            </dd>
            <dt>Database</dt>
            <dd>{view.database}</dd>
            {/* R3.12 folds the user into the tag on the list view and only the
                detail view shows it (`types.ts:654`); A3's ruling makes this the
                highest-load user of the fingerprint unless `?user=` named one. */}
            <dt>User</dt>
            <dd>{view.user ?? "—"}</dd>
            <dt>First seen</dt>
            <dd title={utcTitle(view.firstSeen)}>{formatTimestamp(view.firstSeen)}</dd>
            {view.queryid !== undefined && (
              <>
                <dt>queryid</dt>
                <dd className="mono">{view.queryid}</dd>
              </>
            )}
            <dt>Truncated</dt>
            <dd>{view.truncated ? "yes" : "no"}</dd>
          </dl>
        </div>
      </header>

      {/* The four blocks, in R10.7's own order: load chart, latency, plans,
          recommendations. Each is its own card and its own component file, so a
          reviewer can audit one requirement at a time. The load card is the one
          R5.6's toolbar owns, so its section carries the toolbar's head and only
          the attributes this page's contract with its own tests needs. */}
      <section className="card" data-panel="load" aria-labelledby="qd-chart-title">
        <ChartToolbar
          titleId="qd-chart-title"
          title="Load"
          /* The catalogue's own text and not a re-typed expression: the route
             matches on the whole string, so a `fingerprint=` matcher added here
             would be a 400 rather than this row's rate. Which is why the note
             says what the link names instead of leaving it to be assumed. */
          promql={promql}
          window={loadWindow}
          fullWindow={fullLoadWindow}
          onWindowChange={empty ? undefined : setZoom}
          /* Gated with the other three, for the same reason the PNG is: an empty
             payload's CSV is a header row and nothing else, and a control whose
             file has no data in it is the same control as one with nothing to
             photograph. */
          csv={empty ? undefined : loadCsv}
          /* The six frames stacked into one image, rather than the generic
             path's single `<svg>` — the card is six of them in a column and a
             plot of one frame is not the plot. */
          exportPng={exportLoadPng}
          metricsPath={PROMETHEUS_METRICS_QUERY_PATH}
          note="Per-minute samples for this fingerprint (R8.11's series endpoint). The deep link names R9.5's per-query execution-time entry — the family these numbers come from — because the route matches the catalogue's whole expression and cannot carry this row's fingerprint alone."
          /* The count is the minutes the panel is showing, which is the whole
             series until a zoom narrows it — the same number the frames draw. */
          actions={
            series === undefined ? undefined : (
              <span className="card-meta num">{minutesLabel(plot?.points.length ?? 0)}</span>
            )
          }
          emptyNote={loadEmptyNote(series)}
        >
          {empty ? undefined : <QueryLoadChart series={plot} renderCard={false} />}
        </ChartToolbar>
      </section>
      <LatencyHistogram latency={view.latency} />
      <PlanList plans={view.plans} planChanges={view.planChanges} />
      <RecommendationList
        recommendations={view.recommendations}
        namespace={view.namespace}
        cluster={view.cluster}
      />
    </div>
  );
}

/** A query-detail URL that names no fingerprint.
 *
 *  `withState` already degrades such a URL to the Queries list
 *  (`useQueryDetail.ts:76-78`), so this is the hand-typed case the router cannot
 *  fix on its own. The frame says what is missing and offers the way back, the
 *  same shape `ClusterDetail.tsx`'s `UnknownCluster` uses for a cluster that is
 *  not in the snapshot — a detail page with no subject is a page state, and
 *  rendering the fixture under a heading the URL does not name would be the
 *  quieter wrong answer. */
function NoSuchQuery({ state, onPatch }: PageProps<QueryDetailView>) {
  return (
    <section className="card">
      <div className="card-head">
        <h2 className="card-title">Query Detail</h2>
      </div>
      <p className="card-note">
        This URL does not name a fingerprint
        {state.cluster === null ? "" : ` in ${state.cluster}`}.
      </p>
      <button
        type="button"
        className="btn"
        onClick={() => onPatch({ page: "queries", cluster: state.cluster })}
      >
        Back to Queries
      </button>
    </section>
  );
}

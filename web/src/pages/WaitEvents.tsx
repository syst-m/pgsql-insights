/* The Wait Events page — R10.9's cluster page (requirements.md:422), the tenth of
 * R10.3's fourteen (web/src/routes.ts:228-238).
 *
 * What it renders, and from what. The route row names
 * `GET /api/v1/insights/wait-events` as its `endpoint:` and `phase: "6a"`, and
 * for most of its life the page borrowed: the coordinator's ruling on this page
 * was "render it from `ActiveQueriesResponse` (`web/src/api/client.ts:672`),
 * grouped. No A2 path, no A1 DTO." The ruling's own end date arrived — R4.3's
 * route landed (`6002a30`) and `fetchWaitEvents` (`web/src/api/client.ts:972`)
 * serves the page its own body — so the page calls that fetcher through
 * `useWaitEventsFetch` below, and the bars come off the payload's own cells via
 * `waitBuckets` (`web/src/components/WaitEventsChart.tsx:162`), whose grouping is
 * the rollup the producer ran rather than one recomputed here. The ruling named
 * the migration: this file's `resp` line and its `PageProps<…>` argument are the
 * two places that change; the chart and the drill take buckets, not a payload, so
 * neither of them moves.
 *
 * The page is four stacked blocks, in the order R10.9's sentence reads them:
 *
 *   1. `PageHeader` — R10.21's `meta.generatedAt` stamp over the cluster crumb.
 *   2. `WaitEventsChart` — the "donut/bar by `wait_event_type`" half.
 *   3. G12's wait-event-type table (`436a3d1`) — the tab's Enterprise-Plus
 *      columns, the fourth `RollupTable` mount: avg time in wait, total time in
 *      wait, wait event type count, percent load. It fetches its own route
 *      (`fetchWaitEventTypes`) through `useWaitEventTypesFetch` below, because
 *      `WaitEventsResponse` carries no such rollup — the page's `resp` stays
 *      the session payload and the section takes its own. It has no banner and
 *      no panel of its own: the page's banner belongs to R10.9's payload, and a
 *      failed types fetch holds its previous frame (R10.22's rule again) with
 *      the contract fixture underneath until the first good one lands.
 *   4. The drill — "a drill to per-event counts and the sessions currently in
 *      each": the selected bucket's per-event table (R4.3's second tab) above the
 *      session table (R10.20's column menu governs that one, since it is the wide
 *      table).
 *
 * Why the drill is a section and not a route. R10.9 puts the drill *inside* the
 * Wait Events page ("with a drill to…"), and R10.3's table has one wait-events
 * route, so the drill is page state (`selectedKey`) rather than a URL slot — the
 * same reason `web/src/pages/ActiveQueries.tsx:232-236` keeps its row
 * confirmation out of the URL: R10.16's URL grammar has no slot for it, and a
 * second route would need a requirement to justify it.
 */

import { useCallback, useEffect, useMemo, useRef, useState, type ReactElement } from "react";

import {
  fetchWaitEventTypes,
  fetchWaitEvents,
  type ClientConfig,
  type WaitEventTypesParams,
  type WaitEventsParams,
} from "../api/client";
import { SESSION_NOUN, WAIT_EVENT_TYPE_NOUN } from "../api/envelope";
import type {
  Envelope,
  SessionView,
  WaitEventTypeView,
  WaitEventsResponse,
} from "../api/types";
import { buildPath, type PageProps } from "../routes";
import type { UrlState } from "../state/urlState";
import type { Phase } from "../state/useFleet";
import {
  formatDurationMs,
  formatNumber,
  formatPercent,
  formatTimestamp,
  utcTitle,
  NULL_VALUE,
} from "../lib/format";
import { ColumnMenu, type ColumnDef, useColumnVisibility } from "../components/ColumnMenu";
import { ShortcutHelp, useKeyboardShortcuts } from "../components/KeyboardShortcuts";
import { RollupTable, clusterPairFrom, windowFrom } from "../components/RollupTable";
import {
  RefreshErrorBanner,
  copyFor,
  deriveWaitEventsPanelState,
  StatePanel,
  WAIT_EVENTS_COPY,
  type FetchPhase,
} from "../components/StatePanel";
import { SessionStatusChip } from "../components/StatusGlyph";
import { WaitEventsChart, waitBuckets, type WaitBucket } from "../components/WaitEventsChart";

/** The payload is the cluster's live wait-event rollup — the same live snapshot
 *  R4.1's read answers — so its freshness keeps R10.8's cadence: the borrowed
 *  body was polled every 15 s and the page's own route is polled on the same
 *  interval, on a page that does not itself have a named one. Passing the number
 *  (rather than taking the hook's default) is what keeps the header's rendered
 *  "refreshes every 15 s" and the actual poll one value with two uses, exactly as
 *  `web/src/pages/ActiveQueries.tsx:95` does for the page R10.8 names. */
const POLL_MS = 15_000;

/** The wide table's columns (R10.20).
 *
 *  Every key/label pair here is copied from `ACTIVE_COLUMNS`
 *  (`web/src/pages/ActiveQueries.tsx:122`) rather than re-invented, because a
 *  column that exists on two pages has one name: `pid` is "PID" on both or the
 *  two menus disagree about the same cell.
 *
 *  `action` renders the R4.5 gate *value* (`row.action`), not the Terminate
 *  button: the affordance is R4.5's and lives on the page R4.5 names, and a
 *  second copy of a mutation UI on a read-only page is a second thing to keep in
 *  sync. The value is still worth a column because it answers "could this session
 *  have been terminated", which the chart's bucket cannot.
 */
export const WAIT_EVENTS_COLUMNS: readonly ColumnDef[] = [
  { key: "pid", label: "PID", required: true },
  { key: "waitEvent", label: "Wait event" },
  { key: "query", label: "Query" },
  { key: "status", label: "Status" },
  { key: "database", label: "Database" },
  { key: "userName", label: "User name" },
  { key: "queryDurationSeconds", label: "Query duration" },
  { key: "applicationName", label: "Application name" },
  { key: "action", label: "Action" },
];

/** The default visible set (R10.20's "documented default column set"), mirrored
 *  in `DEFAULTS["wait-events"]` (`web/src/components/ColumnMenu.tsx:128`). Six of
 *  the nine: the two that identify the row (pid, the pair the chart bucketed it
 *  by), the two that say what it is doing (query, status), and the two that say
 *  where (database, action). `queryDurationSeconds` and `applicationName` are off
 *  by default for the reason `ACTIVE_COLUMNS` gives for its own duration columns —
 *  the chart above already carries the timing, and the drill answers "which
 *  sessions", not "for how long". */
export const WAIT_EVENTS_DEFAULTS: readonly string[] = [
  "pid",
  "waitEvent",
  "query",
  "status",
  "database",
  "action",
];

/** G12's column set: `WaitEventTypeView`'s five fields in the order the DTO
 *  (`internal/api/dto/wait_events.go`) declares them — the identity first, then
 *  the four Enterprise-Plus numbers R4.3's tab exists to answer with. The four
 *  labels are the openapi entry's own wording ("`Avg time in wait`",
 *  "`Total time in wait`", wait event type *count*, "percent load"), spelled
 *  out rather than abbreviated the way the chart's axes need to be: a header
 *  cell has the room and the entry named them.
 *
 *  Mirrored byte-for-byte by `DEFAULTS["wait-event-types"]`
 *  (`web/src/components/ColumnMenu.tsx`); unlike the four-family above, all
 *  five are on by default, because the table *is* the five columns. */
export const WAIT_EVENT_TYPE_COLUMNS: readonly ColumnDef[] = [
  { key: "waitEventType", label: "Wait event type", required: true },
  { key: "avgTimeInWaitMs", label: "Avg time in wait" },
  { key: "totalTimeInWaitMs", label: "Total time in wait" },
  { key: "count", label: "Wait event type count" },
  { key: "pctLoad", label: "% load" },
];

/** One cell of G12's table, by column key. Exported and pure for the reason
 *  `Databases.tsx` exports its own: the formatting rules are then assertable
 *  without a table.
 *
 *  The three rules that carry decisions in them: `waitEventType` is the
 *  identity, `trunc`-bounded like every other rollup page's identity cell;
 *  the two durations go through `formatDurationMs`, the one formatter in
 *  `lib/format.ts` that renders 1290000 ms as a duration; `count` takes
 *  `formatNumber` with no decimals because it is a count — the same split
 *  `timesCalled` gets in `loadCellFor` — while `pctLoad` goes through
 *  `formatPercent` and the fixture's rows sum to exactly 100.0, so the column
 *  reads as the partition it is. */
export function waitTypeCell(row: WaitEventTypeView, key: string): ReactElement | string {
  switch (key) {
    case "waitEventType":
      return (
        <span className="trunc" title={row.waitEventType}>
          {row.waitEventType}
        </span>
      );
    case "avgTimeInWaitMs":
      return formatDurationMs(row.avgTimeInWaitMs);
    case "totalTimeInWaitMs":
      return formatDurationMs(row.totalTimeInWaitMs);
    case "count":
      return formatNumber(row.count);
    case "pctLoad":
      return formatPercent(row.pctLoad);
    default:
      return NULL_VALUE;
  }
}

export type WaitEventsPageProps = PageProps<WaitEventsResponse>;

export function WaitEventsPage(props: WaitEventsPageProps): ReactElement {
  const { state } = props;

  // Every hook above every early return — the rule `web/src/pages/ActiveQueries.tsx:232-236`
  // documents after being bitten by it: a render that turns a malformed URL into
  // a valid one renders more hooks than the render before it and throws.
  const params = useMemo(() => clusterPairFrom(props.state), [props.state]);
  const { state: data, refresh } = useWaitEventsFetch(props.cfg, params, POLL_MS);
  // Three states, distinguishable on screen (2026-12-27): the caller's pin
  // (`fixtureOverride`), the hook's payload — `null` until the fetch lands,
  // *or failed*, told apart by `phase` and `error` — and nothing. The page used
  // to render `?? FIXTURE_WAIT_EVENTS` for both null cases, which made a failed
  // fetch and an in-flight fetch both look like live data.
  const resp: WaitEventsResponse | null =
    props.fixtureOverride ?? (props.cfg.source === "fixture" ? data.waitEvents : null);
  const phase: FetchPhase = props.fixtureOverride !== undefined ? "ready" : data.phase;
  const columns = useColumnVisibility({
    viewId: "wait-events",
    columns: WAIT_EVENTS_COLUMNS,
  });
  const [selectedKey, setSelectedKey] = useState<string | null>(null);

  // One grouping, computed once, feeding both the bars and the drill — so the
  // number on a bar and the rows under it cannot come from different passes.
  // `resp` is null until the first response lands, and no buckets is the honest
  // answer for a frame that has no payload to group.
  const buckets = useMemo(() => (resp === null ? [] : waitBuckets(resp)), [resp]);

  // Nothing selected yet: the largest bucket is open. A drill that starts closed
  // shows an empty half-page on first paint, and the bucket the chart just drew a
  // full-width bar for is the one a reader arriving on this page is asking about.
  //
  // It moved up from below the early returns for R10.25: the keyboard hook needs
  // the drill's rows, the drill's rows come from `selected`, and a hook cannot
  // live below a `return` that some renders take and some do not.
  const selected = buckets.find((b) => b.key === selectedKey) ?? buckets[0] ?? null;

  // R10.25's keyboard layer: one cursor for the page, on the drill's session
  // rows. The chart's bars are not rows — `j`/`k` move through a table — and the
  // chart already owns its own Enter (its hit rects are `role="button"`). No `t`:
  // the route takes no window, and no `onClose`: the drill is a section, not an
  // overlay, so there is nothing for `Esc` to close.
  const kb = useKeyboardShortcuts({
    rows: selected === null ? [] : selected.sessions.map((s) => String(s.pid)),
  });

  // G12's section fetches its own route. `params` above names the cluster and
  // nothing else — the wait-events route declares no window — so the types
  // params carry the window too, derived here exactly as `databasesParamsFrom`
  // derives its own. Memoised on `[props.state]` for the same reason the
  // `params` above is: a fresh object per render is a refetch per render, and
  // `load` calls `setState`.
  const typesParams = useMemo(() => waitEventTypesParamsFrom(props.state), [props.state]);
  const { state: typesData } = useWaitEventTypesFetch(props.cfg, typesParams);
  // The same three-state rule as the page payload above, applied to G12's
  // section: the fetched rows once they land (the fixture arm of
  // `fetchWaitEventTypes` serves the contract's own bytes, so a fixture-mode
  // render still shows them), and nothing before. The old
  // `?? FIXTURE_WAIT_EVENT_TYPES.data` filled the pre-response and failed
  // frames with the fixture's rows, which read as live data (the 2026-12-27
  // defect). There is no `fixtureOverride` for this section — `PageProps`
  // carries one payload — so the two arms are the hook's and the empty.
  const typeRows: readonly WaitEventTypeView[] = typesData.waitTypes?.data ?? [];

  if (params === null) {
    return (
      <div className="page" data-page="wait-events">
        <PageHeader state={state} resp={resp} />
        <NoCluster {...props} />
      </div>
    );
  }

  const panel = deriveWaitEventsPanelState({
    phase,
    waitEvents: resp,
    error: data.error ?? undefined,
  });
  const bannerCopy =
    panel === "partial" && resp !== null
      ? copyFor(
          panel,
          { meta: resp.meta, data: resp.sessions },
          WAIT_EVENTS_COPY,
          SESSION_NOUN,
        )
      : copyFor(panel, undefined, WAIT_EVENTS_COPY, SESSION_NOUN);
  // R10.22's hold-previous arm: a *refresh* that failed keeps the last good
  // frame and says so in a banner.
  const refreshFailed = phase === "error" && resp !== null;

  if (panel === "loading" || panel === "empty" || panel === "error") {
    return (
      <div className="page" data-page="wait-events">
        <PageHeader state={state} resp={resp} />
        <StatePanel
          state={panel}
          error={data.error ?? undefined}
          onAction={refresh}
          copy={WAIT_EVENTS_COPY}
        />
      </div>
    );
  }

  return (
    <div className="page" data-page="wait-events">
      <PageHeader state={state} resp={resp} />

      {refreshFailed && data.error !== null && <RefreshErrorBanner error={data.error} />}

      {bannerCopy !== null && (
        <div className="banner" role="status">
          <strong>{bannerCopy.title}</strong>
          <span>{bannerCopy.body}</span>
        </div>
      )}

      <WaitEventsChart
        buckets={buckets}
        selectedKey={selected?.key ?? null}
        onSelect={setSelectedKey}
      />

      {/* No `cursor` prop: R10.25's cursor is the page's one cursor and it is on
          the drill's session rows, the tables `j`/`k` move through. The G12
          section is an aggregate with no detail route, so the hook no-ops on it
          exactly as it does on `DatabasesPage`'s rollup rows. */}
      <RollupTable
        subject="wait-event-types"
        title="Wait event types"
        noun={WAIT_EVENT_TYPE_NOUN}
        rows={typeRows}
        allColumns={WAIT_EVENT_TYPE_COLUMNS}
        cellFor={waitTypeCell}
        rowKey={(row) => row.waitEventType}
        caption={`Wait event types reported for ${params.namespace}/${params.cluster}`}
      />

      {selected !== null && (
        <Drill bucket={selected} columns={columns} cursor={kb.cursor} />
      )}

      {kb.helpOpen && <ShortcutHelp onClose={() => kb.setHelpOpen(false)} />}
    </div>
  );
}

/* ── header ─────────────────────────────────────────────────────────────────── */

/** The header block, in the shape `web/src/pages/ActiveQueries.tsx:394` gives it:
 *  crumb, title, then the R10.21 stamp with the absolute UTC on hover.
 *
 *  The R10.8 refresh indicator is rendered here too. It is R10.8's widget and
 *  R10.8 names the Active Queries page, but the number it prints is this page's
 *  own poll interval (`POLL_MS`), and a header that shows live data without
 *  saying how often it refreshes is the R10.21 case rather than an R10.8 one. */
function PageHeader({
  state,
  resp,
}: {
  state: PageProps["state"];
  /** Nullable: the frame before the first response has no stamp, and the header
   *  says so rather than stamping a fixture's date on a page that has fetched
   *  nothing (the 2026-12-27 defect, in its smallest form). */
  resp: WaitEventsResponse | null;
}): ReactElement {
  return (
    <header className="page-head">
      <div>
        <p className="breadcrumb">
          <a className="cluster-link" href="/">
            Fleet
          </a>
          <span aria-hidden> / </span>
          {state.cluster !== null && (
            <>
              <a className="cluster-link" href={buildPath("cluster", state.cluster, null)}>
                {state.cluster}
              </a>
              <span aria-hidden> / </span>
            </>
          )}
          <span>Wait Events</span>
        </p>
        <h1 className="page-title">Wait Events</h1>
        {resp === null ? (
          <p className="page-meta">
            No payload has been fetched for this cluster yet.
            <span className="refresh-indicator" data-poll-ms={POLL_MS}>
              {" · refreshes every "}
              {Math.round(POLL_MS / 1000)} s
            </span>
          </p>
        ) : (
          <p className="page-meta" title={`${resp.meta.generatedAt} UTC`}>
            Data as of {formatTimestamp(resp.meta.generatedAt)}
            <span className="refresh-indicator" data-poll-ms={POLL_MS}>
              {" · refreshes every "}
              {Math.round(POLL_MS / 1000)} s
            </span>
          </p>
        )}
      </div>
    </header>
  );
}

/** The URL names no cluster, or names one that is not a namespace/name pair.
 *
 *  Same wording shape as `web/src/pages/ActiveQueries.tsx:803`'s `NoCluster`, with
 *  this route's sentence: the payload is one cluster's `pg_stat_activity`, so
 *  there is no fleet-wide form of this page either. */
function NoCluster({ state, onPatch }: PageProps<WaitEventsResponse>): ReactElement {
  return (
    <section className="card">
      <div className="card-head">
        <h2 className="card-title">Wait Events</h2>
      </div>
      <p className="card-note">
        {state.cluster === null
          ? "This URL does not name a cluster."
          : `“${state.cluster}” is not a namespace/name pair.`}{" "}
        The payload is one cluster's sessions, so there is no fleet-wide form of this
        page to fall back to.
      </p>
      <button type="button" className="btn" onClick={() => onPatch({ page: "fleet", cluster: null })}>
        Back to Fleet
      </button>
    </section>
  );
}

/* ── the drill ──────────────────────────────────────────────────────────────── */

/** R10.9's second half for one bucket: "per-event counts and the sessions
 *  currently in each".
 *
 *  Two tables, because the requirement names two things. The first is R4.3's
 *  per-event rollup inside the bucket (`event` → count → the pids behind it); the
 *  second is the session rows themselves, and it is the wide one, so it is the one
 *  the column menu governs. The per-event table is three columns and needs no
 *  menu — R10.20's "every wide table" is about tables a reader has to scroll.
 *
 *  No virtualisation: `web/src/pages/ActiveQueries.tsx:318-330` windows its table
 *  because that page lists *every* session in the cluster, which is bounded by
 *  `max_connections`. This table lists one bucket's sessions, whose count is
 *  printed on the bar above it, so the whole set is on screen without a window —
 *  and `DensityToggle` is absent for the paired reason: its `ROW_HEIGHT`
 *  (`web/src/components/VirtualList.tsx`) only means something to a window. */
function Drill({
  bucket,
  columns,
  cursor = null,
}: {
  bucket: WaitBucket;
  columns: ReturnType<typeof useColumnVisibility>;
  /** R10.25's keyboard cursor, for the session table below. */
  cursor?: string | null;
}): ReactElement {
  return (
    <section className="card" data-panel="wait-events-drill">
      <div className="card-head">
        <h2 className="card-title">
          {bucket.label}
          {bucket.kind === "named" ? "" : ` — ${bucket.kind}`}
        </h2>
        <div className="card-actions">
          <span className="card-meta num">{bucket.sessions.length} sessions</span>
          <ColumnMenu
            columns={WAIT_EVENTS_COLUMNS}
            visible={columns.visible}
            onChange={columns.setVisible}
          />
        </div>
      </div>

      <div className="table-wrap">
        <table className="data" data-testid="wait-event-rows">
          <caption className="sr-only">Events inside {bucket.label}</caption>
          <thead>
            <tr>
              <th scope="col">Event</th>
              <th scope="col" className="num">
                Sessions
              </th>
              <th scope="col">PIDs</th>
            </tr>
          </thead>
          <tbody>
            {bucket.events.map((e) => (
              <tr key={e.event}>
                <th scope="row">{e.event === "" ? NULL_VALUE : e.event}</th>
                <td className="num">{e.count}</td>
                <td>{e.sessions.map((s) => String(s.pid)).join(", ")}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>

      <div className="table-wrap">
        <table className="data" data-testid="wait-event-sessions">
          <caption className="sr-only">Sessions in {bucket.label}</caption>
          <thead>
            <tr>
              {columns.visible.map((key) => (
                <th key={key} scope="col" className={NUMERIC_COLS.has(key) ? "num" : undefined}>
                  {labelFor(key)}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {bucket.sessions.map((row) => (
              <tr
                key={row.pid}
                data-shortcut-row={String(row.pid)}
                aria-selected={cursor === String(row.pid) || undefined}
              >
                {columns.visible.map((key) => (
                  <td key={key} className={NUMERIC_COLS.has(key) ? "num" : undefined}>
                    {cell(row, key)}
                  </td>
                ))}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </section>
  );
}

/** The columns whose cells are numbers, so they get the `.num` tabular treatment
 *  (`web/src/styles/base.css:62`). Same set as `ACTIVE_COLUMNS`'s numeric
 *  columns, minus the ones this table does not offer. */
const NUMERIC_COLS = new Set(["pid", "queryDurationSeconds"]);

/** A column key's label, from the list that defines both. */
function labelFor(key: string): string {
  return WAIT_EVENTS_COLUMNS.find((c) => c.key === key)?.label ?? key;
}

/** One cell, by column key. Every branch reads a field the DTO has; the only
 *  formatting is duration (the API's fields are seconds, `formatDurationMs` takes
 *  ms) and the timestamp (R10.21's local rendering with the absolute UTC on hover).
 *
 *  `waitEvent` carries the `unknownWaitEvent` marker inline — the same
 *  `?` + title treatment `web/src/pages/ActiveQueries.tsx:702-709` gives it — because
 *  the bucket this row is under was chosen *from* that flag, and a reader looking
 *  at the row needs the qualification on the cell, not only on the bar. */
function cell(row: SessionView, key: string): ReactElement | string {
  switch (key) {
    case "pid":
      return String(row.pid);
    case "query":
      return (
        <span className="query-cell trunc" title={row.query}>
          {row.query}
        </span>
      );
    case "status":
      return <SessionStatusChip status={row.status} blocked={row.blockingPids.length > 0} />;
    case "queryDurationSeconds":
      return formatDurationMs(row.queryDurationSeconds * 1000);
    case "waitEvent":
      return row.unknownWaitEvent ? (
        <span title="Not in pg_wait_events">
          {row.waitEvent === "" ? NULL_VALUE : row.waitEvent}
          <span className="trunc-flag" aria-label="unrecognised wait event">
            ?
          </span>
        </span>
      ) : (
        row.waitEvent === "" ? NULL_VALUE : row.waitEvent
      );
    case "database":
      return row.database;
    case "userName":
      return row.userName;
    case "applicationName":
      return row.applicationName === "" ? NULL_VALUE : row.applicationName;
    case "action":
      return row.action === "" ? NULL_VALUE : row.action;
    case "sourceTime":
      return <span title={utcTitle(row.sourceTime)}>{formatTimestamp(row.sourceTime)}</span>;
    default:
      return NULL_VALUE;
  }
}

/* ── G12's params, and the fetch behind the section ───────────────────────── */

/** URL state → the params `fetchWaitEventTypes` takes: the cluster pair the URL
 *  names plus the `from`/`to` window the range preset names.
 *
 *  The `null` rule is `clusterPairFrom`'s and the reason `databasesParamsFrom`
 *  gives: the route is cluster-scoped and its params take a pair, so there is no
 *  fleet-wide form of the section to fall back to. The window half is why this
 *  function exists beside `activeParamsFrom` (`state/useActiveQueries.ts`): the
 *  session read carries no window at all, and the types rollup spans one. */
export function waitEventTypesParamsFrom(
  state: UrlState,
  now: Date = new Date(),
): (WaitEventTypesParams & { namespace: string; cluster: string }) | null {
  const pair = clusterPairFrom(state);
  if (pair === null) return null;
  return { ...pair, ...windowFrom(state, now) };
}

/* ── the types fetch ───────────────────────────────────────────────────────── */

interface WaitEventTypesFetchState {
  phase: Phase;
  waitTypes: Envelope<WaitEventTypeView> | null;
  error: string | null;
  /** True when a refresh is running over an existing payload (R10.22). */
  refreshing: boolean;
}

export interface UseWaitEventTypes {
  state: WaitEventTypesFetchState;
  /** Force a refresh. Nothing in this section's markup calls it — the section
   *  has no error panel of its own — but the hook is the same shape as the
   *  three it was copied from and a caller that grows one has it ready. */
  refresh: () => void;
}

/** The subject a `WaitEventTypesParams` names: the cluster pair, and nothing
 *  else — `databasesKey` (`pages/Databases.tsx`) in a third vocabulary. */
export function waitEventTypesKey(params: WaitEventTypesParams): string {
  return `${params.namespace ?? ""}/${params.cluster ?? ""}`;
}

/** `fetchWaitEventTypes` (`client.ts`) behind R10.22's refetch envelope.
 *
 *  `useDatabasesFetch`'s body, verbatim in every rule that makes a fetch
 *  correct rather than merely working: abort the previous request when a new one
 *  starts and abort on unmount; R10.22's hold-previous pair (a failed fetch
 *  keeps the last good frame instead of replacing it with an error screen, so
 *  `phase: held === null ? "error" : "ready"`); the `err instanceof Error`
 *  spelling that surfaces a `ContractError` as its own message; `params` in
 *  `load`'s dep list, which is why the caller memoises.
 *
 *  No `pollMs`, like the other rollup pages: R4.3 names no interval for the
 *  tab's Enterprise-Plus columns, and a page that picks one is inventing it. */
export function useWaitEventTypesFetch(
  cfg: ClientConfig,
  params: WaitEventTypesParams | null,
): UseWaitEventTypes {
  const [state, setState] = useState<WaitEventTypesFetchState>({
    phase: "idle",
    waitTypes: null,
    error: null,
    refreshing: false,
  });
  const abort = useRef<AbortController | null>(null);
  const last = useRef<{ key: string | null; waitTypes: Envelope<WaitEventTypeView> | null }>({
    key: null,
    waitTypes: null,
  });

  const load = useCallback(async () => {
    abort.current?.abort();

    if (params === null) {
      last.current = { key: null, waitTypes: null };
      setState({ phase: "idle", waitTypes: null, error: null, refreshing: false });
      return;
    }

    const ctrl = new AbortController();
    abort.current = ctrl;
    const key = waitEventTypesKey(params);
    const held = last.current.key === key ? last.current.waitTypes : null;

    setState({
      phase: held === null ? "loading" : "ready",
      waitTypes: held,
      error: null,
      refreshing: held !== null,
    });

    try {
      const next = await fetchWaitEventTypes(cfg, params, { signal: ctrl.signal });
      if (ctrl.signal.aborted) return;
      last.current = { key, waitTypes: next };
      setState({ phase: "ready", waitTypes: next, error: null, refreshing: false });
    } catch (err) {
      if (ctrl.signal.aborted) return;
      const message = err instanceof Error ? err.message : String(err);
      last.current = { key, waitTypes: held };
      setState({
        phase: held === null ? "error" : "ready",
        waitTypes: held,
        error: message,
        refreshing: false,
      });
    }
  }, [cfg, params]);

  useEffect(() => {
    void load();
    return () => abort.current?.abort();
  }, [load]);

  return { state, refresh: () => void load() };
}

/* ── the wait-events fetch ────────────────────────────────────────────────── */

interface WaitEventsFetchState {
  phase: Phase;
  waitEvents: WaitEventsResponse | null;
  error: string | null;
  /** True when a refresh is running over an existing payload (R10.22). */
  refreshing: boolean;
}

export interface UseWaitEvents {
  state: WaitEventsFetchState;
  /** Force a refresh; the interval below does it on its own. */
  refresh: () => void;
}

/** The subject a `WaitEventsParams` names: the cluster pair, and nothing else —
 *  the same key `waitEventTypesKey` gives, in the route's own vocabulary. */
export function waitEventsKey(params: WaitEventsParams): string {
  return `${params.namespace ?? ""}/${params.cluster ?? ""}`;
}

/** `fetchWaitEvents` (`client.ts:972`) behind R10.22's refetch envelope, plus the
 *  poll the header prints.
 *
 *  `useWaitEventTypesFetch`'s body above in every rule that makes a fetch
 *  correct rather than merely working: abort the previous request when a new one
 *  starts and abort on unmount; R10.22's hold-previous pair (a failed fetch keeps
 *  the last good frame instead of replacing it with an error screen, so
 *  `phase: held === null ? "error" : "ready"`); the `err instanceof Error`
 *  spelling that surfaces a `ContractError` as its own message; `params` in
 *  `load`'s dep list, which is why the caller memoises.
 *
 *  The one addition is the interval: the page's payload is a live snapshot, so —
 *  the rule the borrowed Active Queries body ran under — it re-reads every
 *  `pollMs`, and the header's "refreshes every 15 s" is this `setInterval`'s. The
 *  off-switch is the `params === null` guard, the same one `load` takes. */
export function useWaitEventsFetch(
  cfg: ClientConfig,
  params: WaitEventsParams | null,
  pollMs: number,
): UseWaitEvents {
  const [state, setState] = useState<WaitEventsFetchState>({
    phase: "idle",
    waitEvents: null,
    error: null,
    refreshing: false,
  });
  const abort = useRef<AbortController | null>(null);
  const last = useRef<{ key: string | null; waitEvents: WaitEventsResponse | null }>({
    key: null,
    waitEvents: null,
  });

  const load = useCallback(async () => {
    abort.current?.abort();

    if (params === null) {
      last.current = { key: null, waitEvents: null };
      setState({ phase: "idle", waitEvents: null, error: null, refreshing: false });
      return;
    }

    const ctrl = new AbortController();
    abort.current = ctrl;
    const key = waitEventsKey(params);
    const held = last.current.key === key ? last.current.waitEvents : null;

    setState({
      phase: held === null ? "loading" : "ready",
      waitEvents: held,
      error: null,
      refreshing: held !== null,
    });

    try {
      const next = await fetchWaitEvents(cfg, params, { signal: ctrl.signal });
      if (ctrl.signal.aborted) return;
      last.current = { key, waitEvents: next };
      setState({ phase: "ready", waitEvents: next, error: null, refreshing: false });
    } catch (err) {
      if (ctrl.signal.aborted) return;
      const message = err instanceof Error ? err.message : String(err);
      last.current = { key, waitEvents: held };
      setState({
        phase: held === null ? "error" : "ready",
        waitEvents: held,
        error: message,
        refreshing: false,
      });
    }
  }, [cfg, params]);

  useEffect(() => {
    void load();
    return () => abort.current?.abort();
  }, [load]);

  useEffect(() => {
    if (params === null || pollMs <= 0) return;
    const id = setInterval(() => void load(), pollMs);
    return () => clearInterval(id);
  }, [load, params, pollMs]);

  return { state, refresh: () => void load() };
}

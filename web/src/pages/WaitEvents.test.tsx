/* R10.9's page shell (`requirements.md:424`, `web/src/routes.ts:228-238`).
 *
 * The chart's own maths is tested in `WaitEventsChart.test.tsx`; what this file
 * owns is the page's four clauses, in the order the page renders them:
 *
 * 1. **the shell** — `data-page`, the `<h1>` the route's `title:` promises
 *    (`web/src/routes.ts:230`), and the R10.21 stamp. The `data-page`/`h1` pair
 *    is also what `routes.test.tsx` asserts now that the mount has flipped
 *    (`component: WaitEventsPage` at `web/src/routes.ts:234`), so it is asserted here first.
 * 2. **the selection contract** — the chart and the drill read one `buckets`
 *    array, and the drill shows the bucket the chart marks
 *    `aria-current="true"`. Clicking a bar moves both together; a page where the
 *    outline and the table disagree is the bug this block closes.
 * 3. **the column set** — `DEFAULTS["wait-events"]` vs `WAIT_EVENTS_COLUMNS`.
 *    `normalizeSelection` silently drops a key with no `ColumnDef` behind it, so
 *    the two lists have to be asserted equal rather than assumed.
 * 4. **the state table** — empty and partial render the copy from
 *    `WAIT_EVENTS_COPY` instead of a chart, and the no-cluster URL renders the
 *    `NoCluster` card.
 * 5. **G12's section** — the wait-event-types table between the chart and the
 *    drill: its five columns, its cells against the fixture's own numbers, the
 *    count line reading *rows* rather than `meta.total` (the truncated-*and*-
 *    partial misread R10.22's lesson names), and the fetch hook's R10.22
 *    envelope.
 * 6. **the payload fetch** — the page's own route since R4.3's landed:
 *    `useWaitEventsFetch`'s R10.22 envelope. The cases above pin the payload
 *    with `fixtureOverride`; the hook block below feeds the same page over the
 *    http arm, and the one case that renders without an override lands on the
 *    fetched frame.
 *
 * Rendered directly, not through `<App>`: the mount is `routes.test.tsx`'s to
 * assert, and `PageProps<T>` exists so a page test can pass the props the shell
 * will — `fixtureOverride` among them, which is how every case here pins a
 * payload instead of racing a fetch. The `beforeEach` storage clear is the same
 * one `ActiveQueries.test.tsx:100-108` added after a persisted column set from
 * one test leaked into the next.
 */

import { act, fireEvent, render, renderHook, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import type { ClientConfig, WaitEventTypesParams, WaitEventsParams } from "../api/client";
import { FIXTURE_ACTIVE_QUERIES, FIXTURE_WAIT_EVENT_TYPES, FIXTURE_WAIT_EVENTS } from "../api/fixtures";
import type { SessionView, WaitEventBucketView, WaitEventTypeView, WaitEventsResponse } from "../api/types";
import { DEFAULTS } from "../components/ColumnMenu";
import { formatDurationMs, formatNumber, formatPercent, formatTimestamp } from "../lib/format";
import { DEFAULT_STATE, type UrlState } from "../state/urlState";
import {
  WAIT_EVENT_TYPE_COLUMNS,
  WAIT_EVENTS_COLUMNS,
  WAIT_EVENTS_DEFAULTS,
  useWaitEventTypesFetch,
  useWaitEventsFetch,
  waitEventTypesKey,
  waitEventTypesParamsFrom,
  waitEventsKey,
  WaitEventsPage,
  type WaitEventsPageProps,
} from "./WaitEvents";

const CFG: ClientConfig = { source: "fixture", apiBase: "", fixture: "fleet", delayMs: 0 };
/** The http arm, because the misread test below feeds the table from a fetch:
 *  the fixture arm returns the same bytes without fetching, and a test of the
 *  table reading its own response is invisible to `CFG`. */
const HTTP_CFG: ClientConfig = { source: "http", apiBase: "", fixture: "fleet", delayMs: 0 };
/** The unstubbed fetch, so the http-arm suites can put it back. */
const realFetch = globalThis.fetch;
const CLUSTER_ID = "open-webui/open-webui-pg";

/** `/c/:ns/:name/wait-events` (`web/src/routes.ts:235`) — `scope: "cluster"`,
 *  and the route takes no other params, so this is the whole URL. */
const URL_STATE: UrlState = {
  ...DEFAULT_STATE,
  page: "wait-events",
  cluster: CLUSTER_ID,
};

/** The payload's four sessions, named by the pair they wait on. The page's
 *  default drill opens on `LOCK` — the bucket carrying 2 out of the three. */
const LOCK = FIXTURE_WAIT_EVENTS.sessions[0]!; // 41288, Lock/transactionid
const LOCK2 = FIXTURE_WAIT_EVENTS.sessions.find((s) => s.waitEventType === "Lock" && s.pid !== LOCK.pid)!; // 41311
const CLIENT = FIXTURE_WAIT_EVENTS.sessions.find((s) => s.waitEventType === "Client")!; // 41102

function rowWith(row: SessionView, overrides: Partial<SessionView>): SessionView {
  return { ...row, ...overrides };
}

function renderPage(overrides: Partial<WaitEventsPageProps> = {}) {
  const onPatch = vi.fn();
  const props: WaitEventsPageProps = {
    state: URL_STATE,
    onPatch,
    cfg: CFG,
    fixtureOverride: FIXTURE_WAIT_EVENTS,
    ...overrides,
  };
  return { ...render(<WaitEventsPage {...props} />), onPatch };
}

/** A fetch that answers the wait-event-types route with `body`, the wait-events
 *  route with the payload fixture, and anything else with the active-queries
 *  fixture — discriminated on the URL, because the page fetches its two routes
 *  on the http arm and the misread test needs the types route to answer
 *  something the fixture's bytes do not. */
function stubWaitTypes(body: unknown) {
  globalThis.fetch = vi.fn(async (input: unknown) => {
    const url = String(input);
    const payload = url.includes("wait-event-types")
      ? body
      : url.includes("wait-events")
        ? FIXTURE_WAIT_EVENTS
        : FIXTURE_ACTIVE_QUERIES;
    const text = JSON.stringify(payload);
    return {
      ok: true,
      status: 200,
      statusText: "OK",
      text: async () => text,
      json: async () => JSON.parse(text) as unknown,
    } as unknown as Response;
  });
}

/** The types fixture with its payload replaced, for the hook block below. */
function typesWith(data: WaitEventTypeView[]): typeof FIXTURE_WAIT_EVENT_TYPES {
  return { ...FIXTURE_WAIT_EVENT_TYPES, data };
}

/** The payload fixture with its cells and rows replaced, for the states the
 *  shipped fixture cannot show (an empty set, a partial one, an unrecognised
 *  pair). Each row becomes one single-count cell — the shape the collector's
 *  rollup sends for one backend — and `meta` carries over except `total`, which
 *  follows the rows, so a test about one cell does not also move the banner's
 *  served count. */
function respWith(
  rows: SessionView[],
  meta?: Partial<WaitEventsResponse["meta"]>,
): WaitEventsResponse {
  return {
    ...FIXTURE_WAIT_EVENTS,
    buckets: rows.map(
      (r): WaitEventBucketView => ({
        waitEventType: r.waitEventType,
        waitEvent: r.waitEvent,
        count: 1,
        unknownWaitEvent: r.unknownWaitEvent,
        sessionPids: [r.pid],
      }),
    ),
    sessions: rows,
    meta: { ...FIXTURE_WAIT_EVENTS.meta, total: rows.length, ...meta },
    preCutSessions: rows.length,
  };
}

beforeEach(() => {
  try {
    globalThis.localStorage?.clear();
  } catch {
    // Accessing the property itself threw: storage is absent, so there is no
    // persisted selection to leak. Same fallback as `browserStorage()`.
  }
});

afterEach(() => {
  // The misread test stubs fetch; the block below stubs it too.
  globalThis.fetch = realFetch;
});

/* ── 1. the shell ──────────────────────────────────────────────────────────── */

describe("WaitEventsPage — the shell (R10.9, R10.21)", () => {
  it("renders the shell a cluster URL names", () => {
    const { container } = renderPage();
    expect(container.querySelector('[data-page="wait-events"]')).not.toBeNull();
    expect(screen.getByRole("heading", { level: 1, name: "Wait Events" })).toBeInTheDocument();
  });

  it("renders the chart and the drill over the fixture's payload", () => {
    const { container } = renderPage();
    expect(container.querySelector('[data-panel="wait-events"]')).not.toBeNull();
    expect(container.querySelector('[data-panel="wait-events-drill"]')).not.toBeNull();
    // Four sessions in three buckets: the bars are the bucket count, and the
    // card's meta line pairs it with the carried session total.
    expect(container.querySelectorAll("svg path[fill^='var(--blue-']")).toHaveLength(3);
    expect(screen.getByText("4 sessions · 3 buckets")).toBeInTheDocument();
  });

  it("stamps the header with the payload's generatedAt, UTC on hover (R10.21)", () => {
    const { container } = renderPage();
    const meta = container.querySelector(".page-meta");
    expect(meta).not.toBeNull();
    // The rendered text is the local rendering; the hover title is the absolute
    // UTC string from the payload — R10.21's pair, both from one field.
    expect(meta!.getAttribute("title")).toBe(`${FIXTURE_WAIT_EVENTS.meta.generatedAt} UTC`);
    expect(meta!.textContent).toContain(formatTimestamp(FIXTURE_WAIT_EVENTS.meta.generatedAt));
  });

  it("shows the refresh interval the page actually polls at", () => {
    const { container } = renderPage();
    const indicator = container.querySelector(".refresh-indicator");
    expect(indicator).not.toBeNull();
    // Read from the rendered attribute, not a second `15000` literal: the page
    // passes the same constant to the hook and to the header, and a test that
    // retypes the number asserts its own copy instead of that pairing.
    expect(indicator!.getAttribute("data-poll-ms")).toBe("15000");
    expect(indicator!.textContent).toContain("refreshes every 15 s");
  });

  it("crumbs Fleet / cluster / Wait Events", () => {
    const { container } = renderPage();
    const crumbs = [...container.querySelectorAll(".breadcrumb a")].map((a) => a.textContent);
    expect(crumbs).toEqual(["Fleet", CLUSTER_ID]);
  });
});

/* ── 2. the selection contract ─────────────────────────────────────────────── */

describe("WaitEventsPage — the drill follows the chart", () => {
  it("opens on the first bucket and shows its sessions", () => {
    const { container } = renderPage();
    // The buckets are not tied: `Lock` carries 2 of the payload's 4 sessions and
    // the other two carry 1 each, so count-desc puts Lock first and the drill
    // opens on it with both of its rows.
    const marked = container.querySelector('rect[role="button"][aria-current="true"]');
    expect(marked!.getAttribute("aria-label")).toBe("Lock: 2 of 4 sessions");
    const drill = container.querySelector('[data-panel="wait-events-drill"]');
    expect(drill!.querySelector("h2")!.textContent).toBe("Lock");
    const rows = drill!.querySelectorAll('[data-testid="wait-event-sessions"] tbody tr');
    expect(rows).toHaveLength(2);
    expect(rows[0]!.querySelector("th")).toBeNull();
    expect(rows[0]!.querySelector("td")!.textContent).toBe(String(LOCK.pid));
  });

  it("moves the drill when a bar is clicked", () => {
    const { container } = renderPage();
    const hits = container.querySelectorAll('rect[role="button"]');
    expect(hits).toHaveLength(3);
    fireEvent.click(hits[1]!); // Client
    const drill = container.querySelector('[data-panel="wait-events-drill"]');
    expect(drill!.querySelector("h2")!.textContent).toBe("Client");
    expect(
      container.querySelector('rect[role="button"][aria-current="true"]')!.getAttribute("aria-label"),
    ).toBe("Client: 1 of 4 sessions");
    expect(drill!.querySelector('[data-testid="wait-event-sessions"] tbody td')!.textContent).toBe(
      String(CLIENT.pid),
    );
  });

  it("lists the per-event counts inside the bucket (R4.3's second tab)", () => {
    const { container } = renderPage();
    const rows = container.querySelectorAll('[data-testid="wait-event-rows"] tbody tr');
    expect(rows).toHaveLength(1);
    const cells = [...rows[0]!.querySelectorAll("th,td")].map((c) => c.textContent);
    expect(cells).toEqual(["transactionid", "2", `${LOCK.pid}, ${LOCK2.pid}`]);
  });

  it("marks an unrecognised pair in the cell, not only on the bar", () => {
    // The bucket is chosen *from* the flag, so the row has to repeat the
    // qualification — the `?` + "Not in pg_wait_events" treatment the Active
    // Queries page gives the same cell (`web/src/pages/ActiveQueries.tsx:702-709`).
    const { container } = renderPage({
      fixtureOverride: respWith([rowWith(LOCK, { unknownWaitEvent: true })]),
    });
    const drill = container.querySelector('[data-panel="wait-events-drill"]');
    expect(drill!.querySelector("h2")!.textContent).toBe("Unrecognised — unrecognised");
    const cell = drill!.querySelectorAll('[data-testid="wait-event-sessions"] tbody td')[1]!;
    expect(cell.querySelector(".trunc-flag")?.getAttribute("aria-label")).toBe(
      "unrecognised wait event",
    );
    expect(cell.querySelector("[title='Not in pg_wait_events']")?.textContent).toBe(
      "transactionid?",
    );
    // The per-event row names the whole pair, per `activity.go:636`'s key.
    expect(
      container.querySelector('[data-testid="wait-event-rows"] tbody th')!.textContent,
    ).toBe("Lock/transactionid");
  });
});

/* ── 3. the column set ─────────────────────────────────────────────────────── */

describe("WaitEventsPage — the column set (R10.20)", () => {
  it("renders the six documented default columns", () => {
    const { container } = renderPage();
    const heads = [
      ...container.querySelectorAll('[data-testid="wait-event-sessions"] thead th'),
    ].map((th) => th.textContent);
    expect(heads).toEqual(["PID", "Wait event", "Query", "Status", "Database", "Action"]);
  });

  it("keeps every DEFAULTS key backed by a ColumnDef", () => {
    // `normalizeSelection` filters unknown keys out rather than erroring, so a
    // default key that no column declares renders as a missing column, not a
    // failing test. The two lists are exported precisely so this is assertable.
    const declared = new Set(WAIT_EVENTS_COLUMNS.map((c) => c.key));
    for (const key of WAIT_EVENTS_DEFAULTS) {
      expect(declared.has(key), `WAIT_EVENTS_DEFAULTS names "${key}" with no ColumnDef`).toBe(true);
    }
    expect(DEFAULTS["wait-events"]).toEqual(WAIT_EVENTS_DEFAULTS);
  });

  it("renders the cell values the payload carries", () => {
    const { container } = renderPage();
    const cells = [
      ...container.querySelectorAll('[data-testid="wait-event-sessions"] tbody tr')[0]!
        .children,
    ].map((td) => td.textContent);
    expect(cells).toEqual([
      String(LOCK.pid),
      "transactionid",
      LOCK.query,
      "active",
      "orders",
      "disabled",
    ]);
  });
});

/* ── 4. the state table ────────────────────────────────────────────────────── */

describe("WaitEventsPage — the states (R10.12, R10.22)", () => {
  it("renders the empty copy instead of a chart", () => {
    const { container } = renderPage({ fixtureOverride: respWith([]) });
    const panel = container.querySelector('[data-state="empty"]');
    expect(panel).not.toBeNull();
    expect(panel!.querySelector(".state-title")!.textContent).toBe("No wait events to bucket");
    // No chart, no drill: the page is the state panel and nothing else.
    expect(container.querySelector('[data-panel="wait-events"]')).toBeNull();
    expect(container.querySelector('[data-panel="wait-events-drill"]')).toBeNull();
  });

  it("renders the header over the state panel", () => {
    // R10.21's stamp is not conditional on having data: a page in `empty` still
    // says when it last read, or the reader cannot tell "empty" from "stale".
    const { container } = renderPage({ fixtureOverride: respWith([]) });
    expect(container.querySelector(".page-head")).not.toBeNull();
    expect(screen.getByRole("heading", { level: 1, name: "Wait Events" })).toBeInTheDocument();
  });

  it("banners a partial payload with the composed body (R10.22)", () => {
    const { container } = renderPage({
      fixtureOverride: respWith(FIXTURE_WAIT_EVENTS.sessions, { loading: ["orders"] }),
    });
    const banner = container.querySelector(".banner[role='status']");
    expect(banner).not.toBeNull();
    expect(banner!.querySelector("strong")!.textContent).toBe("Partial results");
    // The body is composed from the payload, not the table's fixed string: the
    // served count is the rows' own, and the tail names the namespace still
    // loading.
    expect(banner!.querySelector("span")!.textContent).toBe(
      "4 sessions served. 1 namespace still in the first discovery pass (orders).",
    );
    // A partial payload still renders the chart — the banner is over real content.
    expect(container.querySelector('[data-panel="wait-events"]')).not.toBeNull();
  });

  it("renders the no-cluster card and offers the way back", () => {
    const { container, onPatch } = renderPage({
      state: { ...DEFAULT_STATE, page: "wait-events" },
    });
    expect(container.querySelector('[data-page="wait-events"]')).not.toBeNull();
    expect(screen.getByText(/This URL does not name a cluster\./)).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "Back to Fleet" }));
    expect(onPatch).toHaveBeenCalledWith({ page: "fleet", cluster: null });
  });
});

/* ── 5. G12's section ──────────────────────────────────────────────────────── */

describe("WaitEventsPage — G12's wait-event-types section (R4.3's Enterprise-Plus columns)", () => {
  it("mounts between the chart and the drill, with the tab's five columns", () => {
    const { container } = renderPage();
    const chart = container.querySelector('[data-panel="wait-events"]');
    const table = container.querySelector('[data-testid="wait-event-types-table"]');
    const drill = container.querySelector('[data-panel="wait-events-drill"]');
    expect(chart, "chart panel").not.toBeNull();
    expect(table, "G12 table").not.toBeNull();
    expect(drill, "drill panel").not.toBeNull();
    // Document order is the R10.9 reading order: the table is after the chart
    // and before the drill, not above either.
    expect(chart!.compareDocumentPosition(table!) & Node.DOCUMENT_POSITION_FOLLOWING).not.toBe(0);
    expect(table!.compareDocumentPosition(drill!) & Node.DOCUMENT_POSITION_FOLLOWING).not.toBe(0);
    const heads = [...table!.querySelectorAll("thead th")].map((th) => th.textContent);
    expect(heads).toEqual([
      "Wait event type",
      "Avg time in wait",
      "Total time in wait",
      "Wait event type count",
      "% load",
    ]);
    // The default set is all five — the table *is* the five columns.
    expect(DEFAULTS["wait-event-types"]).toEqual(WAIT_EVENT_TYPE_COLUMNS.map((c) => c.key));
  });

  it("renders the cells the fixture carries, each against the formatter it names", async () => {
    // Compared against the formatter applied to the same field, so the test
    // pins which formatter each column uses and leaves the formatter's own
    // output to `lib/format.test.ts` — the routing assertion
    // `loadCellFor`'s block makes for the load nine.
    // The types table now renders what its *hook* fetched, not a
    // page-level fixture fallback (2026-12-27): under `CFG`'s fixture
    // source the hook's fixture arm is the legitimate data for this mode,
    // so the rows arrive on a microtask and the test waits for them — the
    // same wait the stubbed test below makes.
    const { container } = renderPage();
    await waitFor(() =>
      expect(screen.getByText("4 wait event types")).toBeInTheDocument(),
    );
    const rows = [
      ...container.querySelectorAll('[data-testid="wait-event-types-table"] tbody tr'),
    ];
    expect(rows).toHaveLength(4);
    const lock = FIXTURE_WAIT_EVENT_TYPES.data[0]!;
    expect([...rows[0]!.children].map((td) => td.textContent)).toEqual([
      lock.waitEventType,
      formatDurationMs(lock.avgTimeInWaitMs),
      formatDurationMs(lock.totalTimeInWaitMs),
      formatNumber(lock.count),
      formatPercent(lock.pctLoad),
    ]);
    // The count line is the payload's rows under the section's own noun —
    // "wait event type**s**", not the session noun the banner uses.
    expect(screen.getByText("4 wait event types")).toBeInTheDocument();
  });

  it("counts rows, not meta.total — the truncated-and-partial misread (R10.22)", async () => {
    // The lesson the banner suite taught: a fixture carrying only one of each
    // hides which half a wrong reading comes from. This response carries
    // *both* at once — three rows under a meta that claims six and says so —
    // so a table that read `meta.total` would say 6 while the rows on screen
    // number 3, and only this assertion distinguishes the two readings.
    stubWaitTypes({
      data: FIXTURE_WAIT_EVENT_TYPES.data.slice(0, 3),
      meta: {
        total: 6,
        truncated: true,
        generatedAt: FIXTURE_WAIT_EVENT_TYPES.meta.generatedAt,
      },
    });
    renderPage({ cfg: HTTP_CFG });
    await waitFor(() => expect(screen.getByText("3 wait event types")).toBeInTheDocument());
    const rows = [
      ...document.querySelectorAll('[data-testid="wait-event-types-table"] tbody tr'),
    ];
    expect(rows).toHaveLength(3);
  });
});

/* ── 6. the types fetch ────────────────────────────────────────────────────── */

describe("useWaitEventTypesFetch — the R10.22 envelope", () => {
  const NOW = new Date("2026-11-23T12:00:00Z");
  // Annotated `WaitEventTypesParams`, not the narrower type the factory
  // returns — the same reasoning `Databases.test.tsx`'s block gives.
  const PARAMS: WaitEventTypesParams = waitEventTypesParamsFrom(URL_STATE, NOW)!;

  afterEach(() => {
    globalThis.fetch = realFetch;
  });

  it("derives params carrying both the pair and the window", () => {
    const p = waitEventTypesParamsFrom(URL_STATE, NOW)!;
    expect(p).toMatchObject({ namespace: "open-webui", cluster: "open-webui-pg" });
    expect(p.from).toBe("2026-11-22T12:00:00Z"); // the default range is 1d
    expect(p.to).toBe(NOW.toISOString().replace(/\.\d{3}Z$/, "Z"));
    expect(
      waitEventTypesParamsFrom({ ...DEFAULT_STATE, page: "wait-events" }, NOW),
      "a URL naming no cluster",
    ).toBeNull();
  });

  it("keys on the cluster pair and nothing else", () => {
    expect(waitEventTypesKey(PARAMS)).toBe("open-webui/open-webui-pg");
    expect(waitEventTypesKey({ ...PARAMS, limit: 50, sort: "pctLoad" })).toBe(
      waitEventTypesKey(PARAMS),
    );
  });

  it("fetches once per params and lands the payload", async () => {
    const text = JSON.stringify(FIXTURE_WAIT_EVENT_TYPES);
    let calls = 0;
    globalThis.fetch = () => {
      calls += 1;
      return Promise.resolve({
        ok: true,
        status: 200,
        statusText: "OK",
        text: async () => text,
        json: async () => JSON.parse(text) as unknown,
      } as unknown as Response);
    };
    const { result } = renderHook(() => useWaitEventTypesFetch(HTTP_CFG, PARAMS));
    await waitFor(() => expect(result.current.state.phase).toBe("ready"));
    expect(calls).toBe(1);
    expect(result.current.state.waitTypes?.data).toEqual(FIXTURE_WAIT_EVENT_TYPES.data);
  });

  it("holds the last good frame when a refresh fails (R10.22)", async () => {
    // `phase: held === null ? "error" : "ready"` is the line this asserts: a
    // failed fetch over a good frame is ready-with-the-frame-kept, not an
    // error screen replacing rows that still have data in them.
    const open: ((res: Response) => void)[] = [];
    globalThis.fetch = () =>
      new Promise<Response>((resolve) => {
        open.push(resolve);
      });
    const resolve = (n: number, body: unknown, ok = true, status = 200) => {
      const text = JSON.stringify(body);
      open[n]!(
        {
          ok,
          status,
          statusText: ok ? "OK" : "Internal Server Error",
          text: async () => text,
          json: async () => JSON.parse(text) as unknown,
        } as unknown as Response,
      );
    };
    const { result } = renderHook(() => useWaitEventTypesFetch(HTTP_CFG, PARAMS));
    await act(async () => {
      resolve(0, typesWith([FIXTURE_WAIT_EVENT_TYPES.data[0]!]));
    });
    expect(result.current.state.waitTypes?.data).toHaveLength(1);

    act(() => result.current.refresh());
    await act(async () => {
      resolve(1, {}, false, 500);
    });
    expect(result.current.state.phase).toBe("ready");
    expect(result.current.state.waitTypes?.data).toHaveLength(1);
    expect(result.current.state.error).not.toBeNull();
    expect(result.current.state.refreshing).toBe(false);
  });
});

/* ── 7. the payload fetch ─────────────────────────────────────────────────── */

describe("useWaitEventsFetch — the page's own route (R4.3, R10.9)", () => {
  // Annotated `WaitEventsParams`, not the pair the page derives inline — the
  // same reasoning the types block above gives. `pollMs` 0 switches the interval
  // off (the hook's own `pollMs <= 0` guard), so these cases exercise the fetch
  // and the hold rule without a timer in the way.
  const PARAMS: WaitEventsParams = { namespace: "open-webui", cluster: "open-webui-pg" };

  afterEach(() => {
    globalThis.fetch = realFetch;
  });

  it("keys on the cluster pair and nothing else", () => {
    expect(waitEventsKey(PARAMS)).toBe("open-webui/open-webui-pg");
    expect(waitEventsKey({ namespace: "", cluster: "" })).toBe("/");
  });

  it("fetches once and lands the payload", async () => {
    const text = JSON.stringify(FIXTURE_WAIT_EVENTS);
    let calls = 0;
    globalThis.fetch = () => {
      calls += 1;
      return Promise.resolve({
        ok: true,
        status: 200,
        statusText: "OK",
        text: async () => text,
        json: async () => JSON.parse(text) as unknown,
      } as unknown as Response);
    };
    const { result } = renderHook(() => useWaitEventsFetch(HTTP_CFG, PARAMS, 0));
    await waitFor(() => expect(result.current.state.phase).toBe("ready"));
    expect(calls).toBe(1);
    expect(result.current.state.waitEvents).toEqual(FIXTURE_WAIT_EVENTS);
  });

  it("holds the last good frame when a refresh fails (R10.22)", async () => {
    // The same line the types block asserts, on the page's own route: a failed
    // fetch over a good frame is ready-with-the-frame-kept, not an error screen
    // replacing rows that still have data in them.
    const open: ((res: Response) => void)[] = [];
    globalThis.fetch = () =>
      new Promise<Response>((resolve) => {
        open.push(resolve);
      });
    const resolve = (n: number, body: unknown, ok = true, status = 200) => {
      const text = JSON.stringify(body);
      open[n]!(
        {
          ok,
          status,
          statusText: ok ? "OK" : "Internal Server Error",
          text: async () => text,
          json: async () => JSON.parse(text) as unknown,
        } as unknown as Response,
      );
    };
    const { result } = renderHook(() => useWaitEventsFetch(HTTP_CFG, PARAMS, 0));
    await act(async () => {
      resolve(0, respWith(FIXTURE_WAIT_EVENTS.sessions.slice(0, 1)));
    });
    expect(result.current.state.waitEvents?.sessions).toHaveLength(1);

    act(() => result.current.refresh());
    await act(async () => {
      resolve(1, {}, false, 500);
    });
    expect(result.current.state.phase).toBe("ready");
    expect(result.current.state.waitEvents?.sessions).toHaveLength(1);
    expect(result.current.state.error).not.toBeNull();
    expect(result.current.state.refreshing).toBe(false);
  });
});

describe("R4.1's Status cell on the bucket drill", () => {
  // The same wiring as the Active Queries page, on the drill's session table:
  // the cell is `SessionStatusChip` (`../components/StatusGlyph`), so R4.1's
  // hourglass and block render here too. The drill shows one bucket at a time,
  // so the rows checked are whatever the selected bucket holds, each looked up
  // in the fixture by its pid cell rather than assumed.
  it("renders a status chip in every session row of the selected bucket", () => {
    const { container } = renderPage();
    const table = container.querySelector('[data-testid="wait-event-sessions"]');
    expect(table).not.toBeNull();
    const rows = [...(table?.querySelectorAll("tbody tr") ?? [])];
    expect(rows.length).toBeGreaterThan(0);
    for (const tr of rows) {
      const pid = tr.querySelector("td")?.textContent?.trim() ?? "";
      const row = FIXTURE_WAIT_EVENTS.sessions.find((s) => String(s.pid) === pid);
      expect(row, `no fixture row for pid ${pid}`).not.toBeNull();
      const chip = tr.querySelector(".status-chip");
      expect(chip, `row ${pid}`).not.toBeNull();
      expect(chip?.textContent, `row ${pid}`).toBe(row?.status);
      expect(chip?.querySelector("svg.status-glyph path"), `row ${pid}`).not.toBeNull();
    }
  });
});

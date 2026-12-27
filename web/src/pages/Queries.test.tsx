/* R10.6's page, tested as the three things the requirement makes testable.
 *
 * The table itself is `QueryTable.test.tsx`'s problem (the R3.2 column set, the
 * windowing, the load denominators). What this file owns is the page's own
 * surface:
 *
 * 1. **The filter rules** — `filterQueries` and `databaseOptions` are pure, so
 *    they are tested as functions. R10.6's "search over normalized text" is a
 *    rule about *which string* gets searched (the R3.5 template, not the
 *    fingerprint) and a rule about matching (a search box that requires an exact
 *    case match is one people stop using); the database chip's rule is that it
 *    is *exact*, not a substring, because `openwebui` and `openwebui_replica`
 *    are two databases and a substring filter conflates them.
 * 2. **The URL contract** — `resolveSort` and `nextDir` are where the page's
 *    sort meets `urlState.SortKey`, and the interesting case is the one that
 *    looks like a bug: a fleet sort key arriving here resolves to the queries
 *    default rather than to an unsorted table. That is the visible half of the
 *    `SortKey` widening ask, so it is asserted rather than commented.
 * 3. **The copy table** — the page must render `QUERY_COPY`, not the fleet's.
 *    "No clusters yet" above an empty *query* list is the failure mode the
 *    `copy` prop exists to prevent, and the only test for it is a render.
 *
 * The page is rendered directly rather than through `<App>`: `routes.ts` still
 * has `component: null` for the queries route (A4's flip is the ask), and
 * `App`'s own `fixtureOverride` is typed `FleetResponse`, which is exactly the
 * union problem A4's generic `PageProps<T>` solved. Rendering the page with its
 * own props is what `AnyPageComponent`'s doc says the page's test should do.
 */

import { fireEvent, render, waitFor, within } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import apiQueriesJson from "../../../testdata/api/queries.json";

import type { ClientConfig } from "../api/client";
import { emptyEnvelope, toQueriesResponse } from "../api/envelope";
import { FIXTURE_GENERATED_AT, FIXTURE_QUERIES } from "../api/fixtures";
import type { ExtensionPresenceView, QueryResponse, QueryView } from "../api/types";
import { DEFAULT_STATE, parseUrl, type UrlState } from "../state/urlState";
import { formatTimestamp } from "../lib/format";
import {
  QueriesPage,
  databaseOptions,
  filterQueries,
  nextDir,
  resolveExtensionInstalled,
  resolveSort,
  routeCluster,
  type QueriesPageProps,
} from "./Queries";
// `QuerySortKey` comes from the table, not the page: the page imports it from
// there too, and re-exporting it from `Queries.tsx` would put a second home on a
// union whose first home is what `QueryTable.test.tsx` asserts key-by-key.
import { QUERY_COLUMNS, type QuerySortKey } from "../components/QueryTable";
import { PER_QUERY_EXECUTION_METRIC, perQueryPromql, type Download } from "../components/ChartToolbar";
import { ROW_HEIGHT } from "../components/VirtualList";

const rows = FIXTURE_QUERIES.queries;
const first = rows[0] as QueryView;

const CFG: ClientConfig = { source: "fixture", apiBase: "", fixture: "fleet", delayMs: 0 };

/** The URL the page would be mounted from: cluster-scoped, nothing else set. */
/** The URL the page would be mounted from: cluster-scoped, nothing else set.
 *
 *  `open-webui/open-webui-pg` is the fixture's own cluster (the namespace has a
 *  hyphen, the database does not — `openwebui`), so the breadcrumb the page
 *  builds from `state.cluster` and the one it falls back to from the rows agree. */
const URL_STATE: UrlState = { ...DEFAULT_STATE, page: "queries", cluster: "open-webui/open-webui-pg" };

function renderPage(overrides: Partial<QueriesPageProps> = {}) {
  const onPatch = vi.fn();
  const props: QueriesPageProps = {
    state: URL_STATE,
    onPatch,
    cfg: CFG,
    fixtureOverride: FIXTURE_QUERIES,
    ...overrides,
  };
  return { ...render(<QueriesPage {...props} />), onPatch };
}

describe("filterQueries — R10.6's search and database chip", () => {
  it("searches the normalized template, not the fingerprint", () => {
    // R3.5's template is the searchable string; the fingerprint is a hash. The
    // fixture has three `SELECT * FROM …` rows across three clusters, so a hit
    // set of three proves the match ran against `query` and not against a field
    // that happens to contain the same characters.
    const hits = filterQueries(rows, { q: "select * from", database: "" });
    expect(hits.map((r) => r.query)).toEqual([
      "SELECT * FROM users WHERE id = $1",
      "SELECT * FROM pg_catalog.pg_stat_activity x",
      "SELECT * FROM sessions WHERE subject = $1 AND state = $2",
    ]);
  });

  it("matches case-insensitively", () => {
    // `SELECT` and `select` find the same rows. A case-sensitive search box is
    // one where the user learns not to type capital letters.
    expect(filterQueries(rows, { q: "SELECT", database: "" })).toHaveLength(
      filterQueries(rows, { q: "select", database: "" }).length,
    );
  });

  it("trims the query, so trailing whitespace while typing is not a filter", () => {
    expect(filterQueries(rows, { q: "users ", database: "" })).toEqual(
      filterQueries(rows, { q: "users", database: "" }),
    );
  });

  it("an empty search keeps every row", () => {
    expect(filterQueries(rows, { q: "", database: "" })).toHaveLength(rows.length);
  });

  it("the database filter is exact, not a substring", () => {
    expect(filterQueries(rows, { q: "", database: "openwebui" })).toHaveLength(3);
    // `gate` is a prefix of `gateway` and matches nothing. A substring match
    // here would make the chip's count and the table's rows disagree.
    expect(filterQueries(rows, { q: "", database: "gate" })).toHaveLength(0);
  });

  it("the two filters compose", () => {
    // Two of openwebui's three rows mention `users` (the plain one and the R3.6
    // truncated one, whose template continues `… FROM users u LEFT JOIN
    // user_groups g O`), and gateway's two do not. So the result is the
    // intersection — the AND, not the OR — and the count is the fixture's, not a
    // number this file gets to choose.
    const hits = filterQueries(rows, { q: "users", database: "openwebui" });
    expect(hits).toHaveLength(2);
    expect(hits.every((r) => r.database === "openwebui")).toBe(true);
    expect(filterQueries(rows, { q: "users", database: "gateway" })).toHaveLength(0);
  });
});

describe("databaseOptions", () => {
  it("counts per database, most-used first, ties alphabetical", () => {
    // Ordering by count then name is what makes the list stable across refetches;
    // a Map's insertion order changes as soon as the server paginates.
    expect(databaseOptions(rows)).toEqual([
      { value: "openwebui", count: 3 },
      { value: "gateway", count: 2 },
      { value: "cookbook", count: 1 },
      { value: "freeidp", count: 1 },
    ]);
  });

  it("is empty for an empty payload", () => {
    expect(databaseOptions([])).toEqual([]);
  });
});

describe("resolveSort — where the page's sort meets urlState.SortKey", () => {
  it("accepts every query sort key", () => {
    for (const key of ["query", "database", "loadByTotalTime", "timesCalled", "loadByIOWaitMs"]) {
      expect(resolveSort(key)).toBe(key);
    }
  });

  it("falls back to the queries default for a fleet sort key", () => {
    // The visible half of the SortKey ask: `parseUrl("?sort=timesCalled")` runs
    // `pick(..., SORT_KEYS, "health")` and gets "health", because SortKey is
    // the fleet's ten keys. The page must not render an unsorted table over that
    // — it resolves to the column R10.6's default view is sorted by.
    expect(resolveSort("health")).toBe("loadByTotalTime");
    expect(resolveSort("tps")).toBe("loadByTotalTime");
  });

  it("falls back for an empty or unknown value", () => {
    expect(resolveSort("")).toBe("loadByTotalTime");
    expect(resolveSort("not-a-column")).toBe("loadByTotalTime");
  });

  it("agrees with parseUrl about a real queries URL", () => {
    // End-to-end on the URL half: a hand-typed queries URL parses, and the page
    // renders a defined sort rather than throwing on an unrecognised key.
    const state = parseUrl("/c/ai-api-gateway/rev-proxy-pg/queries?sort=timesCalled&dir=asc");
    expect(state.page).toBe("queries");
    expect(state.cluster).toBe("ai-api-gateway/rev-proxy-pg");
    expect(state.sort).toBe("health"); // SortKey is the fleet's — the ask
    expect(resolveSort(state.sort)).toBe("loadByTotalTime");
    expect(state.dir).toBe("asc");
  });
});

describe("nextDir", () => {
  const base: QuerySortKey = "loadByTotalTime";

  it("flips the direction when the column is already the active sort", () => {
    expect(nextDir(base, "desc", base)).toBe("asc");
    expect(nextDir(base, "asc", base)).toBe("desc");
  });

  it("starts a new text column at ascending and a new measurement at descending", () => {
    // Names A→Z, every measurement high→low: the interesting end first, which is
    // the same rule Fleet.tsx's nextDir implements for name/namespace.
    expect(nextDir(base, "desc", "query")).toBe("asc");
    expect(nextDir(base, "desc", "database")).toBe("asc");
    expect(nextDir(base, "asc", "timesCalled")).toBe("desc");
    expect(nextDir(base, "asc", "avgExecTimeMs")).toBe("desc");
  });
});

describe("QueriesPage", () => {
  it("renders the table with the fixture's rows", () => {
    const { container } = renderPage();
    expect(container.querySelector('[data-page="queries"]')).not.toBeNull();
    expect(container.querySelector("table.data")).not.toBeNull();
    expect(container.querySelectorAll("table.data tbody tr:not(.virtual-spacer)")).toHaveLength(
      rows.length,
    );
  });

  it("renders the header from the payload's own meta (R10.21)", () => {
    const { container } = renderPage();
    expect(within(container).getByRole("heading", { level: 1, name: "Queries" })).toBeInTheDocument();
    const stamp = container.querySelector("p.page-meta") as HTMLElement;
    expect(stamp.getAttribute("title")).toBe(`${FIXTURE_GENERATED_AT} UTC`);
    expect(stamp.textContent).toBe(`Data as of ${formatTimestamp(FIXTURE_GENERATED_AT)}`);
  });

  it("breadcrumbs Fleet / cluster / Queries", () => {
    const { container } = renderPage();
    const crumb = container.querySelector("p.breadcrumb") as HTMLElement;
    const links = within(crumb).getAllByRole("link");
    expect(links[0]?.textContent).toBe("Fleet");
    expect(links[0]?.getAttribute("href")).toBe("/");
    expect(links[1]?.textContent).toBe("open-webui/open-webui-pg");
    expect(links[1]?.getAttribute("href")).toBe("/c/open-webui/open-webui-pg");
    expect(crumb.textContent).toContain("Queries");
  });

  it("falls back to the rows' own cluster when the URL has none", () => {
    // A direct render has no cluster; the rows carry namespace/cluster, and a
    // page showing openwebui's rows under an empty breadcrumb is lying.
    const { container } = renderPage({ state: { ...DEFAULT_STATE, page: "fleet" } });
    const crumb = container.querySelector("p.breadcrumb") as HTMLElement;
    expect(crumb.textContent).toContain(`${first.namespace}/${first.cluster}`);
  });

  it("shows the sort the URL resolves to, in the table's own caption", () => {
    const { container } = renderPage({ state: { ...URL_STATE, dir: "asc" } });
    const caption = container.querySelector("table.data caption");
    expect(caption?.textContent).toBe("Top queries, sorted by loadByTotalTime ascending");
  });

  it("a header click patches the sort and the direction that follows from it", () => {
    const { container, onPatch } = renderPage();
    const head = within(container.querySelector("thead")!);
    fireEvent.click(head.getByRole("button", { name: "Times called" }));
    expect(onPatch).toHaveBeenCalledWith({ sort: "timesCalled", dir: "desc" });
  });

  it("a row click opens the detail route for that fingerprint", () => {
    const { container, onPatch } = renderPage();
    const link = container.querySelector("a.query-link") as HTMLElement;
    fireEvent.click(link);
    expect(onPatch).toHaveBeenCalledWith({ page: "query-detail", row: first.fingerprint });
  });

  it("the density toggle reaches the table", () => {
    const { container } = renderPage();
    expect(container.querySelector("table.data")?.getAttribute("data-density")).toBe("compact");
    fireEvent.click(within(container).getByRole("button", { name: "Comfortable" }));
    expect(container.querySelector("table.data")?.getAttribute("data-density")).toBe("comfortable");
    expect(container.querySelector("tbody tr:not(.virtual-spacer)")?.getAttribute("style")).toContain(
      `height: ${ROW_HEIGHT.comfortable}px`,
    );
  });

  it("offers the column menu", () => {
    const { container } = renderPage();
    expect(within(container).getByRole("button", { name: /Columns/ })).toBeInTheDocument();
  });

  it("renders the range control the URL contract needs", () => {
    const { container } = renderPage();
    const select = within(container).getByRole("combobox", { name: "Range" }) as HTMLSelectElement;
    // The list is spelled out rather than imported from `TIME_RANGES`: a test
    // that renders the same array the component maps is checking the array
    // against itself. This is the spec's list (R10.15, as A3 ruled — `24h` was
    // minted here and `series.go` rejects it, so it is `1d`, and `6h` was the
    // preset the picker never offered), and the component's is the one under test.
    expect(select.value).toBe("1d");
    expect(within(select).getAllByRole("option").map((o) => o.textContent)).toEqual([
      "1h",
      "6h",
      "1d",
      "7d",
      "30d",
    ]);
  });

  it("shows the loading panel — not the fixture — when no payload has landed", () => {
    // The 2026-12-27 fix, in its smallest form: the page used to render
    // `?? FIXTURE_QUERIES` when `data.queries` was null, which covered *both*
    // "the fetch is in flight" and "the fetch failed" — a broken collector read
    // as live data for five weeks. The frame before the first response is now
    // R10.12's loading panel, and the fixture's rows are on screen only when
    // `fixtureOverride` pins them (which is what `routes.test.tsx` and R16.7
    // do) or when the fixture source answers.
    const { container } = render(
      <QueriesPage state={URL_STATE} onPatch={vi.fn()} cfg={CFG} />,
    );
    // The fixture arm resolves on a timer (`delayMs: 0` → one macrotask), so
    // the synchronous first render is the pre-response frame: the loading
    // panel and no table.
    expect(container.querySelector('.state-panel[data-state="loading"]')).not.toBeNull();
    expect(container.querySelector("table.data")).toBeNull();
  });

  it("renders the fixture's rows when the fixture source answers", async () => {
    // The same page after the fixture arm's `delay(0)` resolves: the hook holds
    // `FIXTURE_QUERIES` and the table is the fixture's.
    const { container } = render(
      <QueriesPage state={URL_STATE} onPatch={vi.fn()} cfg={CFG} />,
    );
    await waitFor(() =>
      expect(
        container.querySelectorAll("table.data tbody tr:not(.virtual-spacer)"),
      ).toHaveLength(rows.length),
    );
  });
});

describe("the page's states (R10.12, in the queries' nouns)", () => {
  const EMPTY: QueryResponse = toQueriesResponse(emptyEnvelope<QueryView>(FIXTURE_GENERATED_AT));

  it("an empty payload says \"No queries in this window\", not the fleet's wording", () => {
    // The whole reason `copyFor` takes a table and `StatePanel` takes a `copy`
    // prop: the strings in FLEET_COPY are about clusters, and a page that
    // renders them for a query payload says the wrong noun.
    const { container } = renderPage({ fixtureOverride: EMPTY });
    const panel = container.querySelector(".state-panel") as HTMLElement;
    expect(panel.getAttribute("data-state")).toBe("empty");
    expect(within(panel).getByRole("heading", { name: "No queries in this window" })).toBeInTheDocument();
    expect(container.textContent).not.toContain("No clusters yet");
    expect(container.querySelector("table.data")).toBeNull();
  });

  it("renders R10.27's not-installed screen when the extension is absent", () => {
    // §9's 6b acceptance names this screen, and R10.27 requires it to be "a
    // first-class screen … not an empty table with a tooltip". The page renders
    // it as a full panel — the one state that is full-panel here and a banner on
    // Fleet — because a banner over a zero-row table is the tooltip-shaped
    // answer that sentence rules out.
    // The page renders `ExtensionNotInstalled` here rather than the generic
    // `StatePanel` it uses for the other three full-panel states, and the test
    // says so by asserting the screen's own class and the cluster it names — the
    // heading and button alone would pass with the old three-string answer.
    const { container } = renderPage({ fixtureOverride: EMPTY, extensionInstalled: false });
    const panel = container.querySelector(".state-panel") as HTMLElement;
    expect(panel.classList.contains("ext-screen")).toBe(true);
    expect(panel.getAttribute("data-state")).toBe("unavailable");
    expect(
      within(panel).getByRole("heading", { name: "pg_stat_statements is not installed" }),
    ).toBeInTheDocument();
    expect(within(panel).getByRole("button", { name: "Enable pg_stat_statements" })).toBeInTheDocument();
    // The cluster comes from the URL, which is the only identity the page has
    // before a fetch: `state.cluster`, the same string the breadcrumb is built
    // from a few lines above in the render.
    expect(within(panel).getByText("open-webui/open-webui-pg", { exact: true })).toBeInTheDocument();
  });

  it("an unknown extension presence is the plain empty, not the R10.27 screen", () => {
    // `undefined` is not `false`. Every response today is this case, so getting
    // it wrong would render the not-installed screen for every cluster.
    const { container } = renderPage({ fixtureOverride: EMPTY, extensionInstalled: undefined });
    expect(container.querySelector(".state-panel")?.getAttribute("data-state")).toBe("empty");
  });

  it("a partial payload renders as a banner over the rows it has", () => {
    // `pgStatStatements` comes from `EMPTY` by spread rather than being written
    // out: this test's subject is the banner's composition from `meta`, and a
    // hand-typed presence array here would be a second copy of a contract the
    // fixture already states — the `[]` the live route answers today.
    const partial: QueryResponse = {
      ...EMPTY,
      meta: {
        total: 7,
        truncated: false,
        generatedAt: FIXTURE_GENERATED_AT,
        loading: ["cookbook"],
      },
      queries: [first],
    };
    const { container } = renderPage({ fixtureOverride: partial });
    const banner = container.querySelector(".banner") as HTMLElement;
    expect(banner.getAttribute("role")).toBe("status");
    expect(within(banner).getByText("Partial results")).toBeInTheDocument();
    // The body is composed from the payload (R10.22), not from a `partial` key —
    // and asserting the whole string is deliberate: this is the test that went
    // red when A4 parameterised `partialBanner`'s noun. `Queries.tsx:501` now
    // passes `QUERY_NOUN`, so the sentence counts queries; before that it said
    // "1 cluster served" above a *queries* payload, which satisfied R10.22's
    // served-count while naming the wrong thing.
    expect(within(banner).getByText("1 query served. 1 namespace still in the first discovery pass (cookbook).")).toBeInTheDocument();
    expect(container.querySelector("table.data")).not.toBeNull();
  });

  it("a payload that is truncated *and* partial says both, in one sentence", () => {
    // The case the fixture only ever had one of: the test above sets
    // `truncated: false` and this sets both halves. R10.22's banner is two
    // clauses joined by a period, and the paging clause is gated on
    // `meta.truncated && meta.nextCursor !== undefined` — so a banner that
    // dropped it would pass the test above and fail only here.
    const partial: QueryResponse = {
      ...EMPTY,
      meta: {
        total: 7,
        truncated: true,
        nextCursor: "eyJvZmZzZXQiOjF9",
        generatedAt: FIXTURE_GENERATED_AT,
        loading: ["cookbook"],
      },
      queries: [first],
    };
    const { container } = renderPage({ fixtureOverride: partial });
    const banner = container.querySelector(".banner") as HTMLElement;
    expect(
      within(banner).getByText(
        "1 query served, more pages available. 1 namespace still in the first discovery pass (cookbook).",
      ),
    ).toBeInTheDocument();
  });

  it("truncated with no cursor is the same sentence as partial alone", () => {
    // The other half of the pair, and the reason both tests exist: the flag on
    // its own must not invent a cursor. `nextCursor` is `omitempty` and absent
    // on the last page, so "truncated, no cursor" is a page the route said is
    // short without saying where the rest is — and the banner's claim is the
    // served count and the discovery pass, nothing more.
    const partial: QueryResponse = {
      ...EMPTY,
      meta: { total: 7, truncated: true, generatedAt: FIXTURE_GENERATED_AT, loading: ["cookbook"] },
      queries: [first],
    };
    const { container } = renderPage({ fixtureOverride: partial });
    const banner = container.querySelector(".banner") as HTMLElement;
    expect(within(banner).getByText("Partial results")).toBeInTheDocument();
    expect(
      within(banner).getByText(
        "1 query served. 1 namespace still in the first discovery pass (cookbook).",
      ),
    ).toBeInTheDocument();
    expect(banner.textContent).not.toContain("more pages");
  });

  it("a populated payload renders no banner and no panel", () => {
    const { container } = renderPage();
    expect(container.querySelector(".banner")).toBeNull();
    expect(container.querySelector(".state-panel")).toBeNull();
  });
});

/* ── R5.6 on the table (G6) ─────────────────────────────────────────────────
 *
 * The toolbar was mounted by `SystemInsights.tsx` alone; the Queries and Query
 * Detail pages had no export at all. What is tested here is what only this mount
 * decides: the page hands the toolbar its own head cluster instead of drawing a
 * head, the CSV is the table rather than the series, and the two controls that
 * cannot act here are the two the table's own shape makes inert.
 *
 * The download seam is the click. `downloadFile` appends an anchor to the body,
 * clicks it and removes it, so the page has no prop to intercept it with — a
 * capture-phase listener on `document` sees the anchor while it is still
 * attached, and the `preventDefault` is what stops jsdom navigating to the data
 * URL instead of "downloading" it. */

/** An epoch in seconds as the API spells one: RFC 3339 UTC with no sub-second
 *  field, which is how `testdata/api/*.json` writes `generatedAt` and how R10.21
 *  names the format. `toISOString` always emits `.000Z`, so the expectation is
 *  not that and the comparison is not the component's own helper. */
function stamp(epoch: number): string {
  return new Date(Math.trunc(epoch) * 1000).toISOString().replace(/\.000Z$/, "Z");
}

/** The CSV's lines, decoded out of the href the page handed the browser. */
function csvLines(files: readonly Download[]): string[] {
  const href = (files[0] as Download).href;
  return decodeURIComponent(href.slice(href.indexOf(",") + 1)).trim().split("\r\n");
}

describe("R5.6's toolbar on the table (G6)", () => {
  /** Click a control and return every file the hand-off produced. */
  function clicked(container: HTMLElement, name: string | RegExp): Download[] {
    const seen: Download[] = [];
    const record = (event: Event): void => {
      const anchor = event.target as HTMLAnchorElement | null;
      if (anchor === null || anchor.tagName !== "A") return;
      event.preventDefault();
      seen.push({ href: anchor.getAttribute("href") ?? "", filename: anchor.download });
    };
    document.addEventListener("click", record, true);
    try {
      fireEvent.click(within(container).getByRole("button", { name }));
    } finally {
      document.removeEventListener("click", record, true);
    }
    return seen;
  }

  it("mounts the toolbar, and the page hands it its own head cluster", () => {
    const { container } = renderPage();
    const card = container.querySelector("[data-panel='queries']") as HTMLElement;
    // The title the toolbar renders *is* the card's heading, so the page draws no
    // second head — the R10.6 card keeps its shape and gains no level.
    expect(card.querySelector("h2.card-title")?.textContent).toBe("Queries");
    expect(card.querySelectorAll(".card-head")).toHaveLength(1);
    const toolbar = card.querySelector("[data-role='chart-toolbar']") as HTMLElement;
    expect(toolbar.getAttribute("aria-label")).toBe("Queries chart toolbar");
    expect(toolbar.querySelectorAll("[data-role]")).toHaveLength(4);
    // The page's cluster rides in the slot beside the control row.
    expect(card.querySelector(".card-actions:not(.chart-toolbar) .card-meta")?.textContent).toBe(
      `${rows.length} shown`,
    );
    // The table is the card's frame: there is no plot surface inside it, which is
    // what makes Download PNG this mount's one inert control.
    expect(card.querySelectorAll("table.data")).toHaveLength(1);
    expect(card.querySelector("[data-role='plot']")).toBeNull();
  });

  it("exports the served rows under the table's own column labels", () => {
    const { container } = renderPage();
    const lines = csvLines(clicked(container, "Download CSV"));
    // One line per served row — no virtual spacer, no repeated header — and the
    // header is the column set in the table's own declared order.
    expect(lines).toHaveLength(rows.length + 1);
    expect(lines[0]).toBe(QUERY_COLUMNS.map((column) => column.label).join(","));
    // The first column is the query, so a row begins with the row's own text and
    // the file is the table rather than the series behind its sparkline column.
    expect(lines[1]?.startsWith(`${first.query},`)).toBe(true);
    expect(lines[0]).toContain("Load sparkline");
  });

  it("follows the column menu, so the file cannot disagree with the screen", () => {
    // The claim "the visible columns" makes. A CSV of all fourteen under a menu
    // showing thirteen is a file that disagrees with the table about what is
    // being looked at, and the two controls are one feature's two halves.
    const { container } = renderPage();
    fireEvent.click(within(container).getByRole("button", { name: /Columns/ }));
    fireEvent.click(within(document.body).getByLabelText("Analyze latency"));
    expect(within(container).getByRole("button", { name: /Columns/ }).textContent).toContain(
      `${QUERY_COLUMNS.length - 1}/${QUERY_COLUMNS.length}`,
    );
    const lines = csvLines(clicked(container, "Download CSV"));
    expect(lines[0]).toBe(QUERY_COLUMNS.filter((column) => column.key !== "analyzeLatency").map((column) => column.label).join(","));
    expect(lines).toHaveLength(rows.length + 1);
  });

  it("disables the two controls the table cannot act on, and names what they need", () => {
    // R10.12's disabled-with-a-reason, on the two controls the table's own shape
    // disarms: a frame holding no plot has nothing to photograph, and no plot
    // surface to drag across.
    const { container } = renderPage();
    const png = within(container).getByRole("button", { name: /Download PNG/ }) as HTMLButtonElement;
    expect(png.disabled).toBe(true);
    expect(png.getAttribute("title")).toContain("disabled, needs");
    const zoom = within(container).getByRole("button", { name: /Drag to zoom/ }) as HTMLButtonElement;
    expect(zoom.disabled).toBe(true);
    expect(zoom.getAttribute("title")).toContain("disabled, needs");
    // The two that are armed: the CSV is the table and the deep link is the
    // per-query family, both of which exist before any click.
    expect((within(container).getByRole("button", { name: /Download CSV/ }) as HTMLButtonElement).disabled).toBe(false);
  });

  it("points the deep link at the per-query entry over the URL's range", () => {
    // The window is the URL's preset ending at the payload's own stamp — the
    // same `meta.generatedAt` the page header prints — and the expression is the
    // catalogue's own string, because the route matches the whole expression.
    const { container } = renderPage();
    const href = (container.querySelector("[data-role='deep-link']") as HTMLAnchorElement).getAttribute("href") ?? "";
    const url = new URL(href, "https://pgsi.example");
    const end = Date.parse(FIXTURE_GENERATED_AT) / 1000;
    expect(url.pathname).toBe("/api/v1/metrics/query");
    expect(url.searchParams.get("promqlQuery")).toBe(perQueryPromql(PER_QUERY_EXECUTION_METRIC));
    expect(url.searchParams.get("endTime")).toBe(stamp(end));
    expect(url.searchParams.get("startTime")).toBe(stamp(end - 86_400));
  });

  it("the deep link's range follows the preset the URL names", () => {
    // Six hours rather than the default day: the window is `rangeSeconds(state
    // .range)`, and a mount that hardcoded the default would pass the test above.
    const { container } = renderPage({ state: { ...URL_STATE, range: "6h" } });
    const href = (container.querySelector("[data-role='deep-link']") as HTMLAnchorElement).getAttribute("href") ?? "";
    const url = new URL(href, "https://pgsi.example");
    const end = Date.parse(FIXTURE_GENERATED_AT) / 1000;
    expect(url.searchParams.get("startTime")).toBe(stamp(end - 21_600));
  });
});

describe("resolveExtensionInstalled — R3.1's report joined to the route (R10.27)", () => {
  /* The page's presence rule, tested as a function before the render that uses
   * it. The five cases are the five ways a `*bool[]` can answer, because the
   * interesting failure is not "wrong boolean" — it is rendering R10.27's
   * not-installed screen for a database nobody measured, which the fixture's
   * own freeidp row (no `installed` key) is the only in-repo example of. */

  // The json's four rows, imported rather than read back through
  // `FIXTURE_QUERIES`: that export's presence array is the builder's `[]` until
  // the fixtures move lands, so a test built on it would change meaning under the
  // commit it is meant to survive. `web/src/api/client.test.ts:101` imports the same array.
  const fixture = apiQueriesJson.pgStatStatements;
  const at = (cluster: string): UrlState => ({ ...DEFAULT_STATE, page: "queries", cluster });
  const withRows = (rows: QueryView[]) => ({
    data: rows,
    meta: { total: rows.length, truncated: false, generatedAt: FIXTURE_GENERATED_AT },
  });
  const payload = (presence: ExtensionPresenceView[], rows: QueryView[] = []): QueryResponse =>
    toQueriesResponse(withRows(rows), presence);

  it("the route's cluster reporting installed is the true case", () => {
    // The fixture's open-webui row is `installed: true`, and the URL the page is
    // mounted from names that cluster — so this is the answer the page now
    // derives for the default fixture, with no prop involved.
    expect(resolveExtensionInstalled(payload(fixture), URL_STATE)).toBe(true);
  });

  it("a row with no `installed` key is unknown, not false", () => {
    // `omitempty` on the Go `*bool`: the key is absent, which R3.1's two-source
    // detection makes a normal answer (S3 only reports the databases a CNPG pod
    // exports metrics for). `false` here would put R10.27's screen up for a
    // database that was never measured.
    expect(resolveExtensionInstalled(payload(fixture), at("freeidp/freeidp-pg"))).toBeUndefined();
  });

  it("installed in one database and not in another is false", () => {
    // The AND the prop's docblock specifies: "installed everywhere" is the
    // conservative reading, because one database lacking it makes this panel's
    // data partial.
    const rows: ExtensionPresenceView[] = [
      { namespace: "cookbook", cluster: "cookbook-pg", database: "cookbook", installed: true },
      { namespace: "cookbook", cluster: "cookbook-pg", database: "metrics", installed: false },
    ];
    expect(resolveExtensionInstalled(payload(rows), at("cookbook/cookbook-pg"))).toBe(false);
  });

  it("unknown beats false across a cluster's databases", () => {
    // The ordering inside the AND: one unreported database outranks one reported
    // as absent, so a partially-measured cluster never renders as not installed.
    const rows: ExtensionPresenceView[] = [
      { namespace: "cookbook", cluster: "cookbook-pg", database: "cookbook", installed: true },
      { namespace: "cookbook", cluster: "cookbook-pg", database: "metrics" },
    ];
    expect(resolveExtensionInstalled(payload(rows), at("cookbook/cookbook-pg"))).toBeUndefined();
  });

  it("a payload with no row for the route's cluster says nothing", () => {
    // Zero matching rows is `undefined`, not `false`: the payload has not
    // answered for this cluster, and `StatePanel.tsx:112` renders unknown as the
    // plain empty. This is the shape every pre-R3.1 response had.
    const rows: ExtensionPresenceView[] = [
      { namespace: "ai-api-gateway", cluster: "rev-proxy-pg", database: "gateway", installed: true },
    ];
    expect(resolveExtensionInstalled(payload(rows), at("cookbook/cookbook-pg"))).toBeUndefined();
  });

  it("the route identity is the URL's cluster, else the first row's pair", () => {
    // `routeCluster` is `PageHeader`'s breadcrumb expression extracted, so the
    // two cannot name different clusters for one URL — the assertion is on the
    // helper the header now calls, not on a copy of its line.
    const withCookbook = payload(fixture, [
      { ...first, namespace: "cookbook", cluster: "cookbook-pg", database: "cookbook" },
    ]);
    expect(routeCluster(withCookbook, URL_STATE)).toBe("open-webui/open-webui-pg");
    expect(
      routeCluster(withCookbook, { ...DEFAULT_STATE, page: "queries", ns: ["cookbook"] }),
    ).toBe("cookbook/cookbook-pg");
  });

  it("the page renders the derived false as R10.27's screen, with no prop passed", () => {
    // The visible half of the flip: before this the screen needed a caller to
    // hand it `extensionInstalled: false`, and every real caller hands it
    // nothing. Now the payload alone puts it up.
    const rows: ExtensionPresenceView[] = [
      { namespace: "cookbook", cluster: "cookbook-pg", database: "cookbook", installed: false },
    ];
    const { container } = render(
      <QueriesPage
        state={at("cookbook/cookbook-pg")}
        onPatch={vi.fn()}
        cfg={CFG}
        fixtureOverride={payload(rows)}
      />,
    );
    const panel = container.querySelector(".state-panel") as HTMLElement;
    expect(panel.classList.contains("ext-screen")).toBe(true);
    expect(panel.getAttribute("data-state")).toBe("unavailable");
  });

  it("the prop still overrides the payload", () => {
    // `props.extensionInstalled ?? derived`, the same precedence as
    // `fixtureOverride` two lines above it in the page: a caller that names a
    // presence wins, so the flip cannot change what an existing named-fixture
    // route renders. The payload says installed, the prop says otherwise.
    const rows: ExtensionPresenceView[] = [
      { namespace: "cookbook", cluster: "cookbook-pg", database: "cookbook", installed: true },
    ];
    const { container } = render(
      <QueriesPage
        state={at("cookbook/cookbook-pg")}
        onPatch={vi.fn()}
        cfg={CFG}
        fixtureOverride={payload(rows)}
        extensionInstalled={false}
      />,
    );
    expect(container.querySelector(".state-panel")?.getAttribute("data-state")).toBe("unavailable");
  });
});

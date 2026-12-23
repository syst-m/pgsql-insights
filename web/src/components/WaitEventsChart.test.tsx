/* The chart's own contract: R10.9's bar half (`requirements.md:424`) and the
 * dataviz mark specs the component header claims to follow.
 *
 * Organised by the three exports, because each is a separate contract and the
 * component is mostly the second one rendered:
 *
 *   · `waitBuckets` — the grouping rule. This is where the interesting cases
 *     live, because the shipped fixture cannot show the second bucket kind:
 *     `testdata/api/wait-events.json` carries three buckets, all with
 *     `unknownWaitEvent: false`, so the Unrecognised bucket is built by
 *     flipping the one field under test (`cellWith`'s `unknown`), never by
 *     writing a cell out by hand. Counts are carried off the cells rather than
 *     re-derived, and one case checks the asymmetry that makes carrying
 *     load-bearing: a cell whose `sessionPids` name fewer sessions than its
 *     count — the top-50 cut.
 *   · `WAIT_RAMP` / `rampTier` / `rampStep` — the colour rule. The test pins the
 *     constant to the validator's own input string — the invocation the component
 *     header records — because `tokens.css` cannot be read from a test:
 *     `web/vite.config.ts` sets `css: false`, so every `.css` import, `?raw` and
 *     `import.meta.glob` included, resolves to an empty module under vitest.
 *   · `WaitEventsChart` — the drawing. Bar geometry, the axis tokens, the
 *     selection marker, the tooltip, and the table twin.
 *
 * Every test renders its own tree: RTL's automatic cleanup (vite.config.ts sets
 * `globals: true`) unmounts after each test, so a describe-level container is
 * empty from the second test onwards — the same reason `web/src/components/HealthBar.test.tsx:8-11`
 * gives for the same shape.
 */

import { fireEvent, render } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import { FIXTURE_ACTIVE_QUERIES, FIXTURE_WAIT_EVENTS } from "../api/fixtures";
import type { SessionView, WaitEventBucketView, WaitEventsResponse } from "../api/types";
import {
  describeWaitBuckets,
  rampStep,
  rampTier,
  WAIT_RAMP,
  WaitEventsChart,
  waitBuckets,
  type WaitBucket,
} from "./WaitEventsChart";

/** The fixture's three rows, named. Spreading one rather than writing a row keeps
 *  these cases honest about the *other* fields. */
const LOCK = FIXTURE_ACTIVE_QUERIES.data[0]!; // Lock/transactionid, active
const CLIENT = FIXTURE_ACTIVE_QUERIES.data[1]!; // Client/ClientRead, idle in transaction
const IO = FIXTURE_ACTIVE_QUERIES.data[2]!; // IO/DataFileRead, active

function rowWith(row: SessionView, overrides: Partial<SessionView>): SessionView {
  return { ...row, ...overrides };
}

/** One bucket cell the way the wire carries it: a `{Type, Event}` pair, its
 *  count, the unknown flag, and the pids it counts — built from a session row so
 *  the pair stays honest about the *other* fields, the way `rowWith` kept the
 *  rows honest. */
function cellWith(
  row: SessionView,
  overrides: { pid?: number; count?: number; unknown?: boolean } = {},
): WaitEventBucketView {
  return {
    waitEventType: row.waitEventType,
    waitEvent: row.waitEvent,
    count: overrides.count ?? 1,
    unknownWaitEvent: overrides.unknown ?? row.unknownWaitEvent,
    sessionPids: [overrides.pid ?? row.pid],
  };
}

/** A `WaitEventsResponse` carrying the cells and the rows they resolve against.
 *  The rows are the cells' own sessions unless a case supplies its own. */
function respOf(
  cells: WaitEventBucketView[],
  rows: readonly SessionView[],
): WaitEventsResponse {
  return {
    buckets: cells,
    sessions: [...rows],
    meta: { total: rows.length, truncated: false, generatedAt: FIXTURE_WAIT_EVENTS.meta.generatedAt },
    preCutSessions: rows.length,
  };
}

/** Render the chart and hand back the container. */
function chart(
  buckets: readonly WaitBucket[],
  props: { width?: number; selectedKey?: string | null; onSelect?: (key: string) => void } = {},
): HTMLElement {
  return render(<WaitEventsChart buckets={buckets} {...props} />).container;
}

/* ── the grouping rule ─────────────────────────────────────────────────────── */

describe("waitBuckets", () => {
  it("buckets the fixture's cells by their wait-event type", () => {
    const buckets = waitBuckets(FIXTURE_WAIT_EVENTS);
    // The golden's own cells: Lock carries 2, Client and IO carry 1 each, so the
    // sort is count desc → label asc and the carried counts order the bars.
    expect(buckets.map((b) => [b.key, b.count])).toEqual([
      ["Lock", 2],
      ["Client", 1],
      ["IO", 1],
    ]);
    expect(buckets.every((b) => b.kind === "named")).toBe(true);
  });

  it("folds two cells on the same pair into one bucket with one event row", () => {
    const second = rowWith(LOCK, { pid: 41999 });
    const buckets = waitBuckets(respOf([cellWith(LOCK), cellWith(second)], [LOCK, second]));
    expect(buckets).toHaveLength(1);
    const lock = buckets[0]!;
    expect(lock.count).toBe(2);
    expect(lock.events).toEqual([
      { event: "transactionid", count: 2, sessions: [LOCK, second] },
    ]);
  });

  it("gives an unrecognised pair its own bucket instead of folding it into its type", () => {
    // The coordinator's ruling on this page: "`unknownWaitEvent: true` is a third
    // bucket, not a subset of a named type." The fixture's Lock row, flagged.
    const buckets = waitBuckets(
      respOf([cellWith(LOCK), cellWith(LOCK, { pid: 41999, unknown: true })], [LOCK, LOCK]),
    );
    expect(buckets.map((b) => [b.key, b.count])).toEqual([
      ["Lock", 1],
      ["unrecognised", 1],
    ]);
    expect(buckets[1]!.label).toBe("Unrecognised");
    // The pair is the row identity inside that bucket, per the Go rollup's
    // `{Type, Event}` key (`internal/collector/activity.go:636`).
    expect(buckets[1]!.events[0]!.event).toBe("Lock/transactionid");
  });

  it("carries a count whose sessions the top-50 cut left out", () => {
    // The asymmetry counting the cells exists for: `WaitEventsResponse.sessions`
    // is R4.1's top-50 cut while the rollup counted every session, so a cell can
    // name one pid and carry sixty-one. The bar says sixty-one and the drill
    // lists the one row the cut kept — the count is the cell's, never the rows'.
    const cell = { ...cellWith(LOCK), count: 61 };
    const buckets = waitBuckets(respOf([cell], [LOCK]));
    expect(buckets).toHaveLength(1);
    expect(buckets[0]!.count).toBe(61);
    expect(buckets[0]!.events[0]!.count).toBe(61);
    expect(buckets[0]!.sessions.map((s) => s.pid)).toEqual([LOCK.pid]);
  });

  it("has no not-waiting bucket to make — the producer skipped those sessions", () => {
    // The divergence the derivation used to carry: `internal/collector/activity.go:697`
    // drops a session that is not waiting before the rollup groups, so the cells
    // arrive already rolled and no empty-pair bucket ever reaches the wire. The
    // kind died with the derivation; what is left of it is this sentence.
    const buckets = waitBuckets(FIXTURE_WAIT_EVENTS);
    expect(buckets.map((b) => b.kind)).toEqual(["named", "named", "named"]);
    expect(buckets.map((b) => b.label)).not.toContain("Not waiting");
  });

  it("sorts buckets by count descending, then by label", () => {
    const second = rowWith(LOCK, { pid: 41999 });
    const activity = rowWith(LOCK, { pid: 41998, waitEventType: "Activity", waitEvent: "LogicalApplyMain" });
    const buckets = waitBuckets(
      respOf(
        [cellWith(LOCK), cellWith(second), cellWith(CLIENT), cellWith(activity)],
        [LOCK, second, CLIENT, activity],
      ),
    );
    expect(buckets.map((b) => [b.key, b.count])).toEqual([
      ["Lock", 2],
      ["Activity", 1],
      ["Client", 1],
    ]);
  });

  it("sorts the events inside a bucket by count descending, then by name", () => {
    const second = rowWith(LOCK, { pid: 41999 });
    const third = rowWith(LOCK, { pid: 41998, waitEvent: "relation" });
    const buckets = waitBuckets(
      respOf([cellWith(LOCK), cellWith(second), cellWith(third)], [LOCK, second, third]),
    );
    expect(buckets[0]!.events.map((e) => [e.event, e.count])).toEqual([
      ["transactionid", 2],
      ["relation", 1],
    ]);
  });

  it("returns nothing for no buckets", () => {
    expect(waitBuckets(respOf([], []))).toEqual([]);
  });
});

/* ── the colour rule ───────────────────────────────────────────────────────── */

describe("WAIT_RAMP", () => {
  it("is exactly the four steps the header names, in validator order", () => {
    // This is the component header's documented validator invocation —
    // `node validate_palette.js "#86b6ef,#5598e7,#2a78d6,#184f95" --mode light
    // --ordinal` — restated as the constant's own value, so the test pins the
    // string that was validated rather than a second opinion on it. The token
    // names are in the same table because the drawing tests assert the bars paint
    // with `var(--blue-*)`: this is what ties those names to these hexes.
    expect(WAIT_RAMP.map((s) => `${s.token}:${s.hex}`)).toEqual([
      "--blue-250:#86b6ef",
      "--blue-350:#5598e7",
      "--blue-450:#2a78d6",
      "--blue-600:#184f95",
    ]);
  });

  it("runs light to dark, which is what a sequential ramp means", () => {
    // Relative luminance, computed rather than eyeballed, and in the same order
    // the validator's ordinal mode checks (lightness monotonicity).
    const lum = (hex: string): number => {
      const [r, g, b] = [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16) / 255);
      return 0.2126 * r! + 0.7152 * g! + 0.0722 * b!;
    };
    const lightness = WAIT_RAMP.map((s) => lum(s.hex));
    expect([...lightness].sort((a, b) => b - a)).toEqual(lightness);
  });
});

describe("rampTier", () => {
  it("assigns quartiles of the largest bucket, not ranks", () => {
    const cases: [number, number, number][] = [
      [10, 10, 3], // > 75 %
      [8, 10, 3],
      [7, 10, 2], // > 50 %
      [5, 10, 1],
      [4, 10, 1], // > 25 %
      [3, 10, 1],
      [2, 10, 0],
      [1, 10, 0],
      [0, 0, 0], // degenerate: nothing to scale against
      [0, 5, 0],
    ];
    for (const [count, max, tier] of cases) {
      expect(rampTier(count, max), `rampTier(${count}, ${max})`).toBe(tier);
    }
  });

  it("gives two equal counts the same step", () => {
    // The property a rank-based colouring loses: equal values, equal colour.
    const second = rowWith(LOCK, { pid: 41999 });
    const rows = [LOCK, second, CLIENT];
    const buckets = waitBuckets(respOf([cellWith(LOCK), cellWith(second), cellWith(CLIENT)], rows));
    const lock = buckets.find((b) => b.key === "Lock")!;
    const tied = waitBuckets(respOf([cellWith(LOCK), cellWith(CLIENT)], [LOCK, CLIENT]));
    const lockTied = tied.find((b) => b.key === "Lock")!;
    expect(rampStep(lock.count, 2).token).toBe(rampStep(lockTied.count, 1).token);
  });
});

/* ── the drawing ───────────────────────────────────────────────────────────── */

/** Two buckets, one tied pair and one single, so the tiers differ: Lock 2/2 →
 *  `--blue-600` (r 1.0), Client 1/2 → `--blue-350` (r 0.5, the top of tier 1). */
const TWO_LOCK = rowWith(LOCK, { pid: 41999 });
const TWO_BUCKETS = waitBuckets(
  respOf([cellWith(LOCK), cellWith(TWO_LOCK), cellWith(CLIENT)], [LOCK, TWO_LOCK, CLIENT]),
);

describe("WaitEventsChart", () => {
  it("renders a card with the chart frame and one bar per bucket", () => {
    const container = chart(TWO_BUCKETS);
    expect(container.querySelector('[data-panel="wait-events"]')).not.toBeNull();
    expect(container.querySelector(".chart-frame")).not.toBeNull();
    const bars = Array.from(container.querySelectorAll("svg path[fill^='var(--blue-']"));
    expect(bars.map((p) => p.getAttribute("fill"))).toEqual(["var(--blue-600)", "var(--blue-350)"]);
  });

  it("draws each bar as a square-based, 4px-rounded path at the plot origin", () => {
    const container = chart(TWO_BUCKETS);
    const bars = Array.from(container.querySelectorAll("svg path[fill^='var(--blue-']"));
    const lock = bars[0]!;
    // width 720 − 168 label column − 48 value column = 504 plot; the largest
    // bucket fills it, so the path's straight run ends at 504 − 4.
    expect(lock.getAttribute("transform")).toBe("translate(168 0)");
    expect(lock.getAttribute("d")).toMatch(/^M 0 0 H 500 A 4 4 0 0 1 504 4 V 12 A 4 4 0 0 1 500 16 H 0 Z$/);
    // The smaller bucket is half as wide: 252.
    expect(bars[1]!.getAttribute("d")).toMatch(/^M 0 0 H 248 A 4 4 0 0 1 252 4/);
  });

  it("draws the axis with a baseline rule and gridlines in the grid token", () => {
    const container = chart(TWO_BUCKETS);
    const lines = Array.from(container.querySelectorAll("svg line"));
    expect(lines).toHaveLength(5); // 0/25/50/75/100 % of max
    expect(lines[0]!.getAttribute("stroke")).toBe("var(--baseline)");
    for (const line of lines.slice(1)) {
      expect(line.getAttribute("stroke")).toBe("var(--gridline)");
    }
  });

  it("labels every bar with its count in the mark-label class, never in the bar's colour", () => {
    const container = chart(TWO_BUCKETS);
    const labels = Array.from(container.querySelectorAll("svg text.mark-label"));
    expect(labels.map((t) => t.textContent)).toEqual(["2", "1"]);
    for (const label of labels) {
      expect(label.getAttribute("fill")).toBe("var(--text-secondary)");
    }
  });

  it("names the buckets in the bucket column in the primary ink", () => {
    const container = chart(TWO_BUCKETS);
    const names = Array.from(
      container.querySelectorAll("svg text:not(.spark-axis-label):not(.mark-label)"),
    );
    expect(names.map((t) => t.textContent)).toEqual(["Lock", "Client"]);
    expect(names.every((t) => t.getAttribute("fill") === "var(--text-primary)")).toBe(true);
  });

  it("marks the selected bucket with an outline and aria-current, not a fill change", () => {
    // The hit target exists only in interactive mode (`onSelect` set) — how the
    // page renders it, and the only element that can carry `aria-current`.
    const container = chart(TWO_BUCKETS, { selectedKey: "Lock", onSelect: () => {} });
    const hit = container.querySelector('rect[role="button"][aria-current="true"]');
    expect(hit).not.toBeNull();
    expect(hit!.getAttribute("aria-label")).toBe("Lock: 2 of 3 sessions");
    const outline = container.querySelector("svg rect[stroke='var(--text-secondary)']");
    expect(outline).not.toBeNull();
    // The bar itself is untouched: selection is not a colour, per R10.23.
    expect(container.querySelectorAll("svg path[fill='var(--blue-600)']")).toHaveLength(1);
  });

  it("calls onSelect when a bar's hit target is clicked", () => {
    const onSelect = vi.fn();
    const container = chart(TWO_BUCKETS, { onSelect });
    const hits = Array.from(container.querySelectorAll('rect[role="button"]'));
    expect(hits).toHaveLength(2);
    fireEvent.click(hits[1]!);
    expect(onSelect).toHaveBeenCalledWith("Client");
  });

  it("shows the tooltip on hover with the value before the label", () => {
    // Hover lives on the hit target too, so this needs the interactive render.
    const container = chart(TWO_BUCKETS, { onSelect: () => {} });
    const hit = container.querySelector('rect[role="button"]')!;
    expect(container.querySelector(".viz-tooltip")).toBeNull();
    fireEvent.mouseEnter(hit);
    const tip = container.querySelector(".viz-tooltip");
    expect(tip).not.toBeNull();
    const [value, label] = Array.from(tip!.children);
    expect(value!.className).toBe("tt-value");
    expect(value!.textContent).toBe("2");
    expect(label!.className).toBe("tt-label");
    expect(label!.textContent).toBe("Lock");
    fireEvent.mouseLeave(hit);
    expect(container.querySelector(".viz-tooltip")).toBeNull();
  });

  it("renders the table twin and no legend box", () => {
    const container = chart(TWO_BUCKETS);
    // One series → no legend (the skill's rule); the twin is the styled data
    // table, and it is the only table the chart renders.
    expect(container.querySelectorAll("table")).toHaveLength(1);
    expect(container.querySelector("table.data")).not.toBeNull();
    const rows = Array.from(container.querySelectorAll("table.data tbody tr"));
    expect(rows).toHaveLength(2);
    const cells = Array.from(rows[0]!.querySelectorAll("th,td")).map((c) => c.textContent);
    expect(cells).toEqual(["Lock", "2", "67%"]);
  });

  it("says so in one line when there is nothing to draw", () => {
    const container = chart([]);
    expect(container.querySelector(".chart-empty")).not.toBeNull();
    expect(container.querySelector("svg")).toBeNull();
  });
});

/* ── the text equivalent ───────────────────────────────────────────────────── */

describe("describeWaitBuckets", () => {
  it("names the total and every bucket", () => {
    expect(
      describeWaitBuckets(waitBuckets(respOf([cellWith(LOCK), cellWith(CLIENT), cellWith(IO)], [LOCK, CLIENT, IO]))),
    ).toBe("3 sessions across 3 wait-event buckets: Client 1, IO 1, Lock 1.");
  });

  it("answers for an empty set", () => {
    expect(describeWaitBuckets([])).toBe("No wait events.");
  });
});

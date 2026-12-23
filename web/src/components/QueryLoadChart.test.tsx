/* R10.7's per-minute load chart — the small multiples, the six-metric set G3
 * widened, the one hue per frame that the six demanded, and the one multiply that
 * keeps seconds from being read as milliseconds.
 *
 * `formatSec` is tested first and hardest because it is the component's only
 * arithmetic: every other assertion is about which DOM nodes exist, and a wrong
 * multiplier changes no DOM at all. A 42.7-second minute rendered as "43 ms" is
 * a 1000× error that still looks like a plausible duration, which is what makes
 * it invisible without a test.
 */

import { fireEvent, render } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import type { QuerySeries, QuerySeriesPoint } from "../api/types";
import { formatTimestamp } from "../lib/format";
import {
  formatSec,
  loadCsvTable,
  loadEmptyNote,
  QueryLoadChart,
  SERIES_METRICS,
  seriesAxisLabels,
  seriesWindow,
  seriesXLabels,
  sliceSeries,
} from "./QueryLoadChart";
import { axisTimeLabel } from "./Sparkline";

/* The three minutes are named rather than indexed: `noUncheckedIndexedAccess`
 * makes `POINTS[0]` `QuerySeriesPoint | undefined`, and spreading that
 * optionalises all seven fields. */
const M0: QuerySeriesPoint = {
  timestamp: "2026-11-20T09:11:00Z",
  executionTimeSeconds: 1.8,
  rows: 12,
  sharedBlocksHit: 40,
  sharedBlocksRead: 7,
  lockTimeSeconds: 0.2,
  ioTimeSeconds: 0.024,
};
const M1: QuerySeriesPoint = {
  timestamp: "2026-11-20T09:12:00Z",
  executionTimeSeconds: 42.7,
  rows: 981,
  sharedBlocksHit: 2044,
  sharedBlocksRead: 61,
  lockTimeSeconds: 1.4,
  ioTimeSeconds: 0.2092,
};
const M2: QuerySeriesPoint = {
  timestamp: "2026-11-20T09:13:00Z",
  executionTimeSeconds: 75,
  rows: 4,
  sharedBlocksHit: 18,
  sharedBlocksRead: 3,
  lockTimeSeconds: 0,
  ioTimeSeconds: 0.0103,
};

const POINTS: QuerySeriesPoint[] = [M0, M1, M2];

/** The same three minutes with a hole: `ioTimeSeconds` null in the middle one.
 *  Of the six fields only the two G3 added are nullable on the wire, so only
 *  their frames can hold one, and a zero-filled hole would read as "this minute
 *  cost nothing" rather than as no measurement. */
const HOLES: QuerySeriesPoint[] = [M0, { ...M1, ioTimeSeconds: null }, M2];

/** The same, with the whole nullable column absent — the case where one frame
 *  has nothing to draw and the other five still do. */
const NO_IO: QuerySeriesPoint[] = [M0, M1, M2].map((point) => ({ ...point, ioTimeSeconds: null }));

const SERIES: QuerySeries = {
  fingerprint: "843923b9a0257cf80f1dff554e7dc8fdfc05f489328e8376513124dfb42996e3",
  queryid: "4459823716093821447",
  namespace: "open-webui",
  cluster: "open-webui-pg",
  points: POINTS,
};

describe("formatSec", () => {
  it("multiplies by 1000 before handing the value to the ms formatter", () => {
    // The R16.8 units rule in one assertion: series points are seconds, every
    // other duration in the app is milliseconds.
    expect(formatSec(1.8)).toBe("1.80 s");
    expect(formatSec(42.7)).toBe("42.70 s");
  });

  it("keeps a sub-second value in ms, where the formatter's own contract puts it", () => {
    expect(formatSec(0.5)).toBe("500 ms");
    expect(formatSec(0)).toBe("0.0 ms");
  });

  it("crosses into minutes the way the shared formatter does", () => {
    expect(formatSec(75)).toBe("1m 15s");
  });

  it("does not leak float artefacts into the rendered digits", () => {
    // 42.7 is not exactly representable; 42.7 * 1000 is 42700.000000000004. The
    // round-to-hundredths step is what stops the formatter printing that.
    expect(formatSec(42.7)).not.toContain("000000000004");
  });
});

describe("SERIES_METRICS", () => {
  it("is R9.5's per-query family, in the order the load graph reads", () => {
    // G3's change, and the order is GCP's: the three durations first — note the
    // DTO lists lock before io and the vendor's load graph does not — then the
    // three counts in R9.5's own order.
    expect(SERIES_METRICS.map((m) => m.metric)).toEqual([
      "execution_time",
      "io_time",
      "lock_time",
      "rows",
      "shared_blocks_hit",
      "shared_blocks_read",
    ]);
  });

  it("carries the two G3 named, and gives exactly the three seconds fields formatSec", () => {
    // The S25 ruling kept `lock_time` out of the per-query family and this array
    // said so in as many words; G3's argument was the vendor's, whose load graph
    // shows IO wait and lock wait beside CPU. Both new measures are seconds, so
    // both take the seconds formatter — and the three counts must not join them,
    // which is the same units bug in the other direction.
    const seconds = SERIES_METRICS.filter((m) => m.format === formatSec).map((m) => m.key);
    expect(seconds).toEqual(["executionTimeSeconds", "ioTimeSeconds", "lockTimeSeconds"]);
  });

  it("names a formatter for every metric, so no frame renders a raw number", () => {
    // The two unit families: seconds-valued metrics go through formatSec, counts
    // through formatNumber. A metric with the wrong one is the units bug again.
    expect(SERIES_METRICS.find((m) => m.key === "executionTimeSeconds")?.format).toBe(formatSec);
    for (const m of SERIES_METRICS) expect(typeof m.format).toBe("function");
  });
});

describe("seriesXLabels", () => {
  it("renders every point's timestamp through the shared formatter", () => {
    // R10.21: every timestamp the API emits is RFC 3339 UTC; the shared formatter
    // is the app's one rendering of that. Index-aligned with the values so the
    // sparkline's tick selection labels the minute it points at.
    expect(seriesXLabels(POINTS)).toEqual(POINTS.map((p) => formatTimestamp(p.timestamp)));
  });

  it("returns nothing for no points", () => {
    expect(seriesXLabels([])).toEqual([]);
  });
});

describe("seriesAxisLabels", () => {
  it("gives the axis the short form of the same points, in the same order", () => {
    // The axis and the tooltip want two different strings for one point (see
    // `Sparkline.tsx`'s `axisTimeLabel`); this pins that the axis array is that
    // short form over the same points in the same order, not a re-derived subset.
    expect(seriesAxisLabels(POINTS)).toEqual(POINTS.map((p) => axisTimeLabel(p.timestamp)));
    for (const label of seriesAxisLabels(POINTS)) expect(label).toMatch(/^\d{2}:\d{2}$/);
  });

  it("returns nothing for no points", () => {
    expect(seriesAxisLabels([])).toEqual([]);
  });
});

describe("QueryLoadChart", () => {
  it("draws one framed sparkline per metric — small multiples, not one chart", () => {
    // The one-axis rule: six measures on three scales cannot share a chart, and
    // the skill's remedy is small multiples. Six svgs is the shape of that, and
    // the count is the array's rather than a number this file could go stale on.
    const { container } = render(<QueryLoadChart series={SERIES} />);
    expect(container.querySelectorAll("svg.sparkline")).toHaveLength(SERIES_METRICS.length);
    expect(container.querySelectorAll(".small-multiple")).toHaveLength(SERIES_METRICS.length);
  });

  it("titles each frame with the display name and the R9.4 metric name", () => {
    // The metric name is printed alongside the label so a reader can tie the
    // frame to the spec and to the PromQL name without a legend.
    const { container } = render(<QueryLoadChart series={SERIES} />);
    expect(container.querySelectorAll(".small-multiple-title")).toHaveLength(SERIES_METRICS.length);
    expect(container.querySelector(".small-multiple-metric")?.textContent).toBe("execution_time");
  });

  it("gives every frame its own hue, in the fixed order and never cycled", () => {
    // The class is the whole colour mechanism: `.spark-hue--<slug>` sets
    // `--spark-hue`, and `.spark-line` / `.spark-marker` read it. Asserted as an
    // ordered list because both halves of the rule are about order — one hue per
    // measure, the six slots ascending the column top to bottom — and a set
    // comparison would pass a repainted survivor.
    const { container } = render(<QueryLoadChart series={SERIES} />);
    const figures = Array.from(container.querySelectorAll("figure.small-multiple"));
    expect(figures.map((f) => f.getAttribute("class"))).toEqual(
      SERIES_METRICS.map((m) => `small-multiple spark-hue--${m.slug}`),
    );
  });

  it("counts the minutes in the card head, singularly for one", () => {
    const { container } = render(<QueryLoadChart series={SERIES} />);
    expect(container.querySelector(".card-actions .card-meta")?.textContent).toBe("3 minutes");
    const one = render(<QueryLoadChart series={{ ...SERIES, points: POINTS.slice(0, 1) }} />);
    expect(one.container.querySelector(".card-actions .card-meta")?.textContent).toBe("1 minute");
  });

  it("feeds each frame the values of its own field", () => {
    // The field-to-frame wiring: hover the second point of the first frame and
    // the tooltip must show that point's executionTimeSeconds, formatted as a
    // duration — which also re-proves the multiply through the render path.
    const { container } = render(<QueryLoadChart series={SERIES} />);
    const hits = container.querySelectorAll(".small-multiple .spark-hit");
    expect(hits.length).toBeGreaterThan(0);
    fireEvent.mouseEnter(hits[1] as Element);
    expect(container.querySelector(".small-multiple .viz-tooltip .tt-value")?.textContent).toBe(
      "42.70 s",
    );
  });

  it("says the client has not requested the series when the prop is absent", () => {
    // The documented stand-in for A4's missing `fetchQuerySeries`. R10.13 forbids
    // a blank box, and this is the case where the page has data but no chart.
    const { container } = render(<QueryLoadChart />);
    const empty = container.querySelector("[data-testid='load-empty']");
    expect(empty?.textContent).toContain("No series loaded");
    expect(empty?.textContent).toContain("/api/v1/insights/queries/series");
    expect(container.querySelector(".small-multiples")).toBeNull();
  });

  it("says the store has no samples when the series is empty", () => {
    // A different answer to a different question: one needs the fetcher, the
    // other needs the collector. Collapsing them into one sentence loses which.
    const { container } = render(<QueryLoadChart series={{ ...SERIES, points: [] }} />);
    expect(container.querySelector("[data-testid='load-empty']")?.textContent).toBe(
      "The store has no per-minute samples for this fingerprint.",
    );
  });

  it("drops a null minute from one frame without shifting the others", () => {
    // G3's nullable pair, and the bug this guards is the one the drop itself
    // invites: `Sparkline` indexes its labels by the *filtered* position, so a
    // frame whose values are two minutes long must be handed two labels or its
    // x-axis reads the wrong minute under every marker. Zero-filling instead
    // would keep three points and print a measured "0.00 s" for a minute the
    // store never measured — a different wrong answer with the same shape.
    const { container } = render(<QueryLoadChart series={{ ...SERIES, points: HOLES }} />);
    const io = container.querySelector("figure.spark-hue--io");
    const exec = container.querySelector("figure.spark-hue--exec");
    expect(io?.querySelectorAll(".spark-hit")).toHaveLength(2);
    expect(exec?.querySelectorAll(".spark-hit")).toHaveLength(3);
    expect(Array.from(io?.querySelectorAll(".spark-x-labels text") ?? []).map((t) => t.textContent)).toEqual(
      [M0, M2].map((t) => axisTimeLabel(t.timestamp)),
    );
    // The other five frames are untouched: one measure missing a minute is not
    // the chart being empty.
    expect(io?.querySelector("[data-frame-empty]")).toBeNull();
    expect(container.querySelector("[data-testid='load-empty']")).toBeNull();
  });

  it("explains the one frame that has nothing left to draw", () => {
    // R10.13 per frame rather than per chart. This is reachable only through the
    // two nullable fields — `execution_time`, `rows` and the block counts are
    // non-nullable on the wire — which is why the frame's own sentence did not
    // exist before G3.
    const { container } = render(<QueryLoadChart series={{ ...SERIES, points: NO_IO }} />);
    expect(container.querySelector("[data-frame-empty='io']")?.textContent).toBe(
      "IO wait has no per-minute samples in this window.",
    );
    expect(container.querySelectorAll("svg.sparkline")).toHaveLength(SERIES_METRICS.length - 1);
    expect(container.querySelector("[data-testid='load-empty']")).toBeNull();
  });
});

/* ── the G6 seam: the four exports the two page mounts are built from ─────── */

describe("seriesWindow", () => {
  it("spans the earliest and latest minute the series holds", () => {
    // In seconds, not milliseconds: `TimeWindow` is the unit the deep link and
    // the route's `startTime`/`endTime` both speak. `Date.parse` rather than
    // `epochSeconds` so the expectation is not the implementation's own helper.
    expect(seriesWindow(POINTS)).toEqual({
      start: Date.parse("2026-11-20T09:11:00Z") / 1000,
      end: Date.parse("2026-11-20T09:13:00Z") / 1000,
    });
  });

  it("is the epoch zero window when no minute parses, which is what disables the mount", () => {
    // 0 is not a plausible bound for a query series, so the page can read it as
    // "no window" and gate the four controls on it instead of linking to 1970.
    expect(seriesWindow([])).toEqual({ start: 0, end: 0 });
    expect(seriesWindow([{ ...M0, timestamp: "not a timestamp" }])).toEqual({ start: 0, end: 0 });
  });
});

describe("sliceSeries", () => {
  it("keeps both ends of the window, because the dragged-to minute is the point", () => {
    const bounds = { start: Date.parse("2026-11-20T09:12:00Z") / 1000, end: Date.parse("2026-11-20T09:13:00Z") / 1000 };
    expect(sliceSeries(POINTS, bounds).map((p) => p.timestamp)).toEqual([
      "2026-11-20T09:12:00Z",
      "2026-11-20T09:13:00Z",
    ]);
  });

  it("drops an unparseable minute with the nulls the frames already drop", () => {
    // Otherwise a bad row survives the zoom and vanishes one frame later, and
    // the two halves of the same chart disagree about how many minutes there are.
    const bad: QuerySeriesPoint[] = [{ ...M1, timestamp: "yesterday" }, M0, M1, M2];
    expect(sliceSeries(bad, seriesWindow(POINTS))).toHaveLength(POINTS.length);
    expect(sliceSeries(bad, { start: 0, end: Number.MAX_SAFE_INTEGER })).toHaveLength(POINTS.length);
  });

  it("is the whole series when the bounds are the series' own span", () => {
    // The un-zoomed case: `fullWindow` and the slice it produces must be equal,
    // or the chart's x-domain is not the window the toolbar reports.
    expect(sliceSeries(POINTS, seriesWindow(POINTS))).toEqual(POINTS);
  });
});

describe("loadCsvTable", () => {
  it("takes its header and its rows from the same array", () => {
    // The one reason this is a function and not a literal per mount: a hand-
    // written header and a hand-written row are two lists that can disagree, and
    // G3's whole subject is that the set of six is one array.
    expect(loadCsvTable([]).header).toEqual(["minute", ...SERIES_METRICS.map((m) => m.metric)]);
    expect(loadCsvTable(POINTS)).toEqual({
      header: ["minute", "execution_time", "io_time", "lock_time", "rows", "shared_blocks_hit", "shared_blocks_read"],
      rows: [
        ["2026-11-20T09:11:00Z", 1.8, 0.024, 0.2, 12, 40, 7],
        ["2026-11-20T09:12:00Z", 42.7, 0.2092, 1.4, 981, 2044, 61],
        ["2026-11-20T09:13:00Z", 75, 0.0103, 0, 4, 18, 3],
      ],
    });
  });

  it("leaves a missing minute empty rather than zero", () => {
    const table = loadCsvTable(HOLES);
    expect(table.rows[1]).toEqual(["2026-11-20T09:12:00Z", 42.7, null, 1.4, 981, 2044, 61]);
  });
});

describe("loadEmptyNote", () => {
  it("is the one sentence the page and the chart both render", () => {
    // The Query Detail mount hands this to the toolbar's `emptyNote` slot, so
    // the string has to be the same in two places by construction.
    expect(loadEmptyNote(undefined)).toContain("No series loaded");
    expect(loadEmptyNote({ ...SERIES, points: [] })).toBe("The store has no per-minute samples for this fingerprint.");
  });
});

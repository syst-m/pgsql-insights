/* R10.10's plot: the contract `SystemMetricChart.tsx`'s header claims — the
 * dataviz mark specs, the R10.19 four clauses as shipped, and R10.23's twin.
 *
 * Organised by the three exports, the same shape `WaitEventsChart.test.tsx`
 * gives:
 *
 *   · `systemMetricGeom` — the geometry. The flat-domain widening and the
 *     window clipping are the two rules a wrong scale hides behind, and both
 *     are assertable on the pure function alone.
 *   · `SERIES_HUES_LIGHT` — the colour rule's transcription. The five light
 *     steps are pinned to the validator's own input prefix, the set
 *     `make palette-check` runs over `tokens.css`'s slots 1–5, because
 *     `tokens.css` cannot be read from a test (`css: false` in
 *     `web/vite.config.ts`, the same reason `WaitEventsChart.test.tsx` pins
 *     `WAIT_RAMP`).
 *   · `SystemMetricChart` — the drawing: one line per line handed in, the
 *     legend's hide behaviour, the crosshair tooltip, the R10.13 sentence,
 *     the twin, and the export the PNG control rasters.
 *
 * The readings are built from literals rather than from the fixture: the
 * chart never sees the fixture, and a line whose points are `[09:11, 41.3]`
 * says what it means where `FIXTURE_SYSTEM_METRIC.data[0]` would say only
 * where it came from. The fixture's own values are pinned in
 * `SystemInsights.test.tsx`, where the page's readings are.
 */

import { fireEvent, render } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import type { SystemSeriesPoint } from "../api/types";
import { exportPlotPng } from "./ChartToolbar";
import {
  SERIES_HUES_LIGHT,
  SystemMetricChart,
  systemMetricGeom,
  type SystemMetricLine,
} from "./SystemMetricChart";

/** The fixture window's epoch bounds, as seconds: the chart's x domain is the
 *  window the page hands it, and the readings below sit inside these bounds. */
const epoch = (iso: string): number => Math.floor(Date.parse(iso) / 1000);
const W = { start: epoch("2026-11-21T08:12:00Z"), end: epoch("2026-11-21T10:00:00Z") };

const pt = (timestamp: string, value: number): SystemSeriesPoint => ({ timestamp, value });

function line(
  key: string,
  label: string,
  slot: number,
  points: readonly SystemSeriesPoint[],
): SystemMetricLine {
  return { key, label, slot, points };
}

const PG1 = line("open-webui-pg-1", "open-webui-pg-1", 0, [
  pt("2026-11-21T09:11:00Z", 41.3),
  pt("2026-11-21T09:12:00Z", 39.8),
]);
const PG2 = line("open-webui-pg-2", "open-webui-pg-2", 1, [
  pt("2026-11-21T09:11:00Z", 38.7),
  pt("2026-11-21T09:12:00Z", 40.2),
]);

/* ── the geometry ─────────────────────────────────────────────────────────── */

describe("systemMetricGeom", () => {
  it("widens a flat domain by one, the Sparkline rule", () => {
    const flat = [line("a", "a", 0, [pt("2026-11-21T09:11:00Z", 42.7), pt("2026-11-21T09:12:00Z", 42.7)])];
    const [lo, hi] = systemMetricGeom(flat, W, 720, 200).domain;
    expect(hi - lo).toBe(1);
  });

  it("computes the domain over in-window points only", () => {
    // One reading a day before the window: the domain must be the in-window
    // pair's own, or an out-of-window outlier would stretch every line.
    const withOutlier = [
      line("a", "a", 0, [pt("2026-11-20T09:11:00Z", 0), pt("2026-11-21T09:11:00Z", 41.3), pt("2026-11-21T09:12:00Z", 39.8)]),
    ];
    const [lo, hi] = systemMetricGeom(withOutlier, W, 720, 200).domain;
    expect(lo).toBe(39.8);
    expect(hi).toBe(41.3);
  });

  it("maps the window's edges to the plot's edges", () => {
    const geom = systemMetricGeom([PG1], W, 720, 200);
    expect(geom.x(W.start)).toBe(0);
    expect(geom.x(W.end)).toBe(720);
    expect(geom.y(geom.domain[1])).toBe(0);
    expect(geom.y(geom.domain[0])).toBe(200);
  });
});

/* ── the colour rule ──────────────────────────────────────────────────────── */

describe("SERIES_HUES_LIGHT", () => {
  it("pins the five light steps the validator's light run takes", () => {
    // The set's first five are `tokens.css`'s slots 1–5 light step — the list
    // `make palette-check` extracts. A re-order or a re-step shows up here
    // before it shows up in a rendered chart nobody screenshots.
    expect(SERIES_HUES_LIGHT).toEqual(["#2a78d6", "#eb6834", "#1baf7a", "#eda100", "#e87ba4"]);
  });
});

/* ── the drawing ──────────────────────────────────────────────────────────── */

function chart(
  lines: readonly SystemMetricLine[],
  props: { window?: typeof W; emptyNote?: string } = {},
): HTMLElement {
  return render(
    <SystemMetricChart
      lines={lines}
      window={props.window ?? W}
      label="OS"
      emptyNote={props.emptyNote ?? "Nothing to draw."}
    />,
  ).container;
}

describe("SystemMetricChart", () => {
  it("draws one path per line, each stroked with its entity's slot", () => {
    const c = chart([PG1, PG2]);
    const groups = c.querySelectorAll("svg [data-line]");
    expect(groups.length).toBe(2);
    const first = groups[0]!.querySelector("path");
    expect(first?.getAttribute("style")).toContain("var(--series-1");
    expect(groups[1]!.querySelector("path")?.getAttribute("style")).toContain("var(--series-2");
    // The mark spec: the end marker carries the 2px surface ring.
    const marker = groups[0]!.querySelector("circle");
    expect(marker?.getAttribute("r")).toBe("4");
    expect(marker?.getAttribute("style")).toContain("var(--surface-1");
  });

  it("draws no legend box for a single line — the card title names it", () => {
    expect(chart([PG1]).querySelector(".smc-legend")).toBeNull();
    expect(chart([PG1, PG2]).querySelector(".smc-legend")).not.toBeNull();
  });

  it("hides and restores a line from its legend swatch", () => {
    const c = chart([PG1, PG2]);
    const legend = c.querySelectorAll<HTMLButtonElement>(".smc-legend-item");
    expect(legend.length).toBe(2);
    fireEvent.click(legend[0]!);
    expect(legend[0]!.getAttribute("aria-pressed")).toBe("true");
    // The hidden line's group leaves the plot; the survivor stays.
    const drawn = c.querySelectorAll("svg [data-line]");
    expect(drawn.length).toBe(1);
    expect(drawn[0]!.getAttribute("data-line")).toBe("open-webui-pg-2");
    fireEvent.click(c.querySelectorAll<HTMLButtonElement>(".smc-legend-item")[0]!);
    expect(c.querySelectorAll("svg [data-line]").length).toBe(2);
  });

  it("carries R10.13's sentence when nothing is plottable", () => {
    const c = chart([], { emptyNote: "No readings at all." });
    expect(c.querySelector("svg")).toBeNull();
    expect(c.querySelector(".chart-empty")?.textContent).toBe("No readings at all.");
    // A line that exists and carries no readings is the same picture.
    const hollow = chart([line("a", "a", 0, [])], { emptyNote: "Hollow." });
    expect(hollow.querySelector("svg")).toBeNull();
    expect(hollow.querySelector(".chart-empty")?.textContent).toBe("Hollow.");
  });

  it("crosshairs to the nearest data time and lists every line there", () => {
    const c = chart([PG1, PG2]);
    const hits = c.querySelectorAll("rect.smc-hit");
    expect(hits.length).toBeGreaterThan(0);
    fireEvent.mouseEnter(hits[0]!);
    const tip = c.querySelector('[data-testid="smc-tooltip"]');
    expect(tip).not.toBeNull();
    // Values lead, labels follow (interaction.md), and the reading is the
    // fixture's own first minute: 41.3 + 38.7 rendered through the default
    // formatter, per row.
    expect(tip?.textContent).toContain("41.3");
    expect(tip?.textContent).toContain("38.7");
    expect(tip?.textContent).toContain("open-webui-pg-1");
    expect(c.querySelector("line.smc-crosshair")).not.toBeNull();
    fireEvent.mouseLeave(hits[0]!);
    expect(c.querySelector('[data-testid="smc-tooltip"]')).toBeNull();
  });

  it("labels the line ends in text tokens, thinned when they collide", () => {
    const c = chart([PG1, PG2]);
    const labels = c.querySelectorAll("text.smc-end-label");
    // Two lines, two end labels, and neither wears the series colour: the
    // fill is the text token, the identity rides the line beside it.
    expect(labels.length).toBeGreaterThanOrEqual(1);
    for (const l of labels) {
      expect(l.getAttribute("style")).toContain("var(--text-secondary");
    }
  });

  it("twins the readings in a table of label and latest value", () => {
    const c = chart([PG1, PG2]);
    const rows = c.querySelectorAll("table.smc-twin tbody tr");
    expect(rows.length).toBe(2);
    expect(rows[0]!.querySelector("td")?.textContent).toContain("open-webui-pg-1");
    // The latest reading is 09:12's — the twin's column, not the tooltip's.
    expect(rows[0]!.querySelector("td.num")?.textContent).toContain("39.8");
    expect(rows[1]!.querySelector("td.num")?.textContent).toContain("40.2");
  });

  it("exports through the toolbar's PNG path", async () => {
    // R5.1's [A] clause's "PNG export produces a valid image": the page hands
    // `exportPlotPng` the plot element, and it answers with a file — a canvas
    // raster where the host has one, the serialized SVG where it does not. jsdom
    // has no canvas, so this host takes the SVG branch; the assertion is the
    // pair's shape either way: a data URL named after the chart.
    const c = chart([PG1, PG2]);
    const svg = c.querySelector("svg");
    expect(svg).not.toBeNull();
    const image = await exportPlotPng(svg, "os");
    expect(image).not.toBeNull();
    expect(image?.href.startsWith("data:")).toBe(true);
    expect(image?.mime.startsWith("image/")).toBe(true);
    expect(image?.filename.startsWith("os.")).toBe(true);
  });
});

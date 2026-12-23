/* The System Insights chart — R10.10's per-group plot, and the chart R5.6's
 * toolbar has been waiting for a surface to hang on, and R5.7's compare chart.
 *
 * ── which form, and why ───────────────────────────────────────────────────
 *
 * The data is change-over-time: one minute per point, one family per fetch
 * (`GET /api/v1/insights/system/{metric}`), and up to five instances plotted at
 * once. The dataviz skill's form heuristic routes change-over-time to a line,
 * and the skill's marks rules fix the rest: 2px lines with round joins and
 * caps, end markers of r=4 carrying a 2px surface ring, hairline solid
 * gridlines one step off the surface. One axis, never two — every family the
 * route serves is measured on its own scale and the page plots one family per
 * chart, so the y axis carries one measure and R5.6's drag-to-zoom narrows the
 * window the chart is asked for (`range=custom`, the same vocabulary the
 * query-series route speaks — `internal/api/series.go:166`'s `parseRange`).
 *
 * The x domain is the window the page holds (`web/src/pages/SystemInsights.tsx`'s
 * `window_`), not the points' own extent: a chart that autoscales to whatever
 * minutes arrived cannot answer "what was this instance doing during the hour
 * I zoomed to", and zoom is the requirement. Points outside the window are
 * dropped before plotting.
 *
 * ── the lines, and who draws them ─────────────────────────────────────────
 *
 * A line is `{key, label, slot, points}` and the page builds the set. Two
 * shapes reach it: a DB group's rows one line per instance (R5.7's compare
 * view — the chart *is* the comparison, and the selector above it picks the
 * instances), and the `os` section's rows grouped by family, one line per
 * family, each summed across the selected instances per timestamp. The chart
 * knows neither rule; it draws the lines it is handed.
 *
 * ── colour ─────────────────────────────────────────────────────────────────
 *
 * Up to five series, so the categorical set is slots 1–5 of the token palette,
 * assigned in fixed order by the line's *entity* and never by its rank: an
 * os-family line takes the slot its family holds in `OS_SECTION_FAMILIES`, an
 * instance line takes the slot its pod holds in the page's compare-option
 * order. A filter that changes the series count must not repaint the survivors
 * — the skill's non-negotiable — and a slot bound to the entity is what makes
 * that hold. The five light steps (`#2a78d6,#eb6834,#1baf7a,#eda100,#e87ba4`)
 * are the set `make palette-check` validates in categorical mode against the
 * light surface and the dark steps swap under the same order; the inline style
 * every mark carries is `var(--series-N, <light step>)`, so the live chart
 * follows the theme and the serialized one — the PNG export draws the markup
 * into a canvas with no custom properties defined — falls back to the light
 * step, the same transcription rule `QueryLoadChart.tsx:319`'s `HUE_LIGHT`
 * table states for the six hues it draws.
 *
 * R10.23's greyscale clause and this chart's own set: the five steps sit at
 * five distinct lightnesses (the validator's lightness band does the
 * measuring), so the set survives a chroma-free print, and identity never
 * rides colour alone — the legend below names every line and the end labels
 * repeat the names at the marks.
 *
 * ── R10.19 for this chart type ────────────────────────────────────────────
 *
 * R10.19 states the contract per chart type; the four clauses, as shipped:
 *
 *   - **hover**: a crosshair that snaps to the nearest data time and one
 *     tooltip listing every visible line's value at that time — the
 *     interaction.md readout, values leading and labels following. The hit
 *     targets are full-height rects, wider than the 2px line, because a 2px
 *     stroke is not a hit target a pointer can find.
 *   - **legend**: always present for two or more lines — click a swatch to
 *     hide or restore that line (`aria-pressed` carries the state); no legend
 *     box for a single line, because the card title already names the series.
 *   - **click-through**: none, by the requirement's own scope. This chart has
 *     no drill target — R10.9's page drills, R10.10's does not — and the
 *     window the crosshair reads is changed by the toolbar's zoom, not by a
 *     click on the plot.
 *   - **crosshair**: yes — the chart is multi-series whenever the compare
 *     selector holds more than one instance, and the crosshair is the reading
 *     a single x gives across all of them.
 *
 * ── the table twin ─────────────────────────────────────────────────────────
 *
 * R10.23's non-colour clause asks of every chart a twin, and this one's is the
 * small `table.data` under the frame: one row per line, its label and its
 * latest reading — the numbers the tooltip carries, reachable without hovering.
 */

import { useMemo, useState, type ReactElement } from "react";
import { scaleLinear } from "d3-scale";

import type { SystemSeriesPoint } from "../api/types";
import { formatNumber, formatTimestamp } from "../lib/format";
import { axisTimeLabel } from "./Sparkline";
import type { TimeWindow } from "./ChartToolbar";

/** One line the chart draws. The page builds the set; see the header. */
export interface SystemMetricLine {
  /** Stable identity: the pod name or the family key. The React key and the
   *  legend's handle on the line. */
  key: string;
  /** The rendered name — the pod, or the family's label. */
  label: string;
  /** 0–4: the categorical slot, bound to the entity. `--series-(slot+1)`. */
  slot: number;
  /** The readings, oldest first. An empty array is a line the chart drops. */
  points: readonly SystemSeriesPoint[];
}

export interface SystemMetricChartProps {
  lines: readonly SystemMetricLine[];
  /** The x domain, epoch seconds — the page's window. */
  window: TimeWindow;
  width?: number;
  /** Plot height in CSS px, excluding the x-label row. */
  height?: number;
  /** Formats a reading for the y labels, the tooltip and the twin. Defaults to
   *  `formatMetric`, which keeps one decimal and compacts what rounds to a
   *  whole number through `formatNumber`. */
  formatValue?: (v: number) => string;
  /** The accessible name: the group's label, named by the card above. */
  label: string;
  /** R10.13's sentence for the frame when no line has a reading in the window. */
  emptyNote: string;
}

/** The five light steps — `--series-1` … `--series-5` (`web/src/styles/tokens.css:39-43`),
 *  transcribed. The export fallback, exactly as `HUE_LIGHT` is for
 *  `QueryLoadChart`; the live marks read the tokens and follow the theme. */
export const SERIES_HUES_LIGHT: readonly string[] = [
  "#2a78d6",
  "#eb6834",
  "#1baf7a",
  "#eda100",
  "#e87ba4",
];

const Y_GUTTER = 44;
const X_AXIS_ROW = 18;
const MARK_R = 4;
/** The most hit rects the hover layer draws; the times between them are still
 *  reachable — a rect spans the gap to the next — but a 30-day window is not
 *  forty-three thousand tab stops. */
const MAX_HITS = 61;

const n = (v: number): number => Math.round(v * 100) / 100;

/** The default reading format: one decimal's worth of precision, because a
 *  percentage that rounds to `41` cannot show the reader the difference
 *  between two instances at 41.3 and 40.2 — the whole compare chart is that
 *  difference. A value that rounds to a whole number hands over to
 *  `formatNumber`, which compacts the large readings (network bytes) the way
 *  every other number on the page is compacted. */
function formatMetric(v: number): string {
  const r = Math.round(v * 10) / 10;
  return Number.isInteger(r) ? formatNumber(r) : String(r);
}

/** A reading as epoch seconds, or null when it does not parse. */
function epochOf(p: SystemSeriesPoint): number | null {
  const ms = Date.parse(p.timestamp);
  return Number.isFinite(ms) ? Math.floor(ms / 1000) : null;
}

/** The chart's plot geometry, exported and pure for the reason `linePath` in
 *  `Sparkline.tsx` is: the coordinate mapping is what a wrong scale shows up
 *  as, and it is assertable without a DOM. */
export interface SystemMetricGeom {
  x: (epochSeconds: number) => number;
  y: (value: number) => number;
  domain: [number, number];
  plotW: number;
  plotH: number;
}

export function systemMetricGeom(
  lines: readonly SystemMetricLine[],
  window: TimeWindow,
  width: number,
  height: number,
): SystemMetricGeom {
  let lo = Infinity;
  let hi = -Infinity;
  for (const line of lines) {
    for (const p of line.points) {
      const t = epochOf(p);
      if (t === null) continue;
      if (t < window.start || t > window.end) continue;
      if (p.value < lo) lo = p.value;
      if (p.value > hi) hi = p.value;
    }
  }
  // The flat-domain widening `Sparkline.tsx:166` states: min === max opens to
  // [v, v+1] or every point pins to the ceiling and the axis lies.
  const [dLo, dHi] = lo === hi ? [lo, lo + 1] : [lo, hi];
  return {
    x: scaleLinear().domain([window.start, window.end]).range([0, width]),
    y: scaleLinear().domain([dLo, dHi]).range([height, 0]),
    domain: [dLo, dHi],
    plotW: width,
    plotH: height,
  };
}

/** One line's `<path>` `d`, in-window points only. A line with fewer than two
 *  in-window points draws no path — one point is a dot, and the end marker
 *  below already draws it. */
function linePath(
  line: SystemMetricLine,
  geom: SystemMetricGeom,
  window: TimeWindow,
): string {
  const pts: [number, number][] = [];
  for (const p of line.points) {
    const t = epochOf(p);
    if (t === null || t < window.start || t > window.end) continue;
    pts.push([geom.x(t), geom.y(p.value)]);
  }
  if (pts.length < 2) return "";
  return pts.map(([px, py], i) => `${i === 0 ? "M" : "L"}${n(px)},${n(py)}`).join(" ");
}

/** The marker end of one line: its last in-window reading, or null. */
function endOf(line: SystemMetricLine): { x: number; y: number } | null {
  let last: [number, number] | null = null;
  for (const p of line.points) {
    const t = epochOf(p);
    if (t === null) continue;
    if (last !== null && t <= last[0]) continue; // keep the newest parseable
    last = [t, p.value];
  }
  if (last === null) return null;
  return { x: last[0], y: last[1] };
}

const hueOf = (slot: number): string =>
  `var(--series-${Math.min(Math.max(slot, 0), 4) + 1}, ${SERIES_HUES_LIGHT[Math.min(Math.max(slot, 0), 4)] ?? SERIES_HUES_LIGHT[0]})`;

/** The chart. A card's plot surface: the page mounts it inside R5.6's
 *  `ChartToolbar`, which renders the head, the control row and the frame — so
 *  this component is a `<div className="chart-frame">`-bearing block with the
 *  legend above the plot and the twin below it. */
export function SystemMetricChart({
  lines,
  window: window_,
  width = 720,
  height = 200,
  formatValue = formatMetric,
  label,
  emptyNote,
}: SystemMetricChartProps): ReactElement {
  const [hidden, setHidden] = useState<ReadonlySet<string>>(new Set());

  // The plotable set: lines with at least one in-window reading. Empty lines
  // are dropped before the geometry sees them — a line the chart cannot draw
  // is not a line the legend should hide.
  const plotable = useMemo(
    () =>
      lines.filter((l) =>
        l.points.some((p) => {
          const t = epochOf(p);
          return t !== null && t >= window_.start && t <= window_.end;
        }),
      ),
    [lines, window_.start, window_.end],
  );

  const geom = useMemo(
    () => systemMetricGeom(plotable, window_, width, height),
    [plotable, window_, width, height],
  );

  // The crosshair's snap grid: the union of every plotable line's in-window
  // times, sorted. The tooltip reads this grid, not the pointer's own x.
  const times = useMemo(() => {
    const set = new Set<number>();
    for (const l of plotable) {
      for (const p of l.points) {
        const t = epochOf(p);
        if (t !== null && t >= window_.start && t <= window_.end) set.add(t);
      }
    }
    return [...set].sort((a, b) => a - b);
  }, [plotable, window_.start, window_.end]);

  const [hoverIdx, setHoverIdx] = useState<number | null>(null);

  if (plotable.length === 0) {
    return (
      <div className="chart-frame smc" data-testid="system-metric-chart">
        <p className="chart-empty">{emptyNote}</p>
      </div>
    );
  }

  const visible = plotable.filter((l) => !hidden.has(l.key));
  const [lo, hi] = geom.domain;

  // The hit rects: at most MAX_HITS evenly spaced indices into the union grid.
  const hitIdx: number[] = [];
  if (times.length > 0) {
    const count = Math.min(MAX_HITS, times.length);
    const step = (times.length - 1) / Math.max(count - 1, 1);
    for (let i = 0; i < count; i += 1) hitIdx.push(Math.round(i * step));
  }

  // End labels, greedily thinned: sorted by their y, a label that lands within
  // 12px of the last kept one is dropped and the legend carries it — the
  // marks-and-anatomy rule against stacking labels that have detached from
  // their lines.
  const endLabels: { key: string; label: string; x: number; y: number }[] = [];
  let lastLabelY = -Infinity;
  const ordered = [...plotable].sort((a, b) => {
    const ea = endOf(a);
    const eb = endOf(b);
    return (eb === null ? -Infinity : geom.y(eb.y)) - (ea === null ? -Infinity : geom.y(ea.y));
  });
  for (const l of ordered) {
    const e = endOf(l);
    if (e === null) continue;
    const yPx = geom.y(e.y);
    if (Math.abs(yPx - lastLabelY) < 12) continue;
    lastLabelY = yPx;
    endLabels.push({ key: l.key, label: l.label, x: geom.x(e.x), y: yPx });
  }

  const hoverTime = hoverIdx === null ? null : times[hoverIdx] ?? null;
  const totalH = height + X_AXIS_ROW;

  // The latest reading per line, for the twin.
  const latest = (line: SystemMetricLine): SystemSeriesPoint | null => {
    let out: SystemSeriesPoint | null = null;
    for (const p of line.points) {
      const t = epochOf(p);
      if (t === null) continue;
      if (out !== null) {
        const prev = epochOf(out);
        if (prev !== null && t <= prev) continue;
      }
      out = p;
    }
    return out;
  };

  return (
    <div className="chart-frame smc" data-testid="system-metric-chart">
      {plotable.length >= 2 && (
        <div className="smc-legend" role="group" aria-label={`${label} lines`}>
          {plotable.map((l) => {
            const on = !hidden.has(l.key);
            return (
              <button
                key={l.key}
                type="button"
                className="smc-legend-item"
                aria-pressed={on ? undefined : "true"}
                title={on ? `Hide ${l.label}` : `Show ${l.label}`}
                onClick={() =>
                  setHidden((prev) => {
                    const next = new Set(prev);
                    if (next.has(l.key)) next.delete(l.key);
                    else next.add(l.key);
                    return next;
                  })
                }
              >
                <span
                  className="smc-swatch"
                  aria-hidden
                  style={{ background: hueOf(l.slot) }}
                />
                {l.label}
              </button>
            );
          })}
        </div>
      )}

      <svg
        className="smc-svg"
        viewBox={`0 0 ${width} ${totalH}`}
        width="100%"
        height={totalH}
        role="img"
        aria-label={label}
        data-plot={visible.length > 0 ? "ready" : "all-hidden"}
      >
        {/* The plot group carries the y gutter as a transform, the Sparkline
            convention, so the grid and the lines share one origin. */}
        <g transform={`translate(${Y_GUTTER} 0)`}>
          {[lo, lo + (hi - lo) * 0.25, lo + (hi - lo) * 0.5, lo + (hi - lo) * 0.75, hi].map(
            (v) => (
              <line
                key={`grid-${n(v)}`}
                className={v === lo ? "smc-baseline" : "smc-grid"}
                x1={0}
                x2={geom.plotW}
                y1={n(geom.y(v))}
                y2={n(geom.y(v))}
                style={{
                  stroke:
                    v === lo ? "var(--baseline, #c3c2b7)" : "var(--gridline, #e1e0d9)",
                  strokeWidth: 1,
                }}
              />
            ),
          )}

          {visible.map((l) => {
            const d = linePath(l, geom, window_);
            const e = endOf(l);
            const hue = hueOf(l.slot);
            return (
              <g key={l.key} data-line={l.key}>
                {d !== "" && (
                  <path
                    className="smc-line"
                    d={d}
                    style={{
                      stroke: hue,
                      strokeWidth: 2,
                      strokeLinejoin: "round",
                      strokeLinecap: "round",
                      fill: "none",
                    }}
                  />
                )}
                {e !== null && (
                  <circle
                    className="smc-marker"
                    cx={n(geom.x(e.x))}
                    cy={n(geom.y(e.y))}
                    r={MARK_R}
                    style={{
                      fill: "var(--surface-1, #fcfcfb)",
                      stroke: hue,
                      strokeWidth: 2,
                    }}
                  />
                )}
              </g>
            );
          })}

          {/* The end labels — text tokens, never the line's own colour. */}
          {visible.map((l) => {
            const hit = endLabels.find((e) => e.key === l.key);
            if (hit === undefined) return null;
            return (
              <text
                key={`end-${l.key}`}
                className="smc-end-label"
                x={n(Math.min(hit.x + 7, geom.plotW - 4))}
                y={n(hit.y + 4)}
                textAnchor={hit.x + 7 > geom.plotW - 60 ? "end" : "start"}
                style={{ fill: "var(--text-secondary, #52514e)", fontSize: 11 }}
              >
                {hit.label}
              </text>
            );
          })}

          {/* The hover layer: full-height rects, wider than the mark. */}
          {times.length > 0 &&
            hitIdx.map((idx) => {
              const t = times[idx] ?? 0;
              const prev = times[Math.max(idx - 1, 0)] ?? t;
              const next = times[Math.min(idx + 1, times.length - 1)] ?? t;
              const left = geom.x(Math.max(t, prev - (next - t) / 2));
              const right = geom.x(Math.min(t, prev + (next - t) / 2));
              return (
                <rect
                  key={`hit-${idx}`}
                  className="smc-hit"
                  x={n(left)}
                  y={0}
                  width={n(Math.max(right - left, 1))}
                  height={height}
                  fill="transparent"
                  onMouseEnter={() => setHoverIdx(idx)}
                  onMouseLeave={() => setHoverIdx((h) => (h === idx ? null : h))}
                />
              );
            })}

          {hoverTime !== null && (
            <line
              className="smc-crosshair"
              x1={n(geom.x(hoverTime))}
              x2={n(geom.x(hoverTime))}
              y1={0}
              y2={height}
              style={{ stroke: "var(--text-muted, #898781)", strokeWidth: 1 }}
            />
          )}
        </g>

        {/* The y labels, the Sparkline gutter convention. */}
        {[lo, (lo + hi) / 2, hi].map((v) => (
          <text
            key={`y-${n(v)}`}
            className="smc-y-label"
            x={Y_GUTTER - 6}
            y={n(Math.min(Math.max(geom.y(v) + 3, 8), totalH - 4))}
            textAnchor="end"
            style={{ fill: "var(--text-muted, #898781)", fontSize: 10 }}
          >
            {formatValue(v)}
          </text>
        ))}

        {/* The x labels: the union grid's own first, middle and last, in the
            short clock form `axisTimeLabel` exists for. */}
        {times.length > 0 &&
          [0, Math.floor((times.length - 1) / 2), times.length - 1].map((idx) => {
            const t = times[idx] ?? 0;
            return (
              <text
                key={`x-${idx}`}
                className="smc-x-label"
                x={n(Y_GUTTER + geom.x(t))}
                y={height + X_AXIS_ROW - 3}
                textAnchor={
                  idx === 0 ? "start" : idx === times.length - 1 ? "end" : "middle"
                }
                style={{ fill: "var(--text-muted, #898781)", fontSize: 10 }}
              >
                {axisTimeLabel(new Date(t * 1000).toISOString())}
              </text>
            );
          })}
      </svg>

      {hoverTime !== null && (
        <div
          className="viz-tooltip"
          role="tooltip"
          data-testid="smc-tooltip"
          style={{
            left: `${((Y_GUTTER + geom.x(hoverTime)) / width) * 100}%`,
            top: `${8}px`,
          }}
        >
          <div className="tt-label">{formatTimestamp(new Date(hoverTime * 1000).toISOString())}</div>
          {visible.map((l) => {
            const p = l.points.find((q) => {
              const t = epochOf(q);
              return t === hoverTime;
            });
            if (p === undefined) return null;
            return (
              <div key={l.key} className="smc-tt-row">
                <span className="smc-swatch" aria-hidden style={{ background: hueOf(l.slot) }} />
                <span className="tt-value">{formatValue(p.value)}</span>
                <span className="tt-label">{l.label}</span>
              </div>
            );
          })}
        </div>
      )}

      {/* R10.23's twin: the readings without the hovering. */}
      <div className="table-wrap">
        <table className="data smc-twin">
          <caption className="sr-only">{`${label}, latest reading per line, as a table`}</caption>
          <thead>
            <tr>
              <th scope="col">Series</th>
              <th scope="col" className="num">
                Latest
              </th>
            </tr>
          </thead>
          <tbody>
            {plotable.map((l) => {
              const p = latest(l);
              return (
                <tr key={l.key} data-twin-line={l.key}>
                  <td>
                    <span
                      className="smc-swatch"
                      aria-hidden
                      style={{ background: hueOf(l.slot) }}
                    />{" "}
                    {l.label}
                  </td>
                  <td className="num">
                    {p === null ? "—" : formatValue(p.value)}
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>
    </div>
  );
}

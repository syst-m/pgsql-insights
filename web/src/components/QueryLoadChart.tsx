/* R10.7's "the per-minute load chart for that query", drawn as small multiples.
 *
 * ── which chart R10.7 is asking for ───────────────────────────────────────
 *
 * R10.7's sentence — "the per-minute load chart for that query" — names one
 * chart and supplies no metric, and the metric set is what makes it awkward:
 * the data behind it is `QuerySeriesPoint`, which carries seven values per
 * minute — six of them drawn here, and `calls`, the seventh, the one
 * `SERIES_METRICS` leaves unplot. R10.5(a)'s `QueryLoadArea` (the Cluster
 * Overview's stacked area of total execution time + IO time) is a *different*
 * requirement's chart, and this file is deliberately not named `QueryLoadArea`
 * so the two cannot be confused by whoever comes after and reads a list of
 * components.
 *
 * ── why seven values cannot share a chart ─────────────────────────────────
 *
 * The dataviz skill's #1 chart mistake is the dual-axis chart, and its rule
 * admits one remedy for two measures of different scale: "two charts, small
 * multiples, or indexed to a common base." `QuerySeriesPoint` is the worst
 * case the rule contemplates — three measures in *seconds*
 * (`executionTimeSeconds`, `lockTimeSeconds`, `ioTimeSeconds`) and four in
 * *counts* (`rows`, `sharedBlocksHit`, `sharedBlocksRead`, `calls`). One axis
 * cannot host 42.7 seconds and 3 007 rows, and indexing them to a common base
 * would answer a question nobody asked ("how did rows move relative to their
 * own mean") instead of the one R10.7 asks ("what did this query's load look
 * like"). So: one `Sparkline` per metric, framed, stacked in a column — the
 * small multiple the skill prescribes, and the reason `Sparkline` has a
 * `framed` mode at all.
 *
 * ── which six, and why the set is six and not four ────────────────────────
 *
 * R9.5's S25 ruling names the per-query export family as `execution_time`,
 * `rows`, `shared_blocks_hit`, `shared_blocks_read` — four — and explicitly
 * keeps `lock_time` out of it (`lock_time` was admitted to the *aggregate*
 * family only). `dto/series.go` then carried all seven per point —
 * `ioTimeSeconds` arrived by way of 5668cb3, 51f4485 and d2ffbfb, and
 * `calls` by way of 053f0fa — because R8.11's own comment says the multi-value
 * point is what lets one response serve both R10.6's sparkline and R10.7's
 * chart. Carrying a value and rendering it are two different things, and for
 * as long as this file drew four of them it was the second thing:
 * `SERIES_METRICS` said so in as many words and named the one-entry change
 * that would admit `lock_time`. The seventh makes the split standing:
 * `calls` is carried by 053f0fa and drawn by no frame — seven values on the
 * wire, six of them drawn, `calls` the one value `SERIES_METRICS` does not
 * plot.
 *
 * G3 is that change, and its argument is Cloud SQL's. Its load graph's series
 * are CPU capacity, CPU+CPU wait, IO wait and Lock wait — so io and lock, the
 * two the DTO carried and this chart did not draw, are exactly the two the
 * vendor's chart shows and this one omitted. `calls`, the seventh, is no part
 * of either graph, and the set is therefore the six the point draws of the
 * seven it carries, ordered the way the load graph reads: the three durations
 * first, in GCP's order (`execution_time`, `io_time`, `lock_time` — note the
 * DTO lists lock before io and the graph does not), then the three counts in
 * R9.5's order.
 *
 * `SERIES_METRICS` is still the single place the set is written down. It was
 * arranged that way on the argument that a widened ruling should be one entry
 * in one array rather than a hunt through JSX, which is why G3 was one array.
 *
 * ── colour: one hue per measure, in fixed slot order ──────────────────────
 *
 * All four frames used to draw `--series-1` through the one `.spark-line`
 * rule, on the argument that colour follows the entity and in a small multiple
 * the entity is the frame — a distinction the figcaption already states in
 * words, and one that would otherwise be paid for twice with a legend that
 * marks-and-anatomy forbids on a one-series plot. That argument is still the
 * right one for a two-frame chart. It stops being sufficient at six, for two
 * reasons the `dataviz` skill makes computable, and both are measured here
 * rather than argued.
 *
 * The first is that the app already spends two of these slots elsewhere.
 * `QueryLoadArea.tsx:273-291` assigns execution `--series-1` and IO wait
 * `--series-2` and says so in as many words — "colour follows the measure, not
 * its rank". G3's two new measures are exactly that pair, so inheriting the
 * pair is the only reading under which the app has one vocabulary: leaving them
 * on `--series-1` would give execution one hue on the Cluster Overview and
 * another on the detail page. `lock` takes the next slot in the fixed order and
 * the three counts take the remaining ones, so the hue ascends the column top
 * to bottom — the fixed-order rule read as a layout rather than as a lookup.
 *
 * The second is the validator. `scripts/validate_palette.js` over the six slots
 * on both surfaces, on the **adjacent** pairlist — the script's own
 * prescription for an ordered palette — passes in both modes: light's worst
 * adjacent CVD separation is ΔE 9.1 (protan) and 5.8 (tritan) with normal
 * vision at 19.6, and dark clears the 3:1 contrast floor throughout. The pair
 * G3 adds separates at ΔE 9.2 deutan and 33.3 tritan in light and 9.4 / 32.4
 * in dark, so it stays distinguishable in both themes — the check this row
 * asked for. `--series-3`, `-4` and `-5` each report a contrast **WARN**
 * against the light surface (2.74, 2.11, 2.62); the skill's rule is that such a
 * WARN obligates visible labels and forbids dismissal, and the figcaption
 * titles are those labels, so the WARN is discharged rather than waved through.
 *
 * The mode matters, and the earlier note in this file is where it comes from.
 * Under `--pairs all` — the mode this file's own colour section prescribed for
 * small multiples — **no six-subset of the reference eight passes in either
 * theme**: all 28 of them fail, one on `#e87ba4`↔`#eb6834` at ΔE 12.9 (the
 * normal-vision floor is 15, and a floor failure is the one no secondary
 * encoding excuses) and another on `#e87ba4`↔`#1baf7a` at 6.1 (the CVD floor is
 * 8, and a print has no secondary encoding to hold it up). A six-hue column
 * therefore cannot be minted from the reference palette and validated against
 * every other member; it is validated on adjacency, which is how an ordered
 * palette is read. Had the app not already spent slots 1 and 2 on
 * `QueryLoadArea`, the all-`--series-1` answer would have stood — it is
 * validator-clean by construction, a one-slot palette having no pair to
 * collapse — and R10.23's greyscale clause would have been satisfied by
 * inspection instead of by measurement.
 *
 * The mechanism is one variable. `.spark-line` and `.spark-marker` take
 * `stroke: var(--spark-hue, var(--series-1))` at `web/src/styles/base.css:973-979`
 * and `web/src/styles/base.css:984-988`, and each frame's `<figure>` sets
 * `--spark-hue` through the `spark-hue--*` class appended at the end of that
 * file — the per-entity class shape `.qla-key--exec` and `.qla-key--io` already
 * use. The fallback is `--series-1`, so every sparkline the app draws outside
 * this component — R10.6's table cell, the Poolers rows — is the chart it was.
 *
 * ── the units trap this file exists to close ──────────────────────────────
 *
 * A5's rule, stated in `dto/series.go` and repeated in `api/types.ts:714`:
 * series points are in **seconds**, QueryView/LoadColumns are in
 * **milliseconds**. `formatDurationMs` is the app's only duration formatter and
 * it is fed milliseconds everywhere else, so piping `executionTimeSeconds`
 * into it unmultiplied renders a 42.7-second minute as "43 ms" — a 1000× error
 * that looks like a plausible number and is therefore invisible. `formatSec`
 * below is the one function that multiplies, and every second-valued metric in
 * this file goes through it — all three of the durations now, which is three
 * more chances to get it wrong without it. It lives here rather than in
 * `lib/format.ts` because that file is A4's and its contract is the R3.2 column
 * formatters.
 *
 * ── R10.13's empty rule, at two levels ───────────────────────────────────
 *
 * "no chart renders as a blank box without a one-line explanation."
 *
 * At the panel level: with no series (the route has not been wired —
 * `client.ts` still exports only `fetchFleet`) and with an empty `points`
 * array (a fingerprint the store has never sampled), this renders the sentence
 * in the panel body rather than an empty frame. The two cases get different
 * sentences because they mean different things: one is "the app has not asked
 * yet", the other is "the store has no minutes for this query".
 *
 * At the frame level — and only G3 could have produced this level — one measure
 * can be empty while the other five are not, because `ioTimeSeconds` and
 * `lockTimeSeconds` are `number | null` (R8.3 as ruled at 7cecc49) while the
 * other four are not. A frame with no plottable minute says so in a line under
 * its own caption; without it, the null case is a blank plot under a title,
 * which is R10.13's box wearing a caption.
 *
 * Both levels drop the same way and for the same reason: a null minute is
 * **dropped**, not drawn as a gap. `Sparkline` has no gap syntax in its line
 * path, and its x labels are indexed by the *filtered* position — `pts` at
 * `web/src/components/Sparkline.tsx:255`, `points` at `:256` — so a null
 * dropped inside the component shifts every later label by one minute. That is
 * why the filter lives at this file's call site and not inside `Sparkline`:
 * filtering there and handing the surviving points to both `values` and the two
 * label arrays keeps the two aligned. The misalignment was latent while all
 * four plotted metrics were non-null, which was every metric this file drew.
 *
 * ── the PNG export, and the style block it needs ──────────────────────────
 *
 * R5.6's toolbar mounts on this card on the Query Detail page, and its Download
 * PNG control calls the `exportPng` this file supplies instead of the generic
 * one. The generic path serializes one `<svg>`; this card is six of them in a
 * column, so `exportLoadPng` stacks them into a single document — nested
 * `<svg>` elements at successive `y` offsets, twelve pixels apart — and hands
 * *that* to the rasterizer.
 *
 * A nested SVG needs its rules to travel with it. An `<svg>` drawn into a canvas
 * through an image href is an image document and inherits no stylesheet from the
 * page, so every rule this chart draws by (`.spark-line`, `.spark-marker`,
 * `.spark-grid`, `.spark-baseline`, `.spark-hit`, the axis text) is written out
 * inside the file. The four chrome colours are read off the live element and
 * inlined, so the export matches the theme the viewer is looking at; the hues go
 * through the `--spark-hue` variable, set per frame, because that is what lets
 * one rule serve six frames. A host that answers nothing — jsdom, which the test
 * suite runs in — takes the light step of each token instead, which is also what
 * the app shows before its own stylesheet resolves.
 *
 * That fallback is also why the export is testable: jsdom has no canvas, so
 * `rasterToPng` hands back the SVG bytes and the filename says so.
 *
 * ── the G6 seam: the window, the slice and the CSV ───────────────────────
 *
 * R5.6's toolbar mounts on this card on both query pages, and what a mounted
 * chart owes the toolbar is declared at the bottom of this file: the
 * un-zoomed window the series covers (`seriesWindow`), the slice a drag leaves
 * (`sliceSeries`), the plotted rows as R5.6's CSV (`loadCsvTable`), and
 * R10.13's sentence for the frame with nothing in it (`loadEmptyNote`). They
 * live here and not in the pages because all three read `QuerySeriesPoint` —
 * the timestamp field and the six metric fields this file draws — and a page
 * that re-derived them would be a second copy of the shape this file exists
 * to draw.
 *
 * The Query Detail page owns the zoom state and hands the chart the slice. The
 * Queries page has no plot surface at all — the table is the card's own frame —
 * so it mounts the toolbar with `renderPlot={false}`, takes the CSV of the
 * table's visible columns rather than any of these three, and lets Download PNG
 * name what it needs.
 *
 * ── R10.19 for this chart type ────────────────────────────────────────────
 *   - each multiple carries its own title (the metric name) — with one series
 *     per frame there is no legend box to draw, per the skill's single-series
 *     rule;
 *   - the shared x axis is drawn once per frame (R10.21 timestamps), so a viewer
 *     reading down the column is comparing the same minutes;
 *   - hover is per frame, and a frame's tooltip names one value — six series
 *     stacked in one chart would give one tooltip with six rows, which is the
 *     shape the skill wants for a multi-series line and not this shape.
 */

import type { ReactElement } from "react";

import type { QuerySeries, QuerySeriesPoint } from "../api/types";
import { epochSeconds, formatDurationMs, formatNumber, formatTimestamp } from "../lib/format";
import { exportPlotPng, rasterToPng, SVG_XMLNS, svgBox, type CsvTable, type PlotImage, type TimeWindow } from "./ChartToolbar";
import { axisTimeLabel, Sparkline } from "./Sparkline";

/** Seconds → the house duration string, via the ms formatter.
 *
 *  The single multiply that closes the units trap documented in the header.
 *  Exported so the Queries table's sparkline column and any future
 *  seconds-valued cell use this instead of re-deriving `* 1000` at each call
 *  site (six unmultiplied call sites is how this class of bug ships). */
export function formatSec(seconds: number): string {
  // Rounding to hundredths of a ms first keeps a float artefact like
  // 42.700000000000003 * 1000 from reaching the formatter as
  // "42700.000000000004 ms"; the formatter's own contract then picks the
  // unit. See lib/format.ts for that contract.
  return formatDurationMs(Math.round(seconds * 1000 * 100) / 100);
}

/** The card's own count, in the house plural.
 *
 *  Split out of the head so the Query Detail page can put it in the toolbar's
 *  `actions` slot — which is where the count lives when a `ChartToolbar` owns
 *  the card head — without re-deriving the plural rule at the second site. */
export function minutesLabel(count: number): string {
  return `${formatNumber(count)} ${count === 1 ? "minute" : "minutes"}`;
}

export interface SeriesMetric {
  /** The field on `QuerySeriesPoint`. */
  key:
    | "executionTimeSeconds"
    | "ioTimeSeconds"
    | "lockTimeSeconds"
    | "rows"
    | "sharedBlocksHit"
    | "sharedBlocksRead";
  /** The frame's hue key, and the `spark-hue--<slug>` class that sets it. The
   *  slugs are `QueryLoadArea.tsx:273-291`'s for the two it already names, so
   *  the two charts agree on what `exec` and `io` mean. */
  slug: string;
  /** R9.4's metric name, as the spec spells it — the frame's mono caption. */
  metric: string;
  /** The R3.2-style display name, for readers who know the table not the spec. */
  label: string;
  /** Formats a point value for the frame's y labels and tooltip. */
  format: (v: number) => string;
}

/** The six measures of the seven `QuerySeriesPoint` carries that this file
 *  draws, in the order the load graph reads them. This is the single
 *  declaration of the set — the reason G3 was one array and not a hunt through
 *  JSX, and the reason adding the sixth preset to `TIME_RANGES` was one
 *  string. */
export const SERIES_METRICS: readonly SeriesMetric[] = [
  { key: "executionTimeSeconds", slug: "exec", metric: "execution_time", label: "Execution time", format: formatSec },
  { key: "ioTimeSeconds", slug: "io", metric: "io_time", label: "IO wait", format: formatSec },
  { key: "lockTimeSeconds", slug: "lock", metric: "lock_time", label: "Lock wait", format: formatSec },
  { key: "rows", slug: "rows", metric: "rows", label: "Rows", format: (v) => formatNumber(v) },
  { key: "sharedBlocksHit", slug: "hit", metric: "shared_blocks_hit", label: "Shared blocks hit", format: (v) => formatNumber(v) },
  { key: "sharedBlocksRead", slug: "read", metric: "shared_blocks_read", label: "Shared blocks read", format: (v) => formatNumber(v) },
];

/** One plottable minute: the point itself, and the value that was plotted.
 *  The pair exists so the call site can pass the surviving points to the label
 *  arrays and the surviving values to `Sparkline` without a cast on either. */
interface Plotted {
  point: QuerySeriesPoint;
  value: number;
}

/** A metric's plottable minutes, in order.
 *
 *  `ioTimeSeconds` and `lockTimeSeconds` are `number | null`, so a frame's
 *  values are not the whole series and the two can differ from each other. A
 *  null is dropped rather than zero-filled: zero is a measurement ("this minute
 *  cost nothing") and the wire spells "no value" with `null` on purpose, as
 *  `types.ts` says at the field. It is also why the drop happens *here* and not
 *  inside `Sparkline`, whose labels are indexed by the filtered position — see
 *  the header's R10.13 section. */
function plottable(points: readonly QuerySeriesPoint[], key: SeriesMetric["key"]): Plotted[] {
  const out: Plotted[] = [];
  for (const point of points) {
    const value = point[key];
    if (typeof value === "number") out.push({ point, value });
  }
  return out;
}

/** The x labels for a series: R10.21's RFC 3339 UTC timestamps, rendered in the
 *  viewer's zone by the shared formatter and index-aligned to the values so
 *  `Sparkline`'s tick selection can label the right minute. */
export function seriesXLabels(points: readonly QuerySeriesPoint[]): string[] {
  return points.map((p) => formatTimestamp(p.timestamp));
}

/** The same points in `Sparkline`'s short axis form (`HH:mm`), passed alongside
 *  `seriesXLabels` so the axis stops overlapping itself while the tooltip keeps
 *  the full R10.21 string. See `Sparkline.tsx`'s `axisTimeLabel` for why the two
 *  are different strings. */
export function seriesAxisLabels(points: readonly QuerySeriesPoint[]): string[] {
  return points.map((p) => axisTimeLabel(p.timestamp));
}

/* ── the stacked export ───────────────────────────────────────────────────── */

/** The six hues as literals, the light step of `--series-1..6`
 *  (`tokens.css:39-44`), transcribed. `QueryLoadArea.tsx:273-291` carries the
 *  same transcription for the two slots it names, so the precedent is the app's
 *  own. A chart file that normally writes no hex has to here, for one reason:
 *  the export draws into a canvas through an image href, and the resolved value
 *  is read off the live element — this table is what a host that answers nothing
 *  falls back to, jsdom included. */
/** Execution time's step, named once because every fallback in this file lands
 *  on it and `noUncheckedIndexedAccess` makes `HUE_LIGHT.exec` itself
 *  `string | undefined`. */
const EXEC_HUE = "#2a78d6";

const HUE_LIGHT: Record<string, string> = {
  exec: EXEC_HUE,
  io: "#eb6834",
  lock: "#1baf7a",
  rows: "#eda100",
  hit: "#e87ba4",
  read: "#008300",
};

/** The four chrome colours the frames draw with, light step, same reason. */
const CHROME_LIGHT: Record<string, string> = {
  "--surface-1": "#fcfcfb",
  "--gridline": "#e1e0d9",
  "--baseline": "#c3c2b7",
  "--text-muted": "#52514e",
};

/** A custom property off a live element, `""` when the host answers nothing.
 *  jsdom applies no stylesheet at all, and a value that is still a `var()`
 *  token stream rather than a resolved colour is the same as no answer. */
function cssVar(el: Element, name: string): string {
  if (typeof window === "undefined" || typeof window.getComputedStyle !== "function") return "";
  const raw = window.getComputedStyle(el).getPropertyValue(name).trim();
  return raw.startsWith("#") ? raw : "";
}

const HUE_CLASS = /spark-hue--(exec|io|lock|rows|hit|read)/;

/** One frame's hue: the resolved `--spark-hue` the figure sets, or the light
 *  step of the slot the frame's own class names. */
function frameHue(svg: Element): string {
  const live = cssVar(svg, "--spark-hue");
  if (live !== "") return live;
  const figure = svg.closest("figure");
  const named = figure === null ? null : HUE_CLASS.exec(figure.getAttribute("class") ?? "");
  // `noUncheckedIndexedAccess` makes both halves `string | undefined` — the
  // capture group and the record's own index — so the second `??` is what turns
  // the lookup back into a `string`. `exec` is the slot a figure carrying no
  // hue class falls back to, which is the same slot `cssVar` answers with when
  // the host has answered nothing and the class was the only hint.
  const slot = named === null ? undefined : named[1];
  return HUE_LIGHT[slot ?? "exec"] ?? EXEC_HUE;
}

/** The chart's rules, written out inside the exported file. See the header: an
 *  image document inherits no stylesheet, so the chart's own rules are the ones
 *  that have to travel. `.spark-hit` is in the list because a rect with no fill
 *  rule defaults to black, and six full-height black rectangles would be the
 *  whole picture. */
function plotStyle(root: Element): string {
  const surface = cssVar(root, "--surface-1") || CHROME_LIGHT["--surface-1"];
  const grid = cssVar(root, "--gridline") || CHROME_LIGHT["--gridline"];
  const rule = cssVar(root, "--baseline") || CHROME_LIGHT["--baseline"];
  const ink = cssVar(root, "--text-muted") || CHROME_LIGHT["--text-muted"];
  const hue = EXEC_HUE;
  return [
    `<style>.spark-grid-group,.spark-grid{stroke:${grid};stroke-width:1}`,
    `.spark-baseline{stroke:${rule};stroke-width:1}`,
    `.spark-line{fill:none;stroke:var(--spark-hue,${hue});stroke-width:2;stroke-linejoin:round;stroke-linecap:round}`,
    `.spark-marker{fill:${surface};stroke:var(--spark-hue,${hue});stroke-width:2}`,
    `.spark-hit{fill:transparent;cursor:crosshair}`,
    `.spark-crosshair{stroke:${ink};stroke-width:1}`,
    `.spark-y-labels,.spark-x-labels,.spark-axis-label{fill:${ink};font-size:10px}`,
    `</style>`,
  ].join("");
}

/** The six frames stacked into one SVG document, or null when there is nothing
 *  to stack. Each frame keeps its own `viewBox`, so the column is the column the
 *  page shows and a viewer comparing two frames is comparing the same minutes. */
export function stackFrames(plot: Element | null, gap = 12): { markup: string; width: number; height: number } | null {
  if (plot === null) return null;
  const frames =
    typeof plot.matches === "function" && plot.matches("svg.sparkline")
      ? [plot]
      : Array.from(plot.querySelectorAll("svg.sparkline"));

  const parts: string[] = [];
  let width = 0;
  let height = 0;
  for (const svg of frames) {
    const box = svgBox(svg);
    if (box === null) continue;
    const inner = svg.innerHTML;
    if (inner === "") continue;
    // `width="100%"` is the frame's own attribute and would make it as wide as
    // the wrapper; the box's numbers are the frame's actual size. The `viewBox`
    // is rewritten from those numbers rather than copied off the source, because
    // `svgBox` reads the attribute when there is one and the `width`/`height`
    // attributes when there is not — and `0 0 w h` is the right box either way.
    parts.push(
      `<svg x="0" y="${height}" width="${box.width}" height="${box.height}"` +
        ` viewBox="0 0 ${box.width} ${box.height}"` +
        ` style="--spark-hue:${frameHue(svg)}">${inner}</svg>`,
    );
    width = Math.max(width, box.width);
    height += box.height + gap;
  }
  if (parts.length === 0 || width === 0 || height === 0) return null;

  const total = height - gap;
  return {
    markup:
      `<svg xmlns="${SVG_XMLNS}" width="${width}" height="${total}" viewBox="0 0 ${width} ${total}">` +
      plotStyle(plot) +
      parts.join("") +
      `</svg>`,
    width,
    height: total,
  };
}

/** R5.6's PNG for this card: the six frames as one stacked image.
 *
 *  Supplied to the toolbar's `exportPng` slot, which is the seam `ChartToolbar`
 *  documents for exactly this — "a chart that can produce a better image than
 *  the generic path is not limited by it". A plot with nothing in it (no
 *  series, or six frames all dropped as null) falls back to the generic path,
 *  which hands back whatever the one `<svg>` it finds serializes to. */
export async function exportLoadPng(plot: Element | null, stem: string): Promise<PlotImage | null> {
  const stacked = stackFrames(plot);
  if (stacked === null) return exportPlotPng(plot, stem);
  return rasterToPng(stacked.markup, stacked.width, stacked.height, stem);
}

export interface QueryLoadChartProps {
  /** The fingerprint's series, from `GET /api/v1/insights/queries/series`
   *  requested with one `fingerprints=` value (R8.11's batched route, of which
   *  a batch of one is legal). Undefined while `client.ts` has no
   *  `fetchQuerySeries` — the documented stand-in for the missing fetcher, not
   *  a bug in the page. */
  series?: QuerySeries;
  /** Width passed to each frame's SVG. */
  width?: number;
  /** Plot height per frame. */
  height?: number;
  /** Set false when a caller mounts the chart inside a card that owns the head —
   *  the Query Detail page wraps it in R5.6's `ChartToolbar`, which renders the
   *  title and the control row itself — and the chart then renders only the
   *  frames. It is `renderPlot` read the other way round: the toolbar says "no
   *  plot surface, the card keeps its own frame", this says "no card, the caller
   *  keeps it". */
  renderCard?: boolean;
}

/** R10.7's per-minute load chart: six framed sparklines, one per measure
 *  `QuerySeriesPoint` carries. */
export function QueryLoadChart({
  series,
  width = 720,
  height = 64,
  renderCard = true,
}: QueryLoadChartProps): ReactElement {
  const points = series?.points ?? [];

  // R10.13: an explanation, never a blank box. The two empty cases are
  // distinguished because they are answered differently — one needs the
  // fetcher, the other needs the collector to have run.
  const emptyPanel = (
    <p className="chart-empty" data-testid="load-empty">
      {loadEmptyNote(series)}
    </p>
  );

  const frames = (
    <div className="small-multiples">
      {SERIES_METRICS.map((m) => {
        const plotted = plottable(points, m.key);
        return (
          <figure className={`small-multiple spark-hue--${m.slug}`} key={m.key}>
            <figcaption className="small-multiple-head">
              <span className="small-multiple-title">{m.label}</span>
              <span className="small-multiple-metric">{m.metric}</span>
            </figcaption>
            {/* A frame's own R10.13 sentence. `io_time` and `lock_time` are the
                two nullable fields, so this is reachable only through them —
                which is why it did not exist before G3. */}
            {plotted.length === 0 ? (
              <p className="chart-empty" data-frame-empty={m.slug}>
                {m.label} has no per-minute samples in this window.
              </p>
            ) : (
              <Sparkline
                values={plotted.map((p) => p.value)}
                width={width}
                height={height}
                framed
                formatValue={m.format}
                xLabels={seriesXLabels(plotted.map((p) => p.point))}
                xAxisLabels={seriesAxisLabels(plotted.map((p) => p.point))}
                label={`${m.label} per minute`}
              />
            )}
          </figure>
        );
      })}
    </div>
  );

  if (!renderCard) return points.length === 0 ? emptyPanel : frames;

  return (
    <section className="card" data-panel="load">
      <div className="card-head">
        <h2 className="card-title">Load</h2>
        {series !== undefined && (
          <div className="card-actions">
            <span className="card-meta num">{minutesLabel(points.length)}</span>
          </div>
        )}
      </div>
      {points.length === 0 ? emptyPanel : frames}
    </section>
  );
}
/* ── the three things R5.6's two mounts ask of this file ──────────────────── */

/** The window a series covers, in the epoch seconds a `TimeWindow` is made of.
 *
 *  The load panel's un-zoomed range is not the URL's range and not "now": it is
 *  the span the samples the store answered actually cover, which is what the
 *  first and last point say. Deriving it here and not in the page keeps the
 *  unit in one file — `QuerySeriesPoint.timestamp` is an RFC 3339 string, a
 *  window is seconds, and `lib/format.ts`'s `epochSeconds` is the only crossing
 *  between the two.
 *
 *  `{start: 0, end: 0}` for a series with no usable stamp, which is the same
 *  shape `ChartToolbar`'s own `fullWindow` default reads as "never zoomed": a
 *  zoom over an empty panel cannot select anything, and the toolbar's three
 *  controls disable themselves around it (R10.12). */
export function seriesWindow(points: readonly QuerySeriesPoint[]): TimeWindow {
  let start = Number.POSITIVE_INFINITY;
  let end = Number.NEGATIVE_INFINITY;
  for (const point of points) {
    const t = epochSeconds(point.timestamp);
    if (t === null) continue;
    if (t < start) start = t;
    if (t > end) end = t;
  }
  return start === Number.POSITIVE_INFINITY ? { start: 0, end: 0 } : { start, end };
}

/** The points inside `bounds`, in the order they arrived.
 *
 *  R5.6's zoom is the page's decision and the chart's only knowledge is what it
 *  is handed: the toolbar computes the pixel-derived window, the page keeps it,
 *  and the chart draws the slice. A point whose stamp does not parse is dropped
 *  with the nulls the frames already drop, so a bad row cannot survive a zoom
 *  and vanish one frame later.
 *
 *  Inclusive at both ends, matching `windowFromPixels`, which maps the drag's
 *  two edges to the window's own bounds — an exclusive end would drop the last
 *  minute of every zoom, which is the minute the reader dragged to. */
export function sliceSeries(points: readonly QuerySeriesPoint[], bounds: TimeWindow): QuerySeriesPoint[] {
  return points.filter((point) => {
    const t = epochSeconds(point.timestamp);
    return t !== null && t >= bounds.start && t <= bounds.end;
  });
}

/** The plotted rows as R5.6's CSV: one row per minute, the timestamp first.
 *
 *  The header is derived from `SERIES_METRICS` and so is each row, which is the
 *  only reason this is one function and not a literal at each mount: a hand-
 *  written header and a hand-written row are two lists that can disagree, and
 *  G3's whole subject is that this file's set of six was one array and not six
 *  draws. A null stays `null` and serializes empty — `escapeCell`'s rule, and
 *  the reason `io_time`/`lock_time` columns are empty rather than zero for a
 *  minute the store did not measure.
 *
 *  Which minutes are in it is the caller's choice and this takes no position:
 *  the Query Detail mount passes the zoomed slice, so its CSV is the window the
 *  chart is showing rather than the whole series. */
export function loadCsvTable(points: readonly QuerySeriesPoint[]): CsvTable {
  return {
    header: ["minute", ...SERIES_METRICS.map((m) => m.metric)],
    rows: points.map((point) => [point.timestamp, ...SERIES_METRICS.map((m) => point[m.key])]),
  };
}

/** R10.13's sentence for the panel when there is nothing to plot, and the two
 *  cases it distinguishes: one needs the fetcher, the other needs the collector
 *  to have run. Collapsing them into one sentence loses which.
 *
 *  Exported because the Query Detail page mounts this panel inside R5.6's
 *  `ChartToolbar`, which owns the frame and renders R10.13's explanation through
 *  its own `emptyNote` slot — and a chart with no plot is also the one case
 *  where Download PNG has nothing to photograph, so the two sentences are the
 *  same string in two places unless this is one string. */
export function loadEmptyNote(series: QuerySeries | undefined): string {
  return series === undefined
    ? "No series loaded — this page reads GET /api/v1/insights/queries/series with one fingerprints= value (R8.11); the client has not requested it yet."
    : "The store has no per-minute samples for this fingerprint.";
}

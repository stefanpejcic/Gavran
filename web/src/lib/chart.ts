// SPDX-License-Identifier: GPL-3.0-or-later

import { type Cell, hexPreview, isBinary, isTruncated } from './cells';

export type ChartKind = 'bar' | 'line';

export interface ChartSpec {
  kind: ChartKind;
  // x is the label column, ys the number columns, by position in the result
  x: number;
  ys: number[];
}

export interface Series {
  name: string;
  values: (number | null)[];
}

export interface ChartData {
  labels: string[];
  series: Series[];
  // rows left out past the point cap
  dropped: number;
}

export interface ChartPalette {
  bg: string;
  text: string;
  muted: string;
  grid: string;
  series: string[];
}

interface Col {
  name: string;
  type: string;
}

// eight series at most; a ninth would need a color that is not in the palette
export const MAX_SERIES = 8;
export const MAX_POINTS = 500;

const NUMBER_TYPE = /INT|DECIMAL|NUMERIC|DOUBLE|FLOAT|REAL|YEAR/i;
const NUMBER = /^[+-]?(\d+\.?\d*|\.\d+)(e[+-]?\d+)?$/i;

function asNumber(c: Cell): number | null {
  if (typeof c !== 'string' || !NUMBER.test(c.trim())) return null;
  const n = Number(c);
  return Number.isFinite(n) ? n : null;
}

// numericColumns are the columns that can be plotted: a number type, or only number values when the type is unknown.
export function numericColumns(cols: Col[], rows: Cell[][]): number[] {
  const out: number[] = [];
  cols.forEach((c, i) => {
    if (NUMBER_TYPE.test(c.type)) out.push(i);
    else if (!c.type && rows.some((r) => r[i] !== null) && rows.every((r) => r[i] === null || asNumber(r[i]) !== null)) out.push(i);
  });
  return out;
}

export function defaultSpec(cols: Col[], rows: Cell[][]): ChartSpec | null {
  const nums = numericColumns(cols, rows);
  if (!nums.length || !rows.length) return null;
  const text = cols.findIndex((_, i) => !nums.includes(i));
  const x = text >= 0 ? text : nums[0];
  const ys = nums.filter((i) => i !== x).slice(0, MAX_SERIES);
  return ys.length ? { kind: 'bar', x, ys } : null;
}

export function label(c: Cell): string {
  if (c === null) return 'NULL';
  if (typeof c === 'string') return c;
  if (isTruncated(c)) return c.text;
  if (isBinary(c)) return hexPreview(c);
  return '';
}

export function chartData(cols: Col[], rows: Cell[][], spec: ChartSpec, maxPoints = MAX_POINTS): ChartData {
  const used = rows.slice(0, maxPoints);
  return {
    labels: used.map((r) => label(r[spec.x])),
    series: spec.ys.slice(0, MAX_SERIES).map((i) => ({ name: cols[i].name, values: used.map((r) => asNumber(r[i])) })),
    dropped: rows.length - used.length,
  };
}

// niceTicks covers min..max and zero with about count round steps.
export function niceTicks(min: number, max: number, count = 5): number[] {
  let lo = Math.min(0, min);
  let hi = Math.max(0, max);
  if (lo === hi) hi = lo + 1;
  const raw = (hi - lo) / count;
  const mag = 10 ** Math.floor(Math.log10(raw));
  const step = ([1, 2, 5, 10].find((m) => m * mag >= raw) ?? 10) * mag;
  lo = Math.floor(lo / step) * step;
  hi = Math.ceil(hi / step) * step;
  const out: number[] = [];
  for (let v = lo; v <= hi + step / 2; v += step) out.push(Number(v.toPrecision(12)));
  return out;
}

export interface Bar {
  series: number;
  index: number;
  value: number | null;
  x: number;
  y: number;
  w: number;
  h: number;
}

export interface Geometry {
  plot: { left: number; top: number; right: number; bottom: number };
  ticks: number[];
  y: (v: number) => number;
  // the middle of each label's band, where tooltips and the crosshair sit
  xs: number[];
  band: number;
  bars: Bar[];
  lines: { series: number; d: string }[];
  // which labels are drawn under the axis, so they do not collide
  shown: number[];
}

const PAD = { left: 56, top: 12, right: 16, bottom: 44 };
const GAP = 2;

export function geometry(d: ChartData, kind: ChartKind, width: number, height: number): Geometry {
  const plot = { left: PAD.left, top: PAD.top, right: width - PAD.right, bottom: height - PAD.bottom };
  const all = d.series.flatMap((s) => s.values).filter((v): v is number => v !== null);
  const ticks = niceTicks(all.length ? Math.min(...all) : 0, all.length ? Math.max(...all) : 1);
  const lo = ticks[0];
  const hi = ticks[ticks.length - 1];
  const y = (v: number) => plot.bottom - ((v - lo) / (hi - lo)) * (plot.bottom - plot.top);
  const n = Math.max(1, d.labels.length);
  const band = (plot.right - plot.left) / n;
  const xs = d.labels.map((_, i) => plot.left + band * (i + 0.5));
  const bars: Bar[] = [];
  const lines: { series: number; d: string }[] = [];
  if (kind === 'bar') {
    const k = d.series.length;
    const inner = band * 0.8;
    const w = Math.max(1, (inner - GAP * (k - 1)) / k);
    const zero = y(0);
    d.series.forEach((s, si) =>
      s.values.forEach((v, i) => {
        const x = xs[i] - inner / 2 + si * (w + GAP);
        const top = v === null ? zero : Math.min(y(v), zero);
        bars.push({ series: si, index: i, value: v, x, y: top, w, h: v === null ? 0 : Math.abs(y(v) - zero) });
      }),
    );
  } else {
    d.series.forEach((s, si) => {
      let path = '';
      let pen = false;
      s.values.forEach((v, i) => {
        if (v === null) {
          pen = false;
          return;
        }
        path += `${pen ? 'L' : 'M'}${r(xs[i])} ${r(y(v))}`;
        pen = true;
      });
      lines.push({ series: si, d: path });
    });
  }
  // about one label per 64px
  const every = Math.max(1, Math.ceil(n / Math.max(1, Math.floor((plot.right - plot.left) / 64))));
  const shown = d.labels.map((_, i) => i).filter((i) => i % every === 0);
  return { plot, ticks, y, xs, band, bars, lines, shown };
}

const r = (v: number) => Math.round(v * 10) / 10;

// barPath rounds the data end of a bar by up to 4px and keeps the baseline end square.
export function barPath(b: Bar): string {
  if (b.h <= 0) return '';
  const rad = Math.min(4, b.w / 2, b.h);
  const down = b.value !== null && b.value < 0;
  const { x, y, w, h } = b;
  if (down) return `M${r(x)} ${r(y)}H${r(x + w)}V${r(y + h - rad)}Q${r(x + w)} ${r(y + h)} ${r(x + w - rad)} ${r(y + h)}H${r(x + rad)}Q${r(x)} ${r(y + h)} ${r(x)} ${r(y + h - rad)}Z`;
  return `M${r(x)} ${r(y + h)}V${r(y + rad)}Q${r(x)} ${r(y)} ${r(x + rad)} ${r(y)}H${r(x + w - rad)}Q${r(x + w)} ${r(y)} ${r(x + w)} ${r(y + rad)}V${r(y + h)}Z`;
}

export function formatTick(v: number, locale?: string): string {
  return new Intl.NumberFormat(locale, { notation: Math.abs(v) >= 1e6 ? 'compact' : 'standard', maximumFractionDigits: 2 }).format(v);
}

export function shorten(s: string, max = 12): string {
  return s.length > max ? s.slice(0, max - 1) + '…' : s;
}

function esc(s: string): string {
  return s.replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[c]!);
}

// chartSVG draws the chart as a standalone file, with a legend when there is more than one series.
export function chartSVG(d: ChartData, kind: ChartKind, width: number, height: number, p: ChartPalette, locale?: string): string {
  const legend = d.series.length > 1 ? 24 : 0;
  const g = geometry(d, kind, width, height - legend);
  const out = [
    `<svg xmlns="http://www.w3.org/2000/svg" width="${width}" height="${height}" viewBox="0 0 ${width} ${height}" font-family="system-ui, sans-serif" font-size="11">`,
    `<rect width="${width}" height="${height}" fill="${p.bg}"/>`,
    `<g transform="translate(0 ${legend})">`,
  ];
  for (const t of g.ticks) {
    const ty = r(g.y(t));
    out.push(`<line x1="${g.plot.left}" x2="${g.plot.right}" y1="${ty}" y2="${ty}" stroke="${p.grid}"${t === 0 ? '' : ' stroke-dasharray="2 3"'}/>`);
    out.push(`<text x="${g.plot.left - 6}" y="${ty + 4}" text-anchor="end" fill="${p.muted}">${esc(formatTick(t, locale))}</text>`);
  }
  for (const i of g.shown) out.push(`<text x="${r(g.xs[i])}" y="${g.plot.bottom + 16}" text-anchor="middle" fill="${p.muted}">${esc(shorten(d.labels[i]))}</text>`);
  for (const b of g.bars) {
    const path = barPath(b);
    if (path) out.push(`<path d="${path}" fill="${p.series[b.series]}"><title>${esc(d.labels[b.index])} · ${esc(d.series[b.series].name)}: ${b.value}</title></path>`);
  }
  for (const l of g.lines) out.push(`<path d="${l.d}" fill="none" stroke="${p.series[l.series]}" stroke-width="2" stroke-linejoin="round" stroke-linecap="round"/>`);
  out.push('</g>');
  if (legend) {
    let x = g.plot.left;
    d.series.forEach((s, i) => {
      out.push(`<rect x="${x}" y="6" width="10" height="10" rx="2" fill="${p.series[i]}"/>`);
      out.push(`<text x="${x + 14}" y="15" fill="${p.text}">${esc(s.name)}</text>`);
      x += 14 + s.name.length * 7 + 16;
    });
  }
  out.push('</svg>');
  return out.join('\n');
}

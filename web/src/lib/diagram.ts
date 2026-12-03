// SPDX-License-Identifier: GPL-3.0-or-later

export interface DiagramColumn {
  name: string;
  type: string;
  key: string;
  nullable: boolean;
}

export interface DiagramTable {
  name: string;
  view: boolean;
  columns: DiagramColumn[];
}

export interface DiagramForeignKey {
  table: string;
  name: string;
  columns: string[];
  refSchema: string;
  refTable: string;
  refColumns: string[];
}

export interface Diagram {
  tables: DiagramTable[];
  foreignKeys: DiagramForeignKey[];
}

export interface Point {
  x: number;
  y: number;
}

export interface Box extends Point {
  w: number;
  h: number;
}

export interface Palette {
  bg: string;
  surface: string;
  border: string;
  text: string;
  muted: string;
  accent: string;
}

export const HEAD = 30;
export const ROW = 20;
const PAD = 10;
const GAP = 56;
// how far tables may overlap sideways and still be joined between their facing sides
const SLACK = 60;
// a monospace character is about 0.6em; the designer draws at 12px
const CHAR = 7.2;

export function boxSize(t: DiagramTable): { w: number; h: number } {
  let chars = t.name.length + 4;
  for (const c of t.columns) chars = Math.max(chars, c.name.length + c.type.length + 5);
  return { w: Math.min(420, Math.max(160, Math.ceil(chars * CHAR) + 2 * PAD)), h: HEAD + Math.max(1, t.columns.length) * ROW + PAD / 2 };
}

// rowY is the middle of a column's row, where its lines attach.
export function rowY(b: Box, row: number): number {
  return b.y + HEAD + row * ROW + ROW / 2;
}

// order puts linked tables next to each other: walk the links outward from the most linked table.
function order(d: Diagram): string[] {
  const links = new Map<string, Set<string>>(d.tables.map((t) => [t.name, new Set()]));
  for (const fk of d.foreignKeys) {
    if (fk.table === fk.refTable || !links.has(fk.refTable)) continue;
    links.get(fk.table)?.add(fk.refTable);
    links.get(fk.refTable)?.add(fk.table);
  }
  const byDegree = [...links.keys()].sort((a, b) => links.get(b)!.size - links.get(a)!.size || (a < b ? -1 : 1));
  const seen = new Set<string>();
  const out: string[] = [];
  for (const start of byDegree) {
    if (seen.has(start)) continue;
    const queue = [start];
    seen.add(start);
    while (queue.length) {
      const n = queue.shift()!;
      out.push(n);
      for (const m of [...links.get(n)!].sort()) {
        if (!seen.has(m)) {
          seen.add(m);
          queue.push(m);
        }
      }
    }
  }
  return out;
}

// layout lays tables on a grid, linked ones close together; saved positions win.
export function layout(d: Diagram, saved: Record<string, Point>): Record<string, Box> {
  const byName = new Map(d.tables.map((t) => [t.name, t]));
  const names = order(d);
  const cols = Math.max(1, Math.ceil(Math.sqrt(names.length)));
  const widths: number[] = [];
  const heights: number[] = [];
  const sizes = names.map((n) => boxSize(byName.get(n)!));
  sizes.forEach((s, i) => {
    const c = i % cols;
    const r = Math.floor(i / cols);
    widths[c] = Math.max(widths[c] ?? 0, s.w);
    heights[r] = Math.max(heights[r] ?? 0, s.h);
  });
  const out: Record<string, Box> = {};
  names.forEach((n, i) => {
    const c = i % cols;
    const r = Math.floor(i / cols);
    let x = GAP / 2;
    for (let k = 0; k < c; k++) x += widths[k] + GAP;
    let y = GAP / 2;
    for (let k = 0; k < r; k++) y += heights[k] + GAP;
    const p = saved[n];
    out[n] = p ? { x: p.x, y: p.y, ...sizes[i] } : { x, y, ...sizes[i] };
  });
  return out;
}

// edgePath is a curve from a column of one box to a column of another, leaving and entering on the facing sides.
export function edgePath(from: Box, fromRow: number, to: Box, toRow: number): string {
  const y1 = rowY(from, fromRow);
  const y2 = rowY(to, toRow);
  if (from === to) {
    const x = from.x + from.w;
    return `M${x} ${y1} C${x + 40} ${y1} ${x + 40} ${y2 + (y1 === y2 ? ROW : 0)} ${x} ${y2}`;
  }
  // facing sides while the tables are apart or overlap only a little; stacked tables keep to the nearer side
  const gapRight = to.x - (from.x + from.w);
  const gapLeft = from.x - (to.x + to.w);
  let x1: number, x2: number, d1: number, d2: number;
  if (Math.max(gapRight, gapLeft) >= -SLACK) {
    const right = gapRight >= gapLeft;
    [x1, x2, d1, d2] = right ? [from.x + from.w, to.x, 1, -1] : [from.x, to.x + to.w, -1, 1];
  } else if (Math.abs(from.x - to.x) < Math.abs(from.x + from.w - (to.x + to.w))) {
    [x1, x2, d1, d2] = [from.x, to.x, -1, -1];
  } else {
    [x1, x2, d1, d2] = [from.x + from.w, to.x + to.w, 1, 1];
  }
  const bend = Math.max(40, Math.abs(x2 - x1) / 2);
  return `M${x1} ${y1} C${x1 + d1 * bend} ${y1} ${x2 + d2 * bend} ${y2} ${x2} ${y2}`;
}

// edges resolves each foreign key to the boxes and rows its line joins; keys to other databases are left out.
export function edges(d: Diagram, boxes: Record<string, Box>): { fk: DiagramForeignKey; path: string }[] {
  const rows = new Map(d.tables.map((t) => [t.name, t.columns.map((c) => c.name)]));
  const out: { fk: DiagramForeignKey; path: string }[] = [];
  for (const fk of d.foreignKeys) {
    const from = boxes[fk.table];
    const to = boxes[fk.refTable];
    if (!from || !to) continue;
    const fr = Math.max(0, rows.get(fk.table)!.indexOf(fk.columns[0]));
    const tr = Math.max(0, rows.get(fk.refTable)!.indexOf(fk.refColumns[0]));
    out.push({ fk, path: edgePath(from, fr, to, tr) });
  }
  return out;
}

export function extent(boxes: Record<string, Box>): { w: number; h: number } {
  let w = 0;
  let h = 0;
  for (const b of Object.values(boxes)) {
    w = Math.max(w, b.x + b.w);
    h = Math.max(h, b.y + b.h);
  }
  return { w: w + GAP / 2 + 40, h: h + GAP / 2 };
}

function esc(s: string): string {
  return s.replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[c]!);
}

// toSVG draws the diagram as a standalone SVG file, in the colors of the current theme.
export function toSVG(d: Diagram, boxes: Record<string, Box>, p: Palette): string {
  const { w, h } = extent(boxes);
  const out = [
    `<svg xmlns="http://www.w3.org/2000/svg" width="${w}" height="${h}" viewBox="0 0 ${w} ${h}" font-family="ui-monospace, monospace" font-size="12">`,
    `<rect width="${w}" height="${h}" fill="${p.bg}"/>`,
  ];
  for (const e of edges(d, boxes)) out.push(`<path d="${e.path}" fill="none" stroke="${p.accent}" stroke-width="1.5"><title>${esc(e.fk.name)}</title></path>`);
  for (const t of d.tables) {
    const b = boxes[t.name];
    if (!b) continue;
    out.push(`<g transform="translate(${b.x} ${b.y})">`);
    out.push(`<rect width="${b.w}" height="${b.h}" rx="6" fill="${p.surface}" stroke="${p.border}"${t.view ? ' stroke-dasharray="4 3"' : ''}/>`);
    out.push(`<text x="${PAD}" y="${HEAD / 2 + 4}" font-weight="bold" fill="${p.text}">${esc(t.name)}</text>`);
    out.push(`<line x1="0" y1="${HEAD}" x2="${b.w}" y2="${HEAD}" stroke="${p.border}"/>`);
    t.columns.forEach((c, i) => {
      const y = HEAD + i * ROW + ROW / 2 + 4;
      const weight = c.key === 'PRI' ? ' font-weight="bold"' : '';
      out.push(`<text x="${PAD}" y="${y}" fill="${p.text}"${weight}>${esc(c.name)}</text>`);
      out.push(`<text x="${b.w - PAD}" y="${y}" text-anchor="end" fill="${p.muted}">${esc(c.type)}${c.nullable ? '?' : ''}</text>`);
    });
    out.push('</g>');
  }
  out.push('</svg>');
  return out.join('\n');
}

type Storage = Pick<globalThis.Storage, 'getItem' | 'setItem'>;

const key = (server: string, db: string) => `gavran.designer.${JSON.stringify([server, db])}`;

// Box positions are kept in the browser per server and database; nothing is stored on the server.
export function loadPositions(server: string, db: string, storage: Storage = localStorage): Record<string, Point> {
  try {
    const v = JSON.parse(storage.getItem(key(server, db)) ?? '{}');
    const out: Record<string, Point> = {};
    if (!v || typeof v !== 'object') return out;
    for (const [n, p] of Object.entries(v)) {
      const q = p as Point;
      if (q && Number.isFinite(q.x) && Number.isFinite(q.y)) out[n] = { x: q.x, y: q.y };
    }
    return out;
  } catch {
    return {};
  }
}

export function savePositions(server: string, db: string, pos: Record<string, Point>, storage: Storage = localStorage): void {
  storage.setItem(key(server, db), JSON.stringify(pos));
}

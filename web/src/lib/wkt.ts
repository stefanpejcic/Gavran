// SPDX-License-Identifier: GPL-3.0-or-later

export type XY = [number, number];
export type Shape = { type: 'point'; at: XY } | { type: 'line'; points: XY[] } | { type: 'polygon'; rings: XY[][] };

// a tiny recursive reader over the WKT grammar; any surprise means the text is not geometry
class Reader {
  private i = 0;
  constructor(private s: string) {}
  private ws() {
    while (this.i < this.s.length && /\s/.test(this.s[this.i])) this.i++;
  }
  peek(c: string): boolean {
    this.ws();
    return this.s[this.i] === c;
  }
  eat(c: string) {
    if (!this.peek(c)) throw new Error('wkt');
    this.i++;
  }
  word(): string {
    this.ws();
    const m = /^[A-Za-z]+/.exec(this.s.slice(this.i));
    if (!m) throw new Error('wkt');
    this.i += m[0].length;
    return m[0].toUpperCase();
  }
  maybeWord(w: string): boolean {
    this.ws();
    const rest = this.s.slice(this.i, this.i + w.length).toUpperCase();
    if (rest !== w || /[A-Za-z]/.test(this.s[this.i + w.length] ?? '')) return false;
    this.i += w.length;
    return true;
  }
  number(): number {
    this.ws();
    const m = /^[-+]?(\d+\.?\d*|\.\d+)([eE][-+]?\d+)?/.exec(this.s.slice(this.i));
    if (!m) throw new Error('wkt');
    this.i += m[0].length;
    return Number(m[0]);
  }
  end(): boolean {
    this.ws();
    return this.i >= this.s.length;
  }

  coord(): XY {
    const x = this.number();
    const y = this.number();
    // Z and M values are skipped; the picture is flat
    while (!this.peek(',') && !this.peek(')')) this.number();
    return [x, y];
  }
  list<T>(item: () => T): T[] {
    this.eat('(');
    const out = [item()];
    while (this.peek(',')) {
      this.eat(',');
      out.push(item());
    }
    this.eat(')');
    return out;
  }
  // a point inside MULTIPOINT may come with or without its own parentheses
  multiPoint(): XY {
    if (!this.peek('(')) return this.coord();
    this.eat('(');
    const c = this.coord();
    this.eat(')');
    return c;
  }

  geometry(): Shape[] {
    const kind = this.word();
    for (const dim of ['ZM', 'Z', 'M']) if (this.maybeWord(dim)) break;
    if (this.maybeWord('EMPTY')) return [];
    switch (kind) {
      case 'POINT': {
        const one = this.list(() => this.coord());
        return one.length === 1 ? [{ type: 'point', at: one[0] }] : this.fail();
      }
      case 'LINESTRING':
        return [{ type: 'line', points: this.list(() => this.coord()) }];
      case 'POLYGON':
        return [{ type: 'polygon', rings: this.list(() => this.list(() => this.coord())) }];
      case 'MULTIPOINT':
        return this.list(() => this.multiPoint()).map((at) => ({ type: 'point', at }));
      case 'MULTILINESTRING':
        return this.list(() => this.list(() => this.coord())).map((points) => ({ type: 'line', points }));
      case 'MULTIPOLYGON':
        return this.list(() => this.list(() => this.list(() => this.coord()))).map((rings) => ({ type: 'polygon', rings }));
      case 'GEOMETRYCOLLECTION':
        return this.list(() => this.geometry()).flat();
    }
    return this.fail();
  }
  fail(): never {
    throw new Error('wkt');
  }
}

// parseWKT reads well-known text, as ST_AsText writes it; null when the text is not geometry.
export function parseWKT(text: string): Shape[] | null {
  const s = text.replace(/^\s*SRID=\d+;/i, '');
  const r = new Reader(s);
  try {
    const out = r.geometry();
    return r.end() ? out : null;
  } catch {
    return null;
  }
}

// spatialColumns lists the columns where every value present is geometry, and at least one is.
export function spatialColumns(columns: { name: string }[], rows: unknown[][]): number[] {
  const out: number[] = [];
  columns.forEach((_, i) => {
    let seen = false;
    for (const r of rows) {
      const v = r[i];
      if (v === null || v === undefined) continue;
      if (typeof v !== 'string' || !/^\s*(SRID=\d+;)?\s*[A-Za-z]/.test(v) || parseWKT(v) === null) return;
      seen = true;
    }
    if (seen) out.push(i);
  });
  return out;
}

export interface Bounds {
  minX: number;
  minY: number;
  maxX: number;
  maxY: number;
}

function points(s: Shape): XY[] {
  return s.type === 'point' ? [s.at] : s.type === 'line' ? s.points : s.rings.flat();
}

export function bounds(shapes: Shape[]): Bounds | null {
  const all = shapes.flatMap(points);
  if (!all.length) return null;
  const xs = all.map((p) => p[0]);
  const ys = all.map((p) => p[1]);
  return { minX: Math.min(...xs), minY: Math.min(...ys), maxX: Math.max(...xs), maxY: Math.max(...ys) };
}

const round = (n: number) => Math.round(n * 100) / 100;

// projector maps coordinates into a w×h picture with padding: one scale for both axes, north up, centered.
export function projector(b: Bounds, w: number, h: number, pad: number): (p: XY) => XY {
  const spanX = b.maxX - b.minX;
  const spanY = b.maxY - b.minY;
  const scale = spanX === 0 && spanY === 0 ? 1 : Math.min((w - 2 * pad) / (spanX || Infinity), (h - 2 * pad) / (spanY || Infinity));
  const offX = (w - spanX * scale) / 2;
  const offY = (h - spanY * scale) / 2;
  return ([x, y]) => [round(offX + (x - b.minX) * scale), round(h - offY - (y - b.minY) * scale)];
}

// pathOf draws a line or a polygon as SVG path data; polygon holes are separate rings, filled even-odd.
export function pathOf(s: Shape, p: (xy: XY) => XY): string {
  const ring = (pts: XY[]) =>
    pts
      .map(p)
      .map(([x, y], i) => `${i ? 'L' : 'M'}${x} ${y}`)
      .join('');
  if (s.type === 'line') return ring(s.points);
  if (s.type === 'polygon') return s.rings.map((r) => ring(r) + 'Z').join('');
  return '';
}

export interface GisPalette {
  fill: string;
  stroke: string;
  text: string;
  background: string;
}

const esc = (s: string) => s.replaceAll('&', '&amp;').replaceAll('<', '&lt;').replaceAll('>', '&gt;').replaceAll('"', '&quot;');

// gisSVG writes the picture as a standalone SVG file, with each label as a title for hovering.
export function gisSVG(items: { shapes: Shape[]; label: string }[], w: number, h: number, c: GisPalette): string {
  const b = bounds(items.flatMap((i) => i.shapes));
  const out = [`<svg xmlns="http://www.w3.org/2000/svg" width="${w}" height="${h}" viewBox="0 0 ${w} ${h}">`, `<rect width="100%" height="100%" fill="${esc(c.background)}"/>`];
  if (b) {
    const p = projector(b, w, h, 16);
    const layer = { polygon: 0, line: 1, point: 2 };
    const ordered = items.flatMap((it) => it.shapes.map((s) => ({ shapes: [s], label: it.label }))).sort((x, y) => layer[x.shapes[0].type] - layer[y.shapes[0].type]);
    for (const it of ordered) {
      out.push(`<g><title>${esc(it.label)}</title>`);
      for (const s of it.shapes) {
        if (s.type === 'point') {
          const [x, y] = p(s.at);
          out.push(`<circle cx="${x}" cy="${y}" r="5" fill="${esc(c.fill)}" stroke="${esc(c.background)}" stroke-width="2"/>`);
        } else {
          const fill = s.type === 'polygon' ? `fill="${esc(c.fill)}" fill-opacity="0.25" fill-rule="evenodd"` : 'fill="none"';
          out.push(`<path d="${pathOf(s, p)}" ${fill} stroke="${esc(c.stroke)}" stroke-width="2" stroke-linejoin="round"/>`);
        }
      }
      out.push('</g>');
    }
  }
  out.push('</svg>');
  return out.join('\n');
}

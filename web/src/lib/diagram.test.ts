// SPDX-License-Identifier: GPL-3.0-or-later

import { describe, expect, it } from 'vitest';
import { type Diagram, boxSize, edgePath, layout, loadPositions, rowY, savePositions, toSVG } from './diagram';

const d: Diagram = {
  tables: [
    { name: 'a', view: false, columns: [{ name: 'id', type: 'int', key: 'PRI', nullable: false }] },
    {
      name: '<b>&"x"',
      view: false,
      columns: [
        { name: 'id', type: 'int', key: 'PRI', nullable: false },
        { name: 'a_id', type: 'int', key: 'MUL', nullable: true },
      ],
    },
    { name: 'lonely', view: true, columns: [] },
  ],
  foreignKeys: [{ table: '<b>&"x"', name: 'fk', columns: ['a_id'], refSchema: 'db', refTable: 'a', refColumns: ['id'] }],
};

describe('designer layout', () => {
  it('sizes a box by its longest line and its columns', () => {
    const small = boxSize(d.tables[0]);
    const big = boxSize({ name: 'x'.repeat(80), view: false, columns: d.tables[1].columns });
    expect(big.w).toBeGreaterThan(small.w);
    expect(big.h).toBeGreaterThan(small.h);
  });
  it('places every table without overlap and keeps saved positions', () => {
    const boxes = layout(d, {});
    const list = Object.values(boxes);
    expect(list).toHaveLength(3);
    for (const p of list)
      for (const q of list) {
        if (p === q) continue;
        const apart = p.x + p.w <= q.x || q.x + q.w <= p.x || p.y + p.h <= q.y || q.y + q.h <= p.y;
        expect(apart).toBe(true);
      }
    const moved = layout(d, { lonely: { x: 900, y: 700 } });
    expect(moved.lonely.x).toBe(900);
    expect(moved.lonely.y).toBe(700);
  });
  it('draws a line from the column row of one box to the other', () => {
    const boxes = layout(d, { a: { x: 0, y: 0 }, '<b>&"x"': { x: 400, y: 0 } });
    const path = edgePath(boxes['<b>&"x"'], 1, boxes.a, 0);
    expect(path.startsWith(`M${boxes['<b>&"x"'].x} ${rowY(boxes['<b>&"x"'], 1)}`)).toBe(true);
    expect(path.endsWith(`${boxes.a.x + boxes.a.w} ${rowY(boxes.a, 0)}`)).toBe(true);
    // a table that points to itself loops out of its right side
    const self = edgePath(boxes.a, 0, boxes.a, 0);
    expect(self).toContain(`${boxes.a.x + boxes.a.w}`);
  });
});

describe('join lines', () => {
  const box = (x: number, y: number, w = 200) => ({ x, y, w, h: 100 });
  const ends = (p: string) => {
    const n = p.match(/-?\d+(\.\d+)?/g)!.map(Number);
    return { x1: n[0], x2: n[n.length - 2] };
  };

  it('goes straight between facing sides, even when the tables overlap a little', () => {
    expect(ends(edgePath(box(0, 0), 0, box(300, 0), 0))).toEqual({ x1: 200, x2: 300 });
    expect(ends(edgePath(box(0, 0), 0, box(190, 150), 0))).toEqual({ x1: 200, x2: 190 });
    expect(ends(edgePath(box(300, 0), 0, box(0, 0), 0))).toEqual({ x1: 300, x2: 200 });
    expect(ends(edgePath(box(441, 0, 422), 0, box(181, 175, 270), 0))).toEqual({ x1: 441, x2: 451 });
  });

  it('keeps to the nearer side when tables are stacked', () => {
    expect(ends(edgePath(box(0, 0, 300), 0, box(0, 200, 200), 0))).toEqual({ x1: 0, x2: 0 });
    expect(ends(edgePath(box(100, 0, 200), 0, box(0, 200, 300), 0))).toEqual({ x1: 300, x2: 300 });
  });
});

describe('designer svg', () => {
  it('escapes names and uses the colors it is given', () => {
    const svg = toSVG(d, layout(d, {}), { bg: '#111', surface: '#222', border: '#333', text: '#444', muted: '#555', accent: '#666' });
    expect(svg.startsWith('<svg xmlns="http://www.w3.org/2000/svg"')).toBe(true);
    expect(svg).toContain('&lt;b&gt;&amp;&quot;x&quot;');
    expect(svg).not.toContain('<b>');
    expect(svg).toContain('#666');
    expect(svg.match(/<path /g)).toHaveLength(1);
  });
});

describe('designer positions', () => {
  it('round-trips through storage and ignores junk', () => {
    const m = new Map<string, string>();
    const s = { getItem: (k: string) => m.get(k) ?? null, setItem: (k: string, v: string) => void m.set(k, v) };
    savePositions('srv', 'db', { a: { x: 1, y: 2 } }, s);
    expect(loadPositions('srv', 'db', s)).toEqual({ a: { x: 1, y: 2 } });
    expect(loadPositions('srv', 'other', s)).toEqual({});
    m.set([...m.keys()][0], '{"a":{"x":"1"},"b":{"x":3,"y":4}}');
    expect(loadPositions('srv', 'db', s)).toEqual({ b: { x: 3, y: 4 } });
    m.set([...m.keys()][0], 'nope');
    expect(loadPositions('srv', 'db', s)).toEqual({});
  });
});

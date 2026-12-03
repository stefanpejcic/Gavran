// SPDX-License-Identifier: GPL-3.0-or-later

import { describe, expect, it } from 'vitest';
import { bounds, parseWKT, pathOf, projector, spatialColumns, gisSVG } from './wkt';

describe('WKT', () => {
  it('reads the shapes MySQL and MariaDB write', () => {
    expect(parseWKT('POINT(20.46 44.81)')).toEqual([{ type: 'point', at: [20.46, 44.81] }]);
    expect(parseWKT('LINESTRING(0 0,1 1,2 0)')).toEqual([{ type: 'line', points: [[0, 0], [1, 1], [2, 0]] }]);
    expect(parseWKT('POLYGON((0 0,4 0,4 4,0 0),(1 1,2 1,1 2,1 1))')).toEqual([
      { type: 'polygon', rings: [[[0, 0], [4, 0], [4, 4], [0, 0]], [[1, 1], [2, 1], [1, 2], [1, 1]]] },
    ]);
    expect(parseWKT('MULTIPOINT((1 2),(3 4))')).toEqual([{ type: 'point', at: [1, 2] }, { type: 'point', at: [3, 4] }]);
    expect(parseWKT('multipoint(1 2, 3 4)')).toHaveLength(2);
    expect(parseWKT('MULTIPOLYGON(((0 0,1 0,1 1,0 0)),((5 5,6 5,6 6,5 5)))')).toHaveLength(2);
    expect(parseWKT('MULTILINESTRING((0 0,1 1),(2 2,3 3))')).toHaveLength(2);
    expect(parseWKT('GEOMETRYCOLLECTION(POINT(1 1),LINESTRING(0 0,1 1))')?.map((s) => s.type)).toEqual(['point', 'line']);
    expect(parseWKT('POINT Z (1 2 3)')).toEqual([{ type: 'point', at: [1, 2] }]);
    expect(parseWKT('SRID=4326;POINT(1 -2.5e1)')).toEqual([{ type: 'point', at: [1, -25] }]);
    expect(parseWKT('POINT EMPTY')).toEqual([]);
    expect(parseWKT('GEOMETRYCOLLECTION EMPTY')).toEqual([]);
  });

  it('refuses text that is not WKT', () => {
    for (const s of ['', 'hello', 'POINT(1)', 'POINT(1 2', 'POLYGON(0 0, 1 1)', 'POINT(a b)', 'POINT(1 2) extra', 'CIRCLE(1 2)']) expect(parseWKT(s), s).toBeNull();
  });

  it('finds the columns whose values are all geometry', () => {
    const cols = [{ name: 'id' }, { name: 'g' }, { name: 'empty' }, { name: 'mixed' }];
    const rows = [
      ['1', 'POINT(1 1)', null, 'POINT(0 0)'],
      ['2', null, null, 'nope'],
    ];
    expect(spatialColumns(cols, rows)).toEqual([1]);
  });

  it('fits the shapes into the picture, north up, keeping proportions', () => {
    const b = bounds([...parseWKT('POINT(0 0)')!, ...parseWKT('POINT(10 5)')!]);
    expect(b).toEqual({ minX: 0, minY: 0, maxX: 10, maxY: 5 });
    const p = projector(b!, 120, 120, 10);
    expect(p([0, 0])).toEqual([10, 85]);
    expect(p([10, 5])).toEqual([110, 35]);
    // a single point sits in the middle
    const one = projector(bounds(parseWKT('POINT(3 3)')!)!, 100, 100, 10);
    expect(one([3, 3])).toEqual([50, 50]);
    expect(bounds([])).toBeNull();
  });

  it('draws lines and polygons as paths, holes included', () => {
    const p = projector({ minX: 0, minY: 0, maxX: 10, maxY: 10 }, 10, 10, 0);
    expect(pathOf(parseWKT('LINESTRING(0 0,10 10)')![0], p)).toBe('M0 10L10 0');
    expect(pathOf(parseWKT('POLYGON((0 0,10 0,10 10,0 0),(2 2,3 2,2 3,2 2))')![0], p)).toBe('M0 10L10 10L10 0L0 10ZM2 8L3 8L2 7L2 8Z');
  });

  it('exports an SVG with escaped labels', () => {
    const svg = gisSVG([{ shapes: parseWKT('POINT(1 1)')!, label: '<b>&' }], 200, 100, { fill: '#123', stroke: '#456', text: '#000', background: '#fff' });
    expect(svg).toContain('<svg xmlns="http://www.w3.org/2000/svg"');
    expect(svg).toContain('&lt;b&gt;&amp;');
    expect(svg).toContain('<circle');
  });
});

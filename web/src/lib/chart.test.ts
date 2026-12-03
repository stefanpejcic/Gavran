// SPDX-License-Identifier: GPL-3.0-or-later

import { describe, expect, it } from 'vitest';
import { chartData, chartSVG, defaultSpec, geometry, niceTicks, numericColumns } from './chart';

const cols = [
  { name: 'city', type: 'VARCHAR' },
  { name: 'orders', type: 'BIGINT' },
  { name: 'total', type: 'DECIMAL' },
  { name: 'note', type: 'VARCHAR' },
  { name: 'n', type: '' },
];
const rows = [
  ['Beograd', '3', '120.50', 'x', '1'],
  ['<Niš>', '1', '-20', null, '2'],
  [null, null, '7', 'y', 'oops'],
];

describe('chart data', () => {
  it('finds number columns by type, or by values when the type says nothing', () => {
    expect(numericColumns(cols, rows)).toEqual([1, 2]);
    expect(numericColumns([{ name: 'c', type: '' }], [['1'], ['2.5'], [null]])).toEqual([0]);
  });
  it('picks the first text column for labels and the numbers for series', () => {
    expect(defaultSpec(cols, rows)).toEqual({ kind: 'bar', x: 0, ys: [1, 2] });
    expect(defaultSpec([{ name: 'a', type: 'VARCHAR' }], [['x']])).toBeNull();
    // with only numbers, the first is the label
    expect(defaultSpec([{ name: 'y', type: 'INT' }, { name: 'v', type: 'INT' }], [['2020', '5']])).toEqual({ kind: 'bar', x: 0, ys: [1] });
  });
  it('turns rows into labels and series, with gaps for NULL and a cap on points', () => {
    const d = chartData(cols, rows, { kind: 'bar', x: 0, ys: [1, 2] });
    expect(d.labels).toEqual(['Beograd', '<Niš>', 'NULL']);
    expect(d.series.map((s) => s.name)).toEqual(['orders', 'total']);
    expect(d.series[0].values).toEqual([3, 1, null]);
    expect(d.series[1].values).toEqual([120.5, -20, 7]);
    expect(d.dropped).toBe(0);
    const capped = chartData(cols, rows, { kind: 'bar', x: 0, ys: [1] }, 2);
    expect(capped.labels).toHaveLength(2);
    expect(capped.dropped).toBe(1);
  });
});

describe('chart geometry', () => {
  it('makes round ticks that cover the data and zero', () => {
    expect(niceTicks(0, 97)).toEqual([0, 20, 40, 60, 80, 100]);
    expect(niceTicks(-20, 120.5)).toEqual([-50, 0, 50, 100, 150]);
    expect(niceTicks(5, 5)).toEqual([0, 1, 2, 3, 4, 5]);
  });
  it('lays bars on the baseline and keeps a gap between them', () => {
    const d = chartData(cols, rows, { kind: 'bar', x: 0, ys: [1, 2] });
    const g = geometry(d, 'bar', 600, 300);
    expect(g.bars).toHaveLength(6);
    const zero = g.y(0);
    for (const b of g.bars) {
      if (b.value === null) continue;
      if (b.value >= 0) expect(b.y + b.h).toBeCloseTo(zero);
      else expect(b.y).toBeCloseTo(zero);
    }
    const [a, b] = g.bars.filter((x) => x.index === 0);
    expect(b.x - (a.x + a.w)).toBeGreaterThanOrEqual(2);
  });
  it('breaks lines at NULL', () => {
    const d = chartData(cols, rows, { kind: 'line', x: 0, ys: [1] });
    const g = geometry(d, 'line', 600, 300);
    expect(g.lines[0].d.match(/M/g)).toHaveLength(1);
    expect(g.lines[0].d.match(/L/g)).toHaveLength(1);
  });
});

describe('chart svg', () => {
  it('escapes labels, names the series and uses the given colors', () => {
    const d = chartData(cols, rows, { kind: 'bar', x: 0, ys: [1, 2] });
    const svg = chartSVG(d, 'bar', 600, 300, { bg: '#000', text: '#111', muted: '#222', grid: '#333', series: ['#a00', '#0a0'] });
    expect(svg.startsWith('<svg xmlns="http://www.w3.org/2000/svg"')).toBe(true);
    expect(svg).toContain('&lt;Niš&gt;');
    expect(svg).not.toContain('<Niš>');
    expect(svg).toContain('#0a0');
    expect(svg).toContain('>total<');
  });
});

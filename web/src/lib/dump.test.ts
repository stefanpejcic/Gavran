// SPDX-License-Identifier: GPL-3.0-or-later

import { describe, expect, it } from 'vitest';
import { exportURL, formatOf, parseLines } from './dump';

describe('dump helpers', () => {
  it('builds export URLs', () => {
    const u = new URL(exportURL('a b', { format: 'sql', tables: ['t'], structure: true, data: false, drop: true, gzip: true }), 'http://x');
    expect(u.pathname).toBe('/api/databases/a%20b/export');
    expect(u.searchParams.get('tables')).toBe('["t"]');
    expect(u.searchParams.get('data')).toBe('0');
    expect(u.searchParams.get('gzip')).toBe('1');
    const all = new URL(exportURL('d', { format: 'csv', tables: [], structure: true, data: true, drop: true, gzip: false }), 'http://x');
    expect(all.searchParams.has('tables')).toBe(false);
    expect(all.searchParams.has('structure')).toBe(false);
  });
  it('guesses the format', () => {
    expect(formatOf('x.csv')).toBe('csv');
    expect(formatOf('x.CSV.gz')).toBe('csv');
    expect(formatOf('x.sql.gz')).toBe('sql');
    expect(formatOf('dump')).toBe('sql');
    expect(formatOf('people.json')).toBe('json');
    expect(formatOf('people.JSON.gz')).toBe('json');
    expect(formatOf('people.xlsx')).toBe('xlsx');
  });
  it('splits streamed lines', () => {
    const r = parseLines('{"progress":{"statements":1,"bytes":2}}\n{"done":');
    expect(r.events).toEqual([{ progress: { statements: 1, bytes: 2 } }]);
    expect(r.rest).toBe('{"done":');
  });
});

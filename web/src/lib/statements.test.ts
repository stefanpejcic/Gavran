// SPDX-License-Identifier: GPL-3.0-or-later

import { describe, expect, it } from 'vitest';
import { canExplain, statementAt, statementRanges } from './statements';

const text = (sql: string) => statementRanges(sql).map((r) => sql.slice(r.from, r.to));

describe('statements', () => {
  it('splits outside quotes and comments', () => {
    expect(text("SELECT 'a;b'; SELECT `c;d`;\n-- x; y\nSELECT 3 /* ; */")).toEqual([
      "SELECT 'a;b'",
      'SELECT `c;d`',
      '-- x; y\nSELECT 3 /* ; */',
    ]);
    expect(text(`SELECT 'it\\'s;'; SELECT 'a''b;'`)).toEqual([`SELECT 'it\\'s;'`, `SELECT 'a''b;'`]);
    expect(text(' ; ;\n')).toEqual([]);
  });
  it('finds the statement under the cursor', () => {
    const sql = 'SELECT 1;\nSELECT 2;\n\nSELECT 3';
    const at = (p: number) => {
      const r = statementAt(sql, p);
      return r && sql.slice(r.from, r.to);
    };
    expect(at(0)).toBe('SELECT 1');
    expect(at(9)).toBe('SELECT 1');
    expect(at(12)).toBe('SELECT 2');
    expect(at(sql.length)).toBe('SELECT 3');
    expect(statementAt('', 0)).toBeNull();
  });
  it('knows what EXPLAIN takes', () => {
    expect(canExplain('select 1')).toBe(true);
    expect(canExplain('-- c\nUPDATE t SET a = 1')).toBe(true);
    expect(canExplain('CREATE TABLE t (a int)')).toBe(false);
  });
});

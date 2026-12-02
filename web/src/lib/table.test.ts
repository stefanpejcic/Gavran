// SPDX-License-Identifier: GPL-3.0-or-later

import { describe, expect, it } from 'vitest';
import { enumValues, fkTargets, tablePath, type Structure } from './table';

describe('table helpers', () => {
  it('reads enum and set options', () => {
    expect(enumValues("enum('small','medium','it''s quoted')")).toEqual(['small', 'medium', "it's quoted"]);
    expect(enumValues("set('a','b','with space?')")).toEqual(['a', 'b', 'with space?']);
    expect(enumValues('varchar(10)')).toEqual([]);
  });
  it('encodes table paths', () => {
    expect(tablePath('a b', 'x/y')).toBe('/api/databases/a%20b/tables/x%2Fy');
  });
  it('maps single-column foreign keys', () => {
    const s = {
      foreignKeys: [
        { name: 'f', columns: ['customer_id'], refSchema: 'shop', refTable: 'customers', refColumns: ['id'] },
        { name: 'g', columns: ['a', 'b'], refSchema: 'shop', refTable: 'x', refColumns: ['a', 'b'] },
      ],
    } as Structure;
    const m = fkTargets(s, 'shop');
    expect(m.get('customer_id')).toEqual({ db: 'shop', table: 'customers', column: 'id' });
    expect(m.has('a')).toBe(false);
  });
});

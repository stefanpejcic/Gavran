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

describe('table paths', () => {
  it('names the schema of a PostgreSQL table', async () => {
    const { tablePath } = await import('./table');
    expect(tablePath('shop', 'customers')).toBe('/api/databases/shop/tables/customers');
    expect(tablePath('shop', 'daily sales', 'reports')).toBe('/api/databases/shop/schemas/reports/tables/daily%20sales');
  });
});

describe('foreign keys on PostgreSQL', () => {
  it('lead to a schema of the same database', async () => {
    const { fkTargets } = await import('./table');
    const s = { foreignKeys: [{ name: 'f', columns: ['customer_id'], refSchema: 'sales', refTable: 'customers', refColumns: ['id'] }] } as unknown as Structure;
    expect(fkTargets(s, 'shop').get('customer_id')).toEqual({ db: 'sales', table: 'customers', column: 'id' });
    expect(fkTargets(s, 'shop', true).get('customer_id')).toEqual({ db: 'shop', schema: 'sales', table: 'customers', column: 'id' });
  });
});

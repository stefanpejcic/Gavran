// SPDX-License-Identifier: GPL-3.0-or-later

import { describe, expect, it } from 'vitest';
import { buildQuery, literal, type QbeColumn } from './qbe';
import type { DiagramForeignKey } from './diagram';

const col = (table: string, column: string, more: Partial<QbeColumn> = {}): QbeColumn => ({ table, column, alias: '', show: true, sort: '', op: '', value: '', ...more });
const fk: DiagramForeignKey = { table: 'orders', name: 'fk', columns: ['customer_id'], refSchema: 'shop', refTable: 'customers', refColumns: ['id'] };

describe('query builder', () => {
  it('writes nothing until a column is chosen', () => {
    expect(buildQuery({ columns: [col('', '')], match: 'AND', distinct: false, limit: '' }, [])).toBe('');
  });

  it('selects, filters and sorts one table', () => {
    const sql = buildQuery(
      {
        columns: [col('customers', 'name', { alias: 'who', sort: 'ASC' }), col('customers', 'city', { show: false, op: 'LIKE', value: "N%'s" }), col('customers', 'id', { op: '>', value: '2' })],
        match: 'AND',
        distinct: false,
        limit: '10',
      },
      [],
    );
    expect(sql).toBe("SELECT `customers`.`name` AS `who`, `customers`.`id`\nFROM `customers`\nWHERE `customers`.`city` LIKE 'N%''s'\n  AND `customers`.`id` > 2\nORDER BY `customers`.`name` ASC\nLIMIT 10");
  });

  it('joins tables along their foreign keys, in either direction', () => {
    const a = buildQuery({ columns: [col('customers', 'name'), col('orders', 'status', { op: 'IS NULL' })], match: 'OR', distinct: true, limit: '' }, [fk]);
    expect(a).toBe('SELECT DISTINCT `customers`.`name`, `orders`.`status`\nFROM `customers`\nLEFT JOIN `orders` ON `orders`.`customer_id` = `customers`.`id`\nWHERE `orders`.`status` IS NULL');
    const b = buildQuery({ columns: [col('orders', 'id'), col('customers', 'name')], match: 'AND', distinct: false, limit: '' }, [fk]);
    expect(b).toContain('FROM `orders`\nLEFT JOIN `customers` ON `orders`.`customer_id` = `customers`.`id`');
  });

  it('crosses tables with no key between them, and lists IN values', () => {
    const sql = buildQuery({ columns: [col('a', 'x', { op: 'IN', value: "1, two, 3" }), col('b`c', 'y')], match: 'AND', distinct: false, limit: '' }, []);
    expect(sql).toBe("SELECT `a`.`x`, `b``c`.`y`\nFROM `a`\nCROSS JOIN `b``c`\nWHERE `a`.`x` IN (1, 'two', 3)");
  });

  it('selects every column when none is shown', () => {
    expect(buildQuery({ columns: [col('t', 'a', { show: false, op: '=', value: 'x' })], match: 'AND', distinct: false, limit: '' }, [])).toBe("SELECT *\nFROM `t`\nWHERE `t`.`a` = 'x'");
  });

  it('quotes values as SQL literals', () => {
    expect(literal('42')).toBe('42');
    expect(literal('-1.5')).toBe('-1.5');
    expect(literal('007')).toBe("'007'");
    expect(literal("it's \\ here")).toBe("'it''s \\\\ here'");
  });
});

describe('query builder storage', () => {
  it('keeps the form per server and database, and survives a broken entry', async () => {
    const { loadSpec, saveSpec, emptySpec } = await import('./qbe');
    const m = new Map<string, string>();
    const s = { getItem: (k: string) => m.get(k) ?? null, setItem: (k: string, v: string) => void m.set(k, v) } as unknown as Storage;
    const spec = { ...emptySpec(), limit: '5' };
    saveSpec('one', 'shop', spec, s);
    expect(loadSpec('one', 'shop', s).limit).toBe('5');
    expect(loadSpec('two', 'shop', s).limit).toBe('');
    m.set([...m.keys()][0], '{nope');
    expect(loadSpec('one', 'shop', s)).toEqual(emptySpec());
  });
});

describe('visual joins', () => {
  const base = { match: 'AND' as const, distinct: false, limit: '', tables: [] as string[], joins: [], positions: {}, visual: true };

  it('uses a drawn join before a foreign key, with its kind', () => {
    const sql = buildQuery(
      {
        ...base,
        columns: [col('customers', 'name'), col('orders', 'id')],
        joins: [{ from: { table: 'orders', column: 'note' }, to: { table: 'customers', column: 'email' }, kind: 'INNER' }],
      },
      [fk],
    );
    expect(sql).toBe('SELECT `customers`.`name`, `orders`.`id`\nFROM `customers`\nINNER JOIN `orders` ON `orders`.`note` = `customers`.`email`');
  });

  it('counts tables placed on the canvas even with no column picked', () => {
    const sql = buildQuery({ ...base, columns: [], tables: ['orders', 'customers'] }, [fk]);
    expect(sql).toBe('SELECT *\nFROM `orders`\nLEFT JOIN `customers` ON `orders`.`customer_id` = `customers`.`id`');
  });

  it('joins on every drawn pair between the same two tables', () => {
    const sql = buildQuery(
      {
        ...base,
        columns: [col('a', 'x'), col('b', 'y')],
        joins: [
          { from: { table: 'a', column: 'k1' }, to: { table: 'b', column: 'k1' }, kind: 'LEFT' },
          { from: { table: 'b', column: 'k2' }, to: { table: 'a', column: 'k2' }, kind: 'LEFT' },
        ],
      },
      [],
    );
    expect(sql).toContain('LEFT JOIN `b` ON `a`.`k1` = `b`.`k1` AND `b`.`k2` = `a`.`k2`');
  });
});

describe('visual canvas', () => {
  it('toggles a column into the first free slot and out again', async () => {
    const { toggleColumn, emptySpec } = await import('./qbe');
    const s = emptySpec();
    toggleColumn(s, 'orders', 'id');
    expect(s.columns[0]).toMatchObject({ table: 'orders', column: 'id', show: true });
    expect(s.columns).toHaveLength(3);
    toggleColumn(s, 'orders', 'status');
    expect(s.columns[1].column).toBe('status');
    toggleColumn(s, 'orders', 'id');
    expect(s.columns.map((c) => c.column)).toEqual(['status', '', '']);
  });

  it('removes a table with its columns, joins and position', async () => {
    const { removeTable, emptySpec } = await import('./qbe');
    const s = { ...emptySpec(), tables: ['a', 'b'], positions: { a: { x: 1, y: 1 }, b: { x: 2, y: 2 } } };
    s.columns = [col('a', 'x'), col('b', 'y')];
    s.joins = [{ from: { table: 'a', column: 'x' }, to: { table: 'b', column: 'y' }, kind: 'INNER' }];
    removeTable(s, 'a');
    expect(s.tables).toEqual(['b']);
    expect(s.columns.map((c) => c.table)).toEqual(['b']);
    expect(s.joins).toEqual([]);
    expect(Object.keys(s.positions)).toEqual(['b']);
  });
});

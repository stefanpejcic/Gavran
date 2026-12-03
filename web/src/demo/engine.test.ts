// SPDX-License-Identifier: GPL-3.0-or-later

import initSqlJs, { type SqlJsStatic } from 'sql.js';
import { beforeAll, describe, expect, it } from 'vitest';
import { insert, page, remove, update } from './browse';
import { alterTable, copyTable, createTable, dropTable, renameTable, truncateTable } from './ddl';
import { exportCSV, exportSQL, importCSV, importSQL } from './dump';
import { Engine } from './engine';
import { destructive, Session, splitStatements, toSQLite } from './query';
import { seed } from './seed';
import { exportRows } from './dump';
import { DemoServer } from './server';
import { readView, saveView } from './views';

let SQL: SqlJsStatic;
beforeAll(async () => {
  SQL = await initSqlJs();
});
const fresh = () => new Engine(SQL, seed(SQL));

describe('demo engine', () => {
  it('lists databases and tables like MySQL', () => {
    const e = fresh();
    expect(e.databases().map((d) => d.name)).toEqual(['library', 'shop', 'wordpress']);
    const t = e.tables('shop');
    expect(t.find((x) => x.name === 'order_totals')?.view).toBe(true);
    expect(t.find((x) => x.name === 'customers')?.rows).toBe(5);
  });

  it('describes structure with MySQL types, keys and foreign keys', () => {
    const s = fresh().structure('shop', 'orders');
    expect(s.columns.map((c) => c.type)).toEqual(['int unsigned', 'int unsigned', "enum('new','paid','shipped','cancelled')", 'datetime', 'text']);
    expect(s.key).toEqual(['id']);
    expect(s.columns[0].autoIncrement).toBe(true);
    expect(s.foreignKeys[0].refTable).toBe('customers');
    const items = fresh().structure('shop', 'order_items');
    expect(items.key).toEqual(['order_id', 'product_id']);
    expect(fresh().structure('shop', 'orders').triggers).toHaveLength(1);
  });

  it('pages, sorts and filters', () => {
    const e = fresh();
    const p = page(e, 'shop', 'customers', { limit: 2, sort: { column: 'name', desc: true } });
    expect(p.rows).toHaveLength(2);
    expect(p.total).toBe(5);
    expect(p.sql).toContain('ORDER BY `name` DESC, `id` LIMIT 2 OFFSET 0');
    const f = page(e, 'shop', 'customers', { filters: [{ column: 'city', op: 'null', value: '' }] });
    expect(f.total).toBe(1);
    const like = page(e, 'shop', 'customers', { filters: [{ column: 'email', op: 'contains', value: 'a_' }] });
    expect(like.total).toBe(0);
    const price = page(e, 'shop', 'products', { filters: [{ column: 'price', op: 'ge', value: '50' }] });
    expect(price.rows.map((r) => r[3])).toEqual(['59.00', '129.00']);
    expect(price.rows[0][5]).toBeNull();
    expect(page(e, 'shop', 'products', {}).rows[0][5]).toEqual({ hex: '89504e470d0a1a0a', size: 8 });
  });

  it('inserts, updates and deletes by key', () => {
    const e = fresh();
    const ins = insert(e, 'shop', 'customers', { email: 'x@example.com', name: "O'Brien" });
    expect(ins.affected).toBe(1);
    expect(ins.sql).toContain("'O\\'Brien'");
    const up = update(e, 'shop', 'customers', [String(ins.insertId)], { city: 'Kragujevac' });
    expect(up.sql).toContain('LIMIT 1');
    expect(() => insert(e, 'shop', 'customers', { email: 'x@example.com', name: 'dup' })).toThrow(/Duplicate/);
    expect(() => insert(e, 'shop', 'orders', { customer_id: 1, status: 'lost', placed_at: '2025-01-01' })).toThrow(/truncated/);
    expect(remove(e, 'shop', 'customers', [[String(ins.insertId)]]).affected).toBe(1);
    expect(() => update(e, 'shop', 'order_totals', ['1'], { customer: 'x' })).toThrow();
  });

  it('runs SQL with MySQL spellings', () => {
    const e = fresh();
    const s = new Session(e, 'shop');
    expect(s.run({ sql: 'SHOW TABLES', line: 1 }).rows).toHaveLength(6);
    expect(s.run({ sql: 'SELECT COUNT(*) AS n FROM `customers`', line: 1 }).rows).toEqual([['5']]);
    const created = s.run({ sql: "CREATE TABLE t (id INT AUTO_INCREMENT PRIMARY KEY, s ENUM('a','b') NOT NULL, note VARCHAR(20) COMMENT 'x') ENGINE=InnoDB DEFAULT CHARSET=utf8mb4", line: 1 });
    expect(created.error).toBeUndefined();
    expect(e.structure('shop', 't').columns[1].type).toBe("enum('a','b')");
    expect(s.run({ sql: 'USE library', line: 1 }).error).toBeUndefined();
    expect(s.run({ sql: 'SELECT title FROM books LIMIT 1, 1', line: 1 }).rows).toEqual([['Prokleta avlija']]);
    expect(s.run({ sql: 'SELECT * FROM nope', line: 1 }).error?.number).toBe(1146);
    expect(destructive('DELETE FROM t')).toBe(true);
    expect(destructive("DELETE FROM t WHERE a = 'WHERE'")).toBe(false);
    expect(destructive("UPDATE t SET a = 'WHERE'")).toBe(true);
    expect(splitStatements('SELECT 1;\n\nSELECT 2').map((x) => x.line)).toEqual([1, 3]);
    expect(toSQLite('CREATE TABLE a (id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY) ENGINE=InnoDB AUTO_INCREMENT=5')).not.toMatch(/AUTO_INCREMENT|ENGINE/);
  });

  it('changes structure by rebuilding, keeping the rows', () => {
    const e = fresh();
    const sql = alterTable(e, 'shop', 'customers', [
      { op: 'add_column', column: { name: 'phone', type: 'varchar(30)', nullable: true, default: null, autoIncrement: false }, position: { after: 'email' } },
      { op: 'change_column', name: 'city', column: { name: 'town', type: 'varchar(100)', nullable: true, default: null, autoIncrement: false } },
      { op: 'add_index', index: { name: 'idx_town', kind: 'index', columns: [{ column: 'town' }] } },
      { op: 'options', options: { comment: 'changed' } },
    ], false);
    expect(sql).toContain('ADD COLUMN `phone` varchar(30) NULL AFTER `email`');
    const s = e.structure('shop', 'customers');
    expect(s.columns.map((c) => c.name)).toEqual(['id', 'email', 'phone', 'name', 'town', 'created_at']);
    expect(s.options.comment).toBe('changed');
    expect(s.indexes.map((i) => i.name)).toContain('idx_town');
    expect(page(e, 'shop', 'customers', {}).total).toBe(5);
    expect(page(e, 'shop', 'customers', { sort: { column: 'id' } }).rows[0][4]).toBe('Beograd');
    expect(insert(e, 'shop', 'customers', { email: 'n@example.com', name: 'New' }).insertId).toBe(6);
    expect(() => alterTable(e, 'shop', 'customers', [{ op: 'add_column', column: { name: 'x', type: 'int; DROP', nullable: true, default: null, autoIncrement: false } }], true)).toThrow(/unknown type/);
  });

  it('creates, copies, renames, truncates and drops tables', () => {
    const e = fresh();
    createTable(e, 'shop', { name: 'notes', columns: [{ name: 'id', type: 'int', nullable: false, default: null, autoIncrement: true }, { name: 'body', type: 'text', nullable: true, default: null, autoIncrement: false }], indexes: [{ name: '', kind: 'primary', columns: [{ column: 'id' }] }] }, false);
    insert(e, 'shop', 'notes', { body: 'hello' });
    copyTable(e, 'shop', 'notes', 'library', 'notes2', true, false);
    expect(page(e, 'library', 'notes2', {}).rows).toEqual([['1', 'hello']]);
    renameTable(e, 'shop', 'notes', '', 'notes3', false);
    truncateTable(e, 'shop', 'notes3', false);
    expect(page(e, 'shop', 'notes3', {}).total).toBe(0);
    dropTable(e, 'shop', 'notes3', false);
    expect(e.tableNames('shop')).not.toContain('notes3');
  });

  it('exports and imports SQL and CSV', () => {
    const e = fresh();
    const dump = exportSQL(e, 'shop', [], { structure: true, data: true, drop: true });
    expect(dump).toContain("CREATE TABLE `orders`");
    expect(dump).toContain('-- Dump completed');
    e.createDatabase('copy');
    const r = importSQL(e, 'copy', dump);
    expect(r.error).toBeUndefined();
    expect(page(e, 'copy', 'order_items', {}).total).toBe(7);
    expect(e.structure('copy', 'orders').columns[2].type).toBe("enum('new','paid','shipped','cancelled')");
    expect(e.isView('copy', 'order_totals')).toBe(true);
    const csv = exportCSV(e, 'shop', 'customers');
    expect(csv.split('\n')[0]).toBe('id,email,name,city,created_at');
    expect(csv).toContain('\\N');
    e.run('copy', 'DELETE FROM customers');
    expect(importCSV(e, 'copy', 'customers', csv)).toEqual({ statements: 5 });
    const bad = importSQL(e, 'copy', 'SELECT 1;\n\nINSERT INTO nope VALUES (1);');
    expect(bad.error).toMatchObject({ statement: 2, line: 3, number: 1146 });
  });

  it('survives a save and load', () => {
    const e = fresh();
    insert(e, 'shop', 'customers', { email: 'keep@example.com', name: 'Kept' });
    const again = new Engine(SQL, e.dump());
    expect(page(again, 'shop', 'customers', {}).total).toBe(6);
    expect(again.structure('shop', 'orders').columns[2].type).toContain('enum');
  });
  it('ships a WordPress site that the editor can query', () => {
    const e = fresh();
    expect(e.tableNames('wordpress')).toContain('wp_posts');
    expect(e.structure('wordpress', 'wp_posts').columns[0].type).toBe('bigint unsigned');
    const s = new Session(e, 'wordpress');
    const r = s.run({ sql: "SELECT p.post_title, COUNT(c.comment_ID) AS n FROM wp_posts p LEFT JOIN wp_comments c ON c.comment_post_ID = p.ID AND c.comment_approved = '1' WHERE p.post_type = 'post' AND p.post_status = 'publish' GROUP BY p.ID ORDER BY n DESC LIMIT 1", line: 1 });
    expect(r.error).toBeUndefined();
    expect(r.rows?.[0]).toEqual(['How we roast: a light roast in twelve minutes', '2']);
    expect(page(e, 'wordpress', 'wp_options', { filters: [{ column: 'option_name', op: 'eq', value: 'blogname' }] }).rows[0][2]).toBe('Raven Roasters');
  });
  it('creates, reads and replaces views like the real server', () => {
    const e = fresh();
    expect(saveView(e, 'shop', { name: 'big', definition: 'SELECT id, title FROM products WHERE price > 50;', checkOption: 'cascaded' }, false, true)).toBe(
      'CREATE VIEW `shop`.`big` AS SELECT id, title FROM products WHERE price > 50 WITH CASCADED CHECK OPTION',
    );
    saveView(e, 'shop', { name: 'big', definition: 'SELECT id, title FROM products WHERE price > 50' }, false, false);
    expect(page(e, 'shop', 'big', {}).total).toBe(2);
    saveView(e, 'shop', { name: 'big', definition: 'SELECT id FROM products', security: 'invoker' }, true, false);
    expect(readView(e, 'shop', 'big')).toMatchObject({ definition: 'SELECT id FROM products', security: 'INVOKER', algorithm: 'UNDEFINED' });
    expect(page(e, 'shop', 'big', {}).total).toBe(5);
    expect(() => saveView(e, 'shop', { name: 'big', definition: 'SELECT nope FROM products' }, true, false)).toThrow(/nope/);
    expect(page(e, 'shop', 'big', {}).total).toBe(5);
    expect(readView(e, 'shop', 'order_totals').definition).toMatch(/^SELECT o\.id/);
    expect(() => readView(e, 'shop', 'orders')).toThrow();
  });
  it('searches every column of a table and of a database', () => {
    const e = fresh();
    expect(page(e, 'shop', 'customers', { search: 'novi' }).total).toBe(1);
    expect(page(e, 'shop', 'products', { search: '12.5' }).total).toBe(1);
    expect(page(e, 'shop', 'customers', { search: '50%' }).total).toBe(0);
    expect(page(e, 'shop', 'customers', { search: 'example', filters: [{ column: 'city', op: 'null', value: '' }] }).total).toBe(1);
  });
  it('suggests foreign key values with a label', async () => {
    const server = new DemoServer(fresh());
    const res = await server.handle(new Request('http://x/api/databases/shop/tables/orders/fk-values?column=customer_id&q=mar'));
    const body = await res.response.json();
    expect(body.display).toBe('email');
    expect(body.values).toEqual([{ value: '2', label: 'marko@example.com' }]);
    const byName = await (await server.handle(new Request('http://x/api/databases/shop/tables/orders/fk-values?column=customer_id&display=name'))).response.json();
    expect(byName.values[0]).toEqual({ value: '1', label: 'Ana Petrović' });
  });
  it('copies and renames a database', async () => {
    const e = fresh();
    const server = new DemoServer(e);
    const post = (path: string, body: unknown) => server.handle(new Request('http://x' + path, { method: 'POST', body: JSON.stringify(body) }));
    expect((await post('/api/databases/shop/copy', { name: 'shop2', data: true })).response.status).toBe(201);
    expect(page(e, 'shop2', 'orders', {}).total).toBe(6);
    expect(e.isView('shop2', 'order_totals')).toBe(true);
    expect((await post('/api/databases/shop2/copy', { name: 'shop3', data: true, rename: true })).response.status).toBe(201);
    expect(e.databases().map((d) => d.name)).toEqual(['library', 'shop', 'shop3', 'wordpress']);
  });
  it('exports a table as JSON and Markdown', () => {
    const e = fresh();
    const rows = JSON.parse(exportRows(e, 'library', 'books', 'json'));
    expect(rows[0]).toMatchObject({ id: 1, title: 'Na Drini ćuprija', tags: ['novel', 'history'] });
    const md = exportRows(e, 'shop', 'customers', 'md').split('\n');
    expect(md[0]).toBe('| id | email | name | city | created_at |');
    expect(md[1]).toBe('| ---: | --- | --- | --- | --- |');
    expect(md[6]).toContain('*NULL*');
  });
});

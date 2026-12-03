// SPDX-License-Identifier: GPL-3.0-or-later
// Made-up data for the demo: a small shop, a library and a WordPress site, with the odd values real databases hold.

import type { SqlJsStatic } from 'sql.js';
import { createTable, type ColumnDef } from './ddl';
import { Engine, sq, type DBState } from './engine';
import { seedWordPress } from './seed-wordpress';

const col = (name: string, type: string, o: Partial<ColumnDef> = {}): ColumnDef => ({ name, type, nullable: false, default: null, autoIncrement: false, ...o });
const id = col('id', 'int unsigned', { autoIncrement: true });
const pk = { name: '', kind: 'primary', columns: [{ column: 'id' }] };

function rows(e: Engine, db: string, table: string, cols: string[], data: unknown[][]) {
  for (const r of data) e.run(db, `INSERT INTO ${sq(table)} (${cols.map(sq).join(', ')}) VALUES (${cols.map(() => '?').join(', ')})`, r as never[]);
}

export function seed(SQL: SqlJsStatic): Record<string, DBState> {
  const e = new Engine(SQL, {});
  e.createDatabase('shop');
  createTable(e, 'shop', {
    name: 'customers',
    columns: [id, col('email', 'varchar(190)'), col('name', 'varchar(100)'), col('city', 'varchar(100)', { nullable: true, default: { kind: 'null', value: '' } }), col('created_at', 'datetime', { default: { kind: 'expression', value: 'CURRENT_TIMESTAMP' } })],
    indexes: [pk, { name: 'email', kind: 'unique', columns: [{ column: 'email' }] }],
    options: { engine: 'InnoDB', collation: 'utf8mb4_unicode_ci', comment: 'People who bought something' },
  }, false);
  rows(e, 'shop', 'customers', ['email', 'name', 'city', 'created_at'], [
    ['ana@example.com', 'Ana Petrović', 'Beograd', '2025-01-03 10:00:00'],
    ['marko@example.com', 'Marko Jovanović', 'Novi Sad', '2025-01-11 09:30:00'],
    ['jelena@example.com', 'Jelena Đorđević', 'Niš', '2025-02-20 18:15:00'],
    ['zoe@example.com', 'Zoë Müller', 'Zürich', '2025-03-02 08:00:00'],
    ['li@example.com', '李小龍', null, '2025-03-15 21:45:00'],
  ]);
  createTable(e, 'shop', {
    name: 'products',
    columns: [id, col('sku', 'varchar(32)'), col('title', 'varchar(200)'), col('price', 'decimal(10,2)'), col('stock', 'int', { default: { kind: 'value', value: '0' } }), col('photo', 'blob', { nullable: true, default: { kind: 'null', value: '' } })],
    indexes: [pk, { name: 'uq_sku', kind: 'unique', columns: [{ column: 'sku' }] }, { name: 'idx_title', kind: 'index', columns: [{ column: 'title' }] }],
    options: { engine: 'InnoDB', collation: 'utf8mb4_unicode_ci' },
  }, false);
  rows(e, 'shop', 'products', ['sku', 'title', 'price', 'stock', 'photo'], [
    ['RAV-01', 'Raven mug', 12.5, 140, new Uint8Array([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a])],
    ['RAV-02', 'Notebook, dotted', 7.99, 80, null],
    ['RAV-03', 'Fountain pen', 59, 12, null],
    ['RAV-04', 'Desk lamp', 34.9, 0, null],
    ['RAV-05', 'Mechanical keyboard', 129, 7, null],
  ]);
  createTable(e, 'shop', {
    name: 'orders',
    columns: [
      id,
      col('customer_id', 'int unsigned'),
      col('status', "enum('new','paid','shipped','cancelled')", { default: { kind: 'value', value: 'new' } }),
      col('placed_at', 'datetime'),
      col('note', 'text', { nullable: true, default: { kind: 'null', value: '' } }),
    ],
    indexes: [pk],
    foreignKeys: [{ name: 'fk_orders_customer', columns: ['customer_id'], refTable: 'customers', refColumns: ['id'], onDelete: 'RESTRICT' }],
    options: { engine: 'InnoDB', collation: 'utf8mb4_unicode_ci' },
  }, false);
  rows(e, 'shop', 'orders', ['customer_id', 'status', 'placed_at', 'note'], [
    [1, 'paid', '2025-04-01 12:00:00', null],
    [1, 'shipped', '2025-04-15 14:20:00', 'Leave at the door'],
    [2, 'new', '2025-05-02 09:00:00', null],
    [3, 'cancelled', '2025-05-03 18:30:00', 'Changed mind'],
    [4, 'paid', '2025-05-10 07:45:00', null],
    [5, 'paid', '2025-05-12 16:05:00', '请在周末送货'],
  ]);
  createTable(e, 'shop', {
    name: 'order_items',
    columns: [col('order_id', 'int unsigned'), col('product_id', 'int unsigned'), col('quantity', 'smallint unsigned', { default: { kind: 'value', value: '1' } }), col('unit_price', 'decimal(10,2)')],
    indexes: [{ name: '', kind: 'primary', columns: [{ column: 'order_id' }, { column: 'product_id' }] }],
    foreignKeys: [
      { name: 'fk_items_order', columns: ['order_id'], refTable: 'orders', refColumns: ['id'] },
      { name: 'fk_items_product', columns: ['product_id'], refTable: 'products', refColumns: ['id'] },
    ],
    options: { engine: 'InnoDB', collation: 'utf8mb4_unicode_ci' },
  }, false);
  rows(e, 'shop', 'order_items', ['order_id', 'product_id', 'quantity', 'unit_price'], [
    [1, 1, 2, 12.5], [1, 3, 1, 59], [2, 2, 3, 7.99], [3, 5, 1, 129], [4, 4, 1, 34.9], [5, 1, 4, 12.5], [6, 2, 10, 7.99],
  ]);
  createTable(e, 'shop', {
    name: 'audit_log',
    columns: [id, col('message', 'varchar(255)'), col('at', 'timestamp', { default: { kind: 'expression', value: 'CURRENT_TIMESTAMP' } })],
    indexes: [pk],
    options: { engine: 'InnoDB', collation: 'utf8mb4_unicode_ci' },
  }, false);
  e.run('shop', `CREATE VIEW order_totals AS SELECT o.id AS order_id, c.name AS customer, SUM(i.quantity * i.unit_price) AS total
    FROM orders o JOIN customers c ON c.id = o.customer_id JOIN order_items i ON i.order_id = o.id GROUP BY o.id`);
  e.run('shop', `CREATE TRIGGER trg_orders_status AFTER UPDATE OF status ON orders BEGIN
    INSERT INTO audit_log (message) VALUES ('order ' || NEW.id || ' is now ' || NEW.status); END`);

  e.createDatabase('library');
  createTable(e, 'library', {
    name: 'authors',
    columns: [id, col('name', 'varchar(120)'), col('born', 'year', { nullable: true, default: { kind: 'null', value: '' } }), col('country', 'char(2)', { nullable: true, default: { kind: 'null', value: '' } })],
    indexes: [pk],
    options: { engine: 'InnoDB', collation: 'utf8mb4_0900_ai_ci' },
  }, false);
  rows(e, 'library', 'authors', ['name', 'born', 'country'], [
    ['Ivo Andrić', 1892, 'RS'], ['Danilo Kiš', 1935, 'RS'], ['Edgar Allan Poe', 1809, 'US'], ['Wisława Szymborska', 1923, 'PL'], ['Haruki Murakami', 1949, 'JP'],
  ]);
  createTable(e, 'library', {
    name: 'books',
    columns: [id, col('author_id', 'int unsigned'), col('title', 'varchar(255)'), col('published', 'year'), col('pages', 'smallint unsigned', { nullable: true, default: { kind: 'null', value: '' } }), col('tags', 'json', { nullable: true, default: { kind: 'null', value: '' } })],
    indexes: [pk, { name: 'idx_author', kind: 'index', columns: [{ column: 'author_id' }] }],
    foreignKeys: [{ name: 'fk_books_author', columns: ['author_id'], refTable: 'authors', refColumns: ['id'] }],
    options: { engine: 'InnoDB', collation: 'utf8mb4_0900_ai_ci', comment: 'One row per edition' },
  }, false);
  rows(e, 'library', 'books', ['author_id', 'title', 'published', 'pages', 'tags'], [
    [1, 'Na Drini ćuprija', 1945, 314, '["novel","history"]'],
    [1, 'Prokleta avlija', 1954, 128, '["novel"]'],
    [2, 'Grobnica za Borisa Davidoviča', 1976, 160, '["stories"]'],
    [3, 'The Raven and Other Poems', 1845, 91, '["poetry"]'],
    [4, 'View with a Grain of Sand', 1995, 216, '["poetry"]'],
    [5, 'Kafka on the Shore', 2002, 505, '["novel","magic realism"]'],
    [5, 'Norwegian Wood', 1987, 296, null],
  ]);
  seedWordPress(e);
  return e.dump();
}

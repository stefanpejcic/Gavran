// SPDX-License-Identifier: GPL-3.0-or-later
// Paged rows and keyed edits for the demo, answering like the Go browse endpoints.

import type { SqlValue } from 'sql.js';
import { DemoError, type Cell, type Column, type Engine, q, quoteValue, sq, sqliteError } from './engine';

interface Filter {
  column: string;
  op: string;
  value: string;
}

export interface PageRequest {
  offset?: number;
  limit?: number;
  sort?: { column: string; desc?: boolean } | null;
  filters?: Filter[];
  search?: string;
}

const like = (s: string) => s.replace(/[\\%_]/g, (m) => '\\' + m);

function bad(msg: string): DemoError {
  return new DemoError(400, 'browse.invalid', msg);
}

function col(cols: Column[], name: string): Column {
  const c = cols.find((x) => x.name === name);
  if (!c) throw bad(`unknown column "${name}"`);
  return c;
}

// where builds the condition twice: placeholders for SQLite, inlined values for the SQL shown to the user
function where(e: Engine, cols: Column[], filters: Filter[]) {
  const sql: string[] = [];
  const shown: string[] = [];
  const args: SqlValue[] = [];
  for (const f of filters) {
    const c = col(cols, f.column);
    const n = sq(c.name);
    const m = q(c.name);
    const add = (s: string, d: string, ...a: SqlValue[]) => {
      sql.push(s);
      shown.push(d);
      args.push(...a);
    };
    const val = (v: string) => (c.kind === 'number' && v.trim() !== '' && !isNaN(Number(v)) ? Number(v) : v);
    switch (f.op) {
      case 'eq':
      case 'ne':
      case 'lt':
      case 'gt':
      case 'le':
      case 'ge': {
        const op = { eq: '=', ne: '!=', lt: '<', gt: '>', le: '<=', ge: '>=' }[f.op];
        const v = c.kind === 'binary' ? e.writeValue(c, f.value) : val(f.value);
        add(`${n} ${op} ?`, `${m} ${op} ${quoteValue(f.value)}`, v);
        break;
      }
      case 'contains':
      case 'not_contains':
      case 'starts':
      case 'ends': {
        const p = f.op === 'starts' ? like(f.value) + '%' : f.op === 'ends' ? '%' + like(f.value) : '%' + like(f.value) + '%';
        const not = f.op === 'not_contains' ? 'NOT ' : '';
        add(`${n} ${not}LIKE ? ESCAPE '\\'`, `${m} ${not}LIKE ${quoteValue(p)}`, p);
        break;
      }
      case 'like':
      case 'not_like': {
        const not = f.op === 'not_like' ? 'NOT ' : '';
        add(`${n} ${not}LIKE ? ESCAPE '\\'`, `${m} ${not}LIKE ${quoteValue(f.value)}`, f.value);
        break;
      }
      case 'null':
        add(`${n} IS NULL`, `${m} IS NULL`);
        break;
      case 'not_null':
        add(`${n} IS NOT NULL`, `${m} IS NOT NULL`);
        break;
      default:
        throw bad(`unknown filter "${f.op}"`);
    }
  }
  return { sql: sql.length ? ' WHERE ' + sql.join(' AND ') : '', shown: shown.length ? ' WHERE ' + shown.join(' AND ') : '', args, sqlParts: sql, shownParts: shown };
}

// searchWhere matches the Go SearchWhere: any column but binary and spatial ones contains the text
export function searchWhere(cols: Column[], term: string) {
  const p = '%' + like(term) + '%';
  const use = cols.filter((c) => c.kind !== 'binary' && c.kind !== 'spatial');
  if (!use.length) return null;
  return {
    sql: '(' + use.map((c) => `CAST(${sq(c.name)} AS TEXT) LIKE ? ESCAPE '\\'`).join(' OR ') + ')',
    shown: '(' + use.map((c) => (['text', 'enum', 'set'].includes(c.kind) ? `${q(c.name)} LIKE ?` : `CAST(${q(c.name)} AS CHAR) LIKE ?`)).join(' OR ') + ')',
    args: use.map(() => p),
  };
}

export function page(e: Engine, db: string, table: string, req: PageRequest, maxRows = 1000) {
  const start = performance.now();
  const cols = e.columns(db, table);
  const key = e.key(db, table);
  const limit = Math.min(Math.max(1, req.limit || 50), maxRows);
  const offset = Math.max(0, req.offset || 0);
  const w = where(e, cols, req.filters ?? []);
  if (req.search) {
    const s = searchWhere(cols, req.search);
    w.sqlParts.push(s ? s.sql : '0');
    w.shownParts.push(s ? s.shown.replaceAll('?', quoteValue('%' + like(req.search) + '%')) : 'FALSE');
    if (s) w.args.push(...s.args);
    w.sql = ' WHERE ' + w.sqlParts.join(' AND ');
    w.shown = ' WHERE ' + w.shownParts.join(' AND ');
  }
  const order: string[] = [];
  const orderShown: string[] = [];
  if (req.sort) {
    const c = col(cols, req.sort.column);
    order.push(sq(c.name) + (req.sort.desc ? ' DESC' : ''));
    orderShown.push(q(c.name) + (req.sort.desc ? ' DESC' : ''));
  }
  for (const k of key ?? []) {
    if (req.sort?.column !== k) {
      order.push(sq(k));
      orderShown.push(q(k));
    }
  }
  const orderSQL = order.length ? ' ORDER BY ' + order.join(', ') : '';
  const list = cols.map((c) => sq(c.name)).join(', ');
  let res;
  try {
    res = e.exec(db, `SELECT ${list} FROM ${sq(table)}${w.sql}${orderSQL} LIMIT ? OFFSET ?`, [...w.args, limit, offset]);
  } catch (err) {
    throw sqliteError(err);
  }
  const rows: Cell[][] = res.values.map((r) => r.map((v, i) => e.cell(cols[i], v)));
  const keys = key ? res.values.map((r) => key.map((k) => e.cell(cols[cols.findIndex((c) => c.name === k)], r[cols.findIndex((c) => c.name === k)]))) : [];
  const total = Number(e.exec(db, `SELECT COUNT(*) FROM ${sq(table)}${w.sql}`, w.args).values[0][0]);
  const shownSQL = `SELECT ${cols.map((c) => q(c.name)).join(', ')} FROM ${q(db)}.${q(table)}${w.shown}${orderShown.length ? ' ORDER BY ' + orderShown.join(', ') : ''} LIMIT ${limit} OFFSET ${offset}`;
  return { rows, keys, total, exact: true, sql: shownSQL, ms: Math.round(performance.now() - start) };
}

function keyWhere(e: Engine, db: string, table: string, cols: Column[], keyVals: unknown[]) {
  const key = e.key(db, table);
  if (!key) throw new DemoError(409, 'browse.read_only');
  if (!Array.isArray(keyVals) || keyVals.length !== key.length) throw bad(`key needs ${key.length} values`);
  const args: SqlValue[] = [];
  const shown: string[] = [];
  const sql = key.map((k, i) => {
    const c = col(cols, k);
    if (keyVals[i] === null) throw bad(`key value for "${k}" is missing`);
    const v = e.writeValue(c, keyVals[i]);
    args.push(v);
    shown.push(`${q(k)} = ${quoteValue(v)}`);
    return `${sq(k)} = ?`;
  });
  return { sql: sql.join(' AND '), shown: shown.join(' AND '), args };
}

function writable(cols: Column[], values: Record<string, unknown>) {
  return Object.keys(values).map((name) => col(cols, name));
}

export function insert(e: Engine, db: string, table: string, values: Record<string, unknown>) {
  if (e.isView(db, table)) throw new DemoError(409, 'browse.read_only');
  const cols = e.columns(db, table);
  const used = writable(cols, values);
  const args = used.map((c) => e.writeValue(c, values[c.name]));
  const sql = used.length
    ? `INSERT INTO ${sq(table)} (${used.map((c) => sq(c.name)).join(', ')}) VALUES (${used.map(() => '?').join(', ')})`
    : `INSERT INTO ${sq(table)} DEFAULT VALUES`;
  const affected = e.run(db, sql, args);
  const insertId = Number(e.exec(db, 'SELECT last_insert_rowid()').values[0][0]);
  return {
    sql: `INSERT INTO ${q(db)}.${q(table)} (${used.map((c) => q(c.name)).join(', ')}) VALUES (${args.map(quoteValue).join(', ')})`,
    affected,
    insertId,
  };
}

export function update(e: Engine, db: string, table: string, key: unknown[], values: Record<string, unknown>) {
  const cols = e.columns(db, table);
  const w = keyWhere(e, db, table, cols, key);
  const used = writable(cols, values);
  if (!used.length) throw bad('nothing to change');
  const args = used.map((c) => e.writeValue(c, values[c.name]));
  const affected = e.run(db, `UPDATE ${sq(table)} SET ${used.map((c) => sq(c.name) + ' = ?').join(', ')} WHERE ${w.sql}`, [...args, ...w.args]);
  return {
    sql: `UPDATE ${q(db)}.${q(table)} SET ${used.map((c, i) => `${q(c.name)} = ${quoteValue(args[i])}`).join(', ')} WHERE ${w.shown} LIMIT 1`,
    affected,
  };
}

export function remove(e: Engine, db: string, table: string, keys: unknown[][]) {
  if (!Array.isArray(keys) || keys.length === 0) throw new DemoError(400, 'request.invalid');
  const cols = e.columns(db, table);
  let affected = 0;
  const shown: string[] = [];
  e.run(db, 'SAVEPOINT del');
  try {
    for (const k of keys) {
      const w = keyWhere(e, db, table, cols, k);
      affected += e.run(db, `DELETE FROM ${sq(table)} WHERE ${w.sql}`, w.args);
      shown.push(`DELETE FROM ${q(db)}.${q(table)} WHERE ${w.shown} LIMIT 1`);
    }
    e.run(db, 'RELEASE del');
  } catch (err) {
    e.run(db, 'ROLLBACK TO del');
    e.run(db, 'RELEASE del');
    throw err;
  }
  return { sql: shown.length > 1 ? shown.join(';\n') + ';' : shown[0], affected };
}

export function value(e: Engine, db: string, table: string, key: unknown[], column: string): { data: Uint8Array | string; binary: boolean } {
  const cols = e.columns(db, table);
  const c = col(cols, column);
  const w = keyWhere(e, db, table, cols, key);
  const r = e.exec(db, `SELECT ${sq(c.name)} FROM ${sq(table)} WHERE ${w.sql} LIMIT 1`, w.args).values[0];
  if (!r) throw new DemoError(404, 'browse.row_not_found');
  const v = r[0];
  if (v instanceof Uint8Array) return { data: v, binary: true };
  return { data: v === null ? '' : String(v), binary: false };
}

// SPDX-License-Identifier: GPL-3.0-or-later
// The demo's database server: SQLite (sql.js) underneath, with the MySQL types, comments and options
// SQLite has no room for kept beside it, so the real interface sees something that looks like MySQL.

import type { Database, SqlJsStatic, SqlValue } from 'sql.js';

export interface ColMeta {
  type: string;
  comment?: string;
  autoIncrement?: boolean;
  collation?: string;
  onUpdateNow?: boolean;
}

export interface FKMeta {
  name: string;
  columns: string[];
  refTable: string;
  refColumns: string[];
}

export interface TableMeta {
  engine: string;
  collation: string;
  comment: string;
  columns: Record<string, ColMeta>;
  foreignKeys: FKMeta[];
  // a view keeps the SELECT as typed and the options SQLite has no place for
  view?: { definition: string; algorithm: string; security: string; checkOption: string };
}

export interface DBState {
  meta: Record<string, TableMeta>;
  data: Uint8Array;
}

export type Cell = null | string | { hex: string; size: number } | { text: string; length: number };

export class DemoError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    message = '',
    readonly number = 0,
  ) {
    super(message || code);
  }
}

export const q = (name: string) => '`' + name.replaceAll('`', '``') + '`';
// SQLite takes double quotes for names; backticks work too, but doubling them is MySQL's rule only
export const sq = (name: string) => '"' + name.replaceAll('"', '""') + '"';

export function quoteValue(v: unknown): string {
  if (v === null || v === undefined) return 'NULL';
  if (typeof v === 'number') return String(v);
  if (v instanceof Uint8Array) return '0x' + toHex(v).toUpperCase();
  return "'" + String(v).replace(/[\\']/g, (m) => '\\' + m).replace(/\n/g, '\\n') + "'";
}

export function toHex(b: Uint8Array): string {
  return Array.from(b, (x) => x.toString(16).padStart(2, '0')).join('');
}

function fromHex(s: string): Uint8Array {
  const h = s.replace(/^0x/i, '');
  if (!/^([0-9a-f]{2})*$/i.test(h)) throw new DemoError(400, 'browse.invalid', 'takes hexadecimal');
  const out = new Uint8Array(h.length / 2);
  for (let i = 0; i < out.length; i++) out[i] = parseInt(h.slice(i * 2, i * 2 + 2), 16);
  return out;
}

export function kindOf(type: string): string {
  const t = type.toLowerCase().split(/[ (]/)[0];
  if (['tinyint', 'smallint', 'mediumint', 'int', 'integer', 'bigint', 'decimal', 'numeric', 'float', 'double', 'real'].includes(t)) return 'number';
  if (['binary', 'varbinary', 'tinyblob', 'blob', 'mediumblob', 'longblob'].includes(t)) return 'binary';
  if (['date', 'datetime', 'timestamp', 'time', 'year'].includes(t)) return 'date';
  if (t === 'json') return 'json';
  if (t === 'enum') return 'enum';
  if (t === 'set') return 'set';
  if (t === 'bit') return 'bit';
  return 'text';
}

// sqliteType is the affinity a MySQL type gets, so numbers sort as numbers
export function sqliteType(type: string): string {
  const k = kindOf(type);
  const base = type.toLowerCase().split(/[ (]/)[0];
  if (k === 'number') return ['decimal', 'numeric', 'float', 'double', 'real'].includes(base) ? 'NUMERIC' : 'INTEGER';
  if (k === 'binary') return 'BLOB';
  return 'TEXT';
}

const SYSTEM_DBS = ['information_schema', 'mysql', 'performance_schema', 'sys'];

export interface Column {
  name: string;
  type: string;
  dataType: string;
  nullable: boolean;
  default: string | null;
  key: string;
  extra: string;
  generated: boolean;
  autoIncrement: boolean;
  collation: string;
  comment: string;
  kind: string;
}

export class Engine {
  private dbs = new Map<string, { db: Database; meta: Record<string, TableMeta> }>();
  dirty = new Set<string>();

  constructor(
    private SQL: SqlJsStatic,
    state: Record<string, DBState>,
  ) {
    for (const [name, s] of Object.entries(state)) this.dbs.set(name, { db: new SQL.Database(s.data), meta: s.meta });
  }

  // state for storage: every database's file and its metadata
  dump(): Record<string, DBState> {
    const out: Record<string, DBState> = {};
    for (const [name, d] of this.dbs) out[name] = { meta: d.meta, data: d.db.export() };
    return out;
  }

  get(db: string) {
    const d = this.dbs.get(db);
    if (!d) throw new DemoError(422, 'db.error', `Unknown database '${db}'`, 1049);
    return d;
  }

  databases() {
    return [...this.dbs.keys()].sort().map((name) => {
      const tables = this.tableNames(name);
      return { name, tables: tables.length, size: tables.length * 16384 + this.get(name).db.export().length };
    });
  }

  createDatabase(name: string) {
    if (!name || name.length > 64 || SYSTEM_DBS.includes(name.toLowerCase())) throw new DemoError(400, 'schema.invalid_name');
    if (this.dbs.has(name)) throw new DemoError(422, 'db.error', `Can't create database '${name}'; database exists`, 1007);
    this.dbs.set(name, { db: new this.SQL.Database(), meta: {} });
    this.dirty.add(name);
  }

  dropDatabase(name: string) {
    this.get(name);
    this.dbs.get(name)!.db.close();
    this.dbs.delete(name);
    this.dirty.add(name);
  }

  exec(db: string, sql: string, params: SqlValue[] = []): { columns: string[]; values: SqlValue[][] } {
    const res = this.get(db).db.exec(sql, params);
    return res[0] ?? { columns: [], values: [] };
  }

  run(db: string, sql: string, params: SqlValue[] = []): number {
    const d = this.get(db).db;
    try {
      d.run(sql, params);
    } catch (e) {
      throw sqliteError(e);
    }
    this.dirty.add(db);
    return d.getRowsModified();
  }

  tableNames(db: string, withViews = true): string[] {
    const r = this.exec(db, `SELECT name FROM sqlite_master WHERE type IN (${withViews ? "'table','view'" : "'table'"}) AND name NOT LIKE 'sqlite_%' ORDER BY name`);
    return r.values.map((v) => String(v[0]));
  }

  isView(db: string, table: string): boolean {
    return this.exec(db, "SELECT 1 FROM sqlite_master WHERE type = 'view' AND name = ?", [table]).values.length > 0;
  }

  meta(db: string, table: string): TableMeta {
    const d = this.get(db);
    d.meta[table] ??= { engine: 'InnoDB', collation: 'utf8mb4_0900_ai_ci', comment: '', columns: {}, foreignKeys: [] };
    return d.meta[table];
  }

  tables(db: string) {
    return this.tableNames(db).map((name) => {
      const view = this.isView(db, name);
      const m = this.meta(db, name);
      const rows = view ? null : Number(this.exec(db, `SELECT COUNT(*) FROM ${sq(name)}`).values[0][0]);
      return {
        name,
        view,
        engine: view ? '' : m.engine,
        rows,
        dataSize: view ? 0 : 16384 + (rows ?? 0) * 96,
        indexSize: view ? 0 : this.indexes(db, name).length * 16384,
        collation: view ? '' : m.collation,
        comment: view ? 'VIEW' : m.comment,
      };
    });
  }

  columns(db: string, table: string): Column[] {
    const info = this.exec(db, `PRAGMA table_info(${sq(table)})`);
    if (info.values.length === 0) throw new DemoError(404, 'schema.table_not_found');
    const m = this.meta(db, table);
    const pk = info.values.filter((v) => Number(v[5]) > 0);
    const uniques = this.indexes(db, table).filter((i) => i.unique && !i.primary && i.columns.length === 1).map((i) => i.columns[0]);
    const multi = this.indexes(db, table).filter((i) => !i.unique).map((i) => i.columns[0]);
    return info.values.map((v) => {
      const name = String(v[1]);
      const cm = m.columns[name] ?? { type: String(v[2] || 'text').toLowerCase() };
      const type = cm.type;
      const dflt = v[4] === null ? null : unquoteDefault(String(v[4]));
      const isPK = Number(v[5]) > 0;
      const auto = !!cm.autoIncrement || (isPK && pk.length === 1 && /int/i.test(type) && /autoincrement/i.test(this.createSQL(db, table)));
      const extras = [auto ? 'auto_increment' : '', dflt !== null && /^current_timestamp/i.test(dflt) ? 'DEFAULT_GENERATED' : '', cm.onUpdateNow ? 'on update CURRENT_TIMESTAMP' : '']
        .filter(Boolean)
        .join(' ');
      return {
        name,
        type,
        dataType: type.toLowerCase().split(/[ (]/)[0],
        nullable: Number(v[3]) === 0 && !isPK,
        default: dflt,
        key: isPK ? 'PRI' : uniques.includes(name) ? 'UNI' : multi.includes(name) ? 'MUL' : '',
        extra: extras,
        generated: false,
        autoIncrement: auto,
        collation: kindOf(type) === 'text' || kindOf(type) === 'enum' || kindOf(type) === 'set' ? (cm.collation ?? m.collation) : '',
        comment: cm.comment ?? '',
        kind: kindOf(type),
      };
    });
  }

  createSQL(db: string, table: string): string {
    return String(this.exec(db, 'SELECT sql FROM sqlite_master WHERE name = ?', [table]).values[0]?.[0] ?? '');
  }

  indexes(db: string, table: string) {
    const out: { name: string; unique: boolean; primary: boolean; type: string; columns: string[] }[] = [];
    const info = this.exec(db, `PRAGMA table_info(${sq(table)})`).values;
    const pk = info.filter((v) => Number(v[5]) > 0).sort((a, b) => Number(a[5]) - Number(b[5])).map((v) => String(v[1]));
    if (pk.length) out.push({ name: 'PRIMARY', unique: true, primary: true, type: 'BTREE', columns: pk });
    for (const v of this.exec(db, `PRAGMA index_list(${sq(table)})`).values) {
      const name = String(v[1]);
      if (String(v[3]) === 'pk') continue;
      const cols = this.exec(db, `PRAGMA index_info(${sq(name)})`).values.map((c) => String(c[2]));
      const shown = name.startsWith(table + '.') ? name.slice(table.length + 1) : name;
      out.push({ name: shown.replace(/^sqlite_autoindex_.*/, cols[0] ?? name), unique: Number(v[2]) === 1, primary: false, type: 'BTREE', columns: cols });
    }
    return out;
  }

  // the row key: the primary key, else a unique key over NOT NULL columns, like the real server
  key(db: string, table: string): string[] | null {
    if (this.isView(db, table)) return null;
    const cols = this.columns(db, table);
    const idx = this.indexes(db, table);
    const pk = idx.find((i) => i.primary);
    if (pk) return pk.columns;
    for (const i of idx) {
      if (i.unique && i.columns.every((c) => cols.find((x) => x.name === c && !x.nullable && !['text', 'binary'].includes(x.kind)))) return i.columns;
    }
    return null;
  }

  structure(db: string, table: string) {
    const columns = this.columns(db, table);
    const m = this.meta(db, table);
    const view = this.isView(db, table);
    const fks = m.foreignKeys.map((f) => ({ name: f.name, columns: f.columns, refSchema: db, refTable: f.refTable, refColumns: f.refColumns }));
    const triggers = this.exec(db, "SELECT name, sql FROM sqlite_master WHERE type = 'trigger' AND tbl_name = ?", [table]).values.map((v) => {
      const s = String(v[1]);
      const m2 = /\b(BEFORE|AFTER)\s+(INSERT|UPDATE|DELETE)\b/i.exec(s);
      return { name: String(v[0]), timing: (m2?.[1] ?? 'AFTER').toUpperCase(), event: (m2?.[2] ?? 'UPDATE').toUpperCase(), statement: s.replace(/^[\s\S]*?\bBEGIN\b/i, 'BEGIN') };
    });
    return {
      columns,
      indexes: view ? [] : this.indexes(db, table),
      foreignKeys: fks,
      triggers,
      key: this.key(db, table),
      view,
      definitions: columns.map((c) => ({
        name: c.name,
        type: c.type,
        nullable: c.nullable,
        default: c.default === null ? (c.nullable ? { kind: 'null', value: '' } : null) : { kind: /^current_timestamp/i.test(c.default) ? 'expression' : 'value', value: c.default },
        autoIncrement: c.autoIncrement,
        onUpdateNow: c.extra.includes('on update'),
        collation: c.collation,
        comment: c.comment,
        generated: null,
      })),
      options: { engine: view ? '' : m.engine, collation: m.collation, comment: m.comment },
    };
  }

  // cell turns a stored value into what the grid shows: numbers as text, decimals with their scale, bytes as hex
  cell(c: Column, v: SqlValue): Cell {
    if (v === null) return null;
    if (v instanceof Uint8Array) return { hex: toHex(v.slice(0, 64)), size: v.length };
    if (typeof v === 'number') {
      const scale = /^(decimal|numeric)\(\d+,\s*(\d+)\)/i.exec(c.type)?.[2];
      return scale !== undefined ? v.toFixed(Number(scale)) : String(v);
    }
    const s = String(v);
    return s.length > 1000 ? { text: s.slice(0, 1000), length: s.length } : s;
  }

  // writeValue turns what the grid sends back into a value for the column
  writeValue(c: Column, v: unknown): SqlValue {
    if (v === null || v === undefined) return null;
    if (c.kind === 'binary') {
      const s = typeof v === 'object' ? String((v as { hex?: string }).hex ?? '') : String(v);
      return fromHex(s);
    }
    if (c.kind === 'number') {
      const s = String(v).trim();
      if (s === '' || isNaN(Number(s))) throw new DemoError(422, 'db.error', `Incorrect ${c.dataType} value: '${s}' for column '${c.name}'`, 1366);
      return Number(s);
    }
    if (c.kind === 'enum') {
      const options = enumOptions(c.type);
      if (!options.includes(String(v))) throw new DemoError(422, 'db.error', `Data truncated for column '${c.name}'`, 1265);
    }
    return String(v);
  }
}

export function enumOptions(type: string): string[] {
  const m = /^(?:enum|set)\((.*)\)$/is.exec(type.trim());
  if (!m) return [];
  return [...m[1].matchAll(/'((?:[^']|'')*)'/g)].map((x) => x[1].replaceAll("''", "'"));
}

function unquoteDefault(s: string): string {
  if (/^'.*'$/s.test(s)) return s.slice(1, -1).replaceAll("''", "'");
  return s;
}

// sqliteError maps SQLite's messages onto MySQL errors with the numbers people know
export function sqliteError(e: unknown): DemoError {
  const msg = e instanceof Error ? e.message : String(e);
  let m: RegExpExecArray | null;
  if ((m = /UNIQUE constraint failed: (.+)/.exec(msg))) return new DemoError(422, 'db.error', `Duplicate entry for key '${m[1]}'`, 1062);
  if ((m = /no such table: (.+)/.exec(msg))) return new DemoError(422, 'db.error', `Table '${m[1]}' doesn't exist`, 1146);
  if ((m = /no such column: (.+)/.exec(msg))) return new DemoError(422, 'db.error', `Unknown column '${m[1]}' in 'field list'`, 1054);
  if ((m = /NOT NULL constraint failed: \w+\.(.+)/.exec(msg))) return new DemoError(422, 'db.error', `Column '${m[1]}' cannot be null`, 1048);
  if (/FOREIGN KEY constraint failed/.test(msg)) return new DemoError(422, 'db.error', 'Cannot add or update a child row: a foreign key constraint fails', 1452);
  if ((m = /table (.+) already exists/.exec(msg))) return new DemoError(422, 'db.error', `Table '${m[1]}' already exists`, 1050);
  if (/syntax error/.test(msg)) return new DemoError(422, 'db.error', `You have an error in your SQL syntax; ${msg}`, 1064);
  return new DemoError(422, 'db.error', msg, 1105);
}

// SPDX-License-Identifier: GPL-3.0-or-later
// The SQL editor of the demo: MySQL statements are translated where SQLite says it differently,
// and SHOW, USE and DESCRIBE are answered from the catalog.

import type { SqlValue } from 'sql.js';
import { statementRanges } from '../lib/statements';
import { DemoError, type Engine, kindOf, sqliteError, sqliteType } from './engine';

export interface Result {
  sql: string;
  line: number;
  columns?: { name: string; type: string }[];
  rows?: unknown[][];
  truncated?: boolean;
  affected?: number;
  insertId?: number;
  warnings?: number;
  ms: number;
  error?: { number: number; message: string };
}

const RETURNS_ROWS = /^\s*(\(|select|with|values|show|desc|describe|explain|pragma|table)\b/i;

function firstWord(s: string): string {
  return (/^\s*([a-z]+)/i.exec(stripComments(s))?.[1] ?? '').toUpperCase();
}

function stripComments(s: string): string {
  return s.replace(/^(\s*(--[^\n]*\n|#[^\n]*\n|\/\*(?!!)[\s\S]*?\*\/))*/g, '');
}

// destructive matches the real server's rule: DROP, TRUNCATE, and DELETE or UPDATE without WHERE
export function destructive(s: string): boolean {
  const w = firstWord(s);
  if (w === 'DROP' || w === 'TRUNCATE') return true;
  if (w === 'DELETE' || w === 'UPDATE') return !/\bWHERE\b/i.test(s.replace(/'(?:[^'\\]|\\.)*'|"(?:[^"\\]|\\.)*"|`[^`]*`/g, ''));
  return false;
}

export function splitStatements(sql: string): { sql: string; line: number }[] {
  return statementRanges(sql)
    .map((r) => ({ sql: sql.slice(r.from, r.to), line: sql.slice(0, r.from).split('\n').length }))
    // a comment alone is not a statement
    .filter((st) => stripComments(st.sql + '\n').trim() !== '');
}

// toSQLite rewrites the MySQL spellings SQLite does not take; anything else is passed on as typed
export function toSQLite(sql: string): string {
  let s = stripComments(sql).replace(/\/\*!\d*\s*([\s\S]*?)\*\//g, '$1');
  s = s.replace(/\b(INT|INTEGER|BIGINT|SMALLINT|TINYINT|MEDIUMINT)(\(\d+\))?(\s+UNSIGNED)?(\s+NOT\s+NULL)?\s+AUTO_INCREMENT(\s+PRIMARY\s+KEY)?/gi, (_m, _t, _w, _u, _nn, pk) =>
    pk ? 'INTEGER PRIMARY KEY AUTOINCREMENT' : 'INTEGER',
  );
  s = s.replace(/\bAUTO_INCREMENT\s*=\s*\d+/gi, '').replace(/\bAUTO_INCREMENT\b/gi, '');
  s = s.replace(/\b(ENUM|SET)\s*\((?:[^()']|'(?:[^']|'')*')*\)/gi, 'TEXT');
  s = s.replace(/\b(DEFAULT\s+)?(CHARACTER\s+SET|CHARSET)\s*=?\s*\w+/gi, '').replace(/\bCOLLATE\s*=?\s*\w+/gi, '');
  s = s.replace(/\bENGINE\s*=\s*\w+/gi, '').replace(/\)\s*COMMENT\s*=?\s*'(?:[^'\\]|\\.|'')*'\s*$/i, ')');
  s = s.replace(/\s+COMMENT\s+'(?:[^'\\]|\\.|'')*'/gi, '');
  s = s.replace(/\bON\s+UPDATE\s+CURRENT_TIMESTAMP(\(\))?/gi, '');
  s = s.replace(/\bUNSIGNED\b/gi, '');
  s = s.replace(/\bNOW\(\)/gi, 'CURRENT_TIMESTAMP').replace(/\bCURDATE\(\)/gi, 'CURRENT_DATE');
  // KEY name (col) inside CREATE TABLE has no SQLite form, the index is dropped rather than failing the table
  s = s.replace(/,\s*(UNIQUE\s+)?(KEY|INDEX)\s+`?[\w]+`?\s*\([^)]*\)/gi, (m, u) => (u ? m.replace(/(KEY|INDEX)\s+`?[\w]+`?\s*/i, '') : ''));
  s = s.replace(/\bLIMIT\s+(\d+)\s*,\s*(\d+)/gi, 'LIMIT $2 OFFSET $1');
  return s;
}

// SQLite has no result types, so a column whose values are all numbers is called one, as MySQL would
function rows(columns: string[], values: unknown[][]) {
  const num = (i: number) => values.some((r) => r[i] !== null) && values.every((r) => r[i] === null || (typeof r[i] === 'string' && /^-?\d+(\.\d+)?$/.test(r[i] as string)));
  return { columns: columns.map((name, i) => ({ name, type: num(i) ? (values.some((r) => String(r[i]).includes('.')) ? 'DECIMAL' : 'BIGINT') : 'VARCHAR' })), rows: values };
}

export class Session {
  constructor(
    private e: Engine,
    public db: string,
    private maxRows = 1000,
  ) {}

  run(st: { sql: string; line: number }): Result {
    const start = performance.now();
    const base = { sql: st.sql, line: st.line };
    try {
      const out = this.exec(st.sql);
      return { ...base, ...out, ms: Math.round(performance.now() - start) };
    } catch (err) {
      const d = err instanceof DemoError ? err : sqliteError(err);
      return { ...base, ms: Math.round(performance.now() - start), error: { number: d.number || 1064, message: d.message } };
    }
  }

  private need(): string {
    if (!this.db) throw new DemoError(422, 'db.error', 'No database selected', 1046);
    return this.db;
  }

  private exec(sql: string): Partial<Result> {
    // /*!40101 ... */ runs on MySQL, so its content is the statement
    const clean = stripComments(sql).replace(/\/\*!\d*\s*([\s\S]*?)\*\//g, '$1').trim();
    let m: RegExpExecArray | null;
    if ((m = /^USE\s+`?([^`;\s]+)`?$/i.exec(clean))) {
      this.e.get(m[1]);
      this.db = m[1];
      return { affected: 0 };
    }
    if (/^SHOW\s+DATABASES$/i.test(clean) || /^SHOW\s+SCHEMAS$/i.test(clean)) {
      return rows(['Database'], ['information_schema', ...this.e.databases().map((d) => d.name)].map((n) => [n]));
    }
    if ((m = /^SHOW\s+(FULL\s+)?TABLES(?:\s+(?:FROM|IN)\s+`?([^`\s]+)`?)?$/i.exec(clean))) {
      const db = m[2] ?? this.need();
      return rows([`Tables_in_${db}`], this.e.tableNames(db).map((t) => [t]));
    }
    if ((m = /^(?:DESC|DESCRIBE|SHOW\s+(?:FULL\s+)?COLUMNS\s+FROM)\s+`?([^`\s;]+)`?$/i.exec(clean))) {
      const cols = this.e.columns(this.need(), m[1]);
      return rows(['Field', 'Type', 'Null', 'Key', 'Default', 'Extra'], cols.map((c) => [c.name, c.type, c.nullable ? 'YES' : 'NO', c.key, c.default, c.extra]));
    }
    if ((m = /^SHOW\s+CREATE\s+TABLE\s+`?([^`\s;]+)`?$/i.exec(clean))) {
      return rows(['Table', 'Create Table'], [[m[1], this.e.createSQL(this.need(), m[1])]]);
    }
    if (/^SELECT\s+(VERSION|@@VERSION)\s*(\(\s*\))?\s*;?$/i.test(clean)) return rows(['VERSION()'], [['8.4.0-gavran-demo']]);
    if (/^SELECT\s+DATABASE\s*\(\s*\)\s*;?$/i.test(clean)) return rows(['DATABASE()'], [[this.db || null]]);
    if (/^(SET|START\s+TRANSACTION|BEGIN|COMMIT|ROLLBACK|LOCK|UNLOCK)\b/i.test(clean)) {
      // session settings and transactions are accepted and change nothing in the demo
      return { affected: 0 };
    }
    if (/^EXPLAIN\b/i.test(clean)) {
      const r = this.e.exec(this.need(), 'EXPLAIN QUERY PLAN ' + toSQLite(clean.replace(/^EXPLAIN\s+/i, '')));
      return rows(['id', 'select_type', 'table', 'type', 'Extra'], r.values.map((v) => [v[0], 'SIMPLE', null, 'ALL', v[3]]));
    }
    const db = this.need();
    const sqlite = toSQLite(clean);
    if (RETURNS_ROWS.test(sqlite)) {
      const stmt = this.e.get(db).db.prepare(sqlite);
      try {
        const columns = stmt.getColumnNames();
        const out: unknown[][] = [];
        let truncated = false;
        while (stmt.step()) {
          if (out.length >= this.maxRows) {
            truncated = true;
            break;
          }
          out.push(stmt.get().map((v: SqlValue) => display(v)));
        }
        return { ...rows(columns, out), truncated };
      } finally {
        stmt.free();
      }
    }
    const affected = this.e.run(db, sqlite);
    this.afterDDL(db, clean);
    const insertId = /^INSERT\b/i.test(clean) ? Number(this.e.exec(db, 'SELECT last_insert_rowid()').values[0][0]) : 0;
    return { affected, insertId: insertId || undefined };
  }

  // a table made in the editor keeps the MySQL types it was written with, for the structure tab
  private afterDDL(db: string, sql: string) {
    const m = /^CREATE\s+TABLE\s+(?:IF\s+NOT\s+EXISTS\s+)?`?([^`\s(]+)`?\s*\(([\s\S]*)\)/i.exec(sql);
    if (!m) return;
    const meta = this.e.meta(db, m[1]);
    for (const part of m[2].split(/,(?![^(]*\))/)) {
      const c = /^\s*`?([A-Za-z_][\w]*)`?\s+([a-z]+(?:\s*\([^)]*\))?(?:\s+unsigned)?)/i.exec(part);
      if (!c || /^(PRIMARY|UNIQUE|KEY|INDEX|CONSTRAINT|FOREIGN|CHECK)$/i.test(c[1])) continue;
      meta.columns[c[1]] = { type: c[2].toLowerCase().replace(/\s+/g, ' '), autoIncrement: /AUTO_INCREMENT/i.test(part) || undefined };
    }
  }
}

function display(v: SqlValue): unknown {
  if (v === null) return null;
  if (v instanceof Uint8Array) return { hex: Array.from(v.slice(0, 64), (x) => x.toString(16).padStart(2, '0')).join(''), size: v.length };
  return String(v);
}

export { kindOf, sqliteType };

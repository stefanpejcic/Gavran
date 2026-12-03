// SPDX-License-Identifier: GPL-3.0-or-later
// Export and import for the demo, in the same formats the real server writes and reads.

import { insert } from './browse';
import { mysqlColumn, type ColumnDef } from './ddl';
import { type Engine, q, quoteValue, sq, toHex } from './engine';
import { Session, splitStatements } from './query';

export function exportSQL(e: Engine, db: string, tables: string[], o: { structure: boolean; data: boolean; drop: boolean }): string {
  const all = e.tableNames(db);
  const list = tables.length ? all.filter((t) => tables.includes(t)) : all;
  const out: string[] = [
    `-- Gavran demo SQL dump\n-- Database: ${db}\n-- Date: ${new Date().toISOString()}\n`,
    '/*!40101 SET NAMES utf8mb4 */;\n/*!40014 SET @OLD_FOREIGN_KEY_CHECKS=@@FOREIGN_KEY_CHECKS, FOREIGN_KEY_CHECKS=0 */;\n',
  ];
  const views: string[] = [];
  for (const t of list) {
    if (e.isView(db, t)) {
      if (o.structure) views.push(t);
      continue;
    }
    const s = e.structure(db, t);
    if (o.structure) {
      const defs = (s.definitions as ColumnDef[]).map(mysqlColumn);
      for (const ix of s.indexes) {
        const cols = ix.columns.map(q).join(', ');
        defs.push(ix.primary ? `PRIMARY KEY (${cols})` : `${ix.unique ? 'UNIQUE ' : ''}KEY ${q(ix.name)} (${cols})`);
      }
      for (const fk of s.foreignKeys) defs.push(`CONSTRAINT ${q(fk.name)} FOREIGN KEY (${fk.columns.map(q).join(', ')}) REFERENCES ${q(fk.refTable)} (${fk.refColumns.map(q).join(', ')})`);
      out.push(`--\n-- Table ${t}\n--\n`);
      if (o.drop) out.push(`DROP TABLE IF EXISTS ${q(t)};`);
      out.push(`CREATE TABLE ${q(t)} (\n  ${defs.join(',\n  ')}\n) ENGINE=${s.options.engine || 'InnoDB'} DEFAULT CHARSET=${s.options.collation.split('_')[0]} COLLATE=${s.options.collation}${s.options.comment ? ' COMMENT=' + quoteValue(s.options.comment) : ''};\n`);
    }
    if (o.data) {
      const r = e.exec(db, `SELECT * FROM ${sq(t)}`);
      if (r.values.length) {
        const rows = r.values.map((row) => '(' + row.map((v) => quoteValue(v)).join(', ') + ')');
        out.push(`INSERT INTO ${q(t)} (${r.columns.map(q).join(', ')}) VALUES\n${rows.join(',\n')};\n`);
      }
    }
  }
  for (const v of views) {
    const body = /\bAS\b([\s\S]*)$/i.exec(e.createSQL(db, v))?.[1] ?? ' SELECT 1';
    if (o.drop) out.push(`DROP VIEW IF EXISTS ${q(v)};`);
    out.push(`CREATE VIEW ${q(v)} AS${body};\n`);
  }
  out.push('/*!40014 SET FOREIGN_KEY_CHECKS=@OLD_FOREIGN_KEY_CHECKS */;\n\n-- Dump completed\n');
  return out.join('\n');
}

function csvField(s: string): string {
  let v = s;
  if (/^[=+@\t\r]/.test(v) || (/^-/.test(v) && !/^-[\d.]/.test(v))) v = "'" + v;
  return /[",\n\r]/.test(v) ? '"' + v.replaceAll('"', '""') + '"' : v;
}

export function exportCSV(e: Engine, db: string, table: string, where = '', args: unknown[] = []): string {
  const cols = e.columns(db, table);
  const r = e.exec(db, `SELECT ${cols.map((c) => sq(c.name)).join(', ')} FROM ${sq(table)}${where}`, args as never[]);
  const lines = [cols.map((c) => csvField(c.name)).join(',')];
  for (const row of r.values) {
    lines.push(
      row
        .map((v, i) => {
          if (v === null) return '\\N';
          if (v instanceof Uint8Array) return '0x' + toHex(v);
          const cell = e.cell(cols[i], v);
          return csvField(typeof cell === 'string' ? cell : String(v));
        })
        .join(','),
    );
  }
  return lines.join('\n') + '\n';
}

// exportRows writes JSON or Markdown, matching the real server's formats
export function exportRows(e: Engine, db: string, table: string, format: 'json' | 'md', where = '', args: unknown[] = []): string {
  const cols = e.columns(db, table);
  const r = e.exec(db, `SELECT ${cols.map((c) => sq(c.name)).join(', ')} FROM ${sq(table)}${where}`, args as never[]);
  const text = (i: number, v: unknown): string => {
    if (v instanceof Uint8Array) return '0x' + toHex(v);
    const cell = e.cell(cols[i], v as never);
    return typeof cell === 'string' ? cell : String(v);
  };
  if (format === 'json') {
    const rows = r.values.map((row) =>
      '{' +
      row
        .map((v, i) => {
          const k = JSON.stringify(cols[i].name);
          if (v === null) return `${k}:null`;
          if (cols[i].kind === 'number' && typeof v === 'number') return `${k}:${v}`;
          if (cols[i].kind === 'json') {
            try {
              return `${k}:${JSON.stringify(JSON.parse(String(v)))}`;
            } catch {
              // not valid JSON after all: it goes out as text
            }
          }
          return `${k}:${JSON.stringify(text(i, v))}`;
        })
        .join(',') +
      '}',
    );
    return '[' + rows.map((x) => '\n' + x).join(',') + '\n]\n';
  }
  const esc = (x: string) => x.replace(/\\/g, '\\\\').replace(/\|/g, '\\|').replace(/\r\n|\n|\r/g, '<br>');
  const line = (cells: string[]) => '| ' + cells.join(' | ') + ' |';
  const out = [line(cols.map((c) => esc(c.name))), line(cols.map((c) => (c.kind === 'number' ? '---:' : '---')))];
  for (const row of r.values) out.push(line(row.map((v, i) => (v === null ? '*NULL*' : esc(text(i, v))))));
  return out.join('\n') + '\n';
}

function parseCSV(text: string): string[][] {
  const out: string[][] = [];
  let row: string[] = [];
  let field = '';
  let quoted = false;
  for (let i = 0; i < text.length; i++) {
    const c = text[i];
    if (quoted) {
      if (c === '"' && text[i + 1] === '"') {
        field += '"';
        i++;
      } else if (c === '"') quoted = false;
      else field += c;
    } else if (c === '"') quoted = true;
    else if (c === ',') {
      row.push(field);
      field = '';
    } else if (c === '\n' || c === '\r') {
      if (c === '\r' && text[i + 1] === '\n') i++;
      row.push(field);
      out.push(row);
      row = [];
      field = '';
    } else field += c;
  }
  if (field !== '' || row.length) {
    row.push(field);
    out.push(row);
  }
  return out;
}

export interface ImportOutcome {
  statements: number;
  error?: { statement: number; line: number; sql: string; number?: number; message: string };
}

export function importSQL(e: Engine, db: string, text: string): ImportOutcome {
  const s = new Session(e, db);
  let n = 0;
  for (const st of splitStatements(text)) {
    const r = s.run(st);
    if (r.error) return { statements: n, error: { statement: n + 1, line: st.line, sql: st.sql.slice(0, 300), number: r.error.number, message: r.error.message } };
    n++;
  }
  return { statements: n };
}

export function importCSV(e: Engine, db: string, table: string, text: string): ImportOutcome {
  const rows = parseCSV(text.replace(/^\uFEFF/, ''));
  if (!rows.length) return { statements: 0, error: { statement: 1, line: 1, sql: '', message: 'missing header row' } };
  const header = rows[0].map((h) => h.trim());
  const cols = e.columns(db, table).map((c) => c.name);
  const unknown = header.find((h) => !cols.includes(h));
  if (unknown) return { statements: 0, error: { statement: 1, line: 1, sql: '', message: `unknown column "${unknown}"` } };
  let n = 0;
  for (let i = 1; i < rows.length; i++) {
    if (rows[i].length === 1 && rows[i][0] === '') continue;
    if (rows[i].length !== header.length) return { statements: n, error: { statement: n + 1, line: i + 1, sql: '', message: `expected ${header.length} fields, found ${rows[i].length}` } };
    const values: Record<string, unknown> = {};
    header.forEach((h, j) => (values[h] = rows[i][j] === '\\N' ? null : rows[i][j]));
    try {
      insert(e, db, table, values);
    } catch (err) {
      const d = err as { number?: number; message: string };
      return { statements: n, error: { statement: n + 1, line: i + 1, sql: '', number: d.number, message: d.message } };
    }
    n++;
  }
  return { statements: n };
}

// importJSON reads an array of objects, one per row, as the real server does: null is NULL,
// true and false are 1 and 0, objects and arrays go in as JSON text.
export function importJSON(e: Engine, db: string, table: string, text: string): ImportOutcome {
  let data: unknown;
  try {
    data = JSON.parse(text);
  } catch (err) {
    return { statements: 0, error: { statement: 1, line: 1, sql: '', message: (err as Error).message } };
  }
  if (!Array.isArray(data)) return { statements: 0, error: { statement: 1, line: 1, sql: '', message: 'the file must hold an array of objects, one per row' } };
  const cols = e.columns(db, table).map((c) => c.name);
  let n = 0;
  for (const [i, row] of data.entries()) {
    if (typeof row !== 'object' || row === null || Array.isArray(row)) return { statements: n, error: { statement: n + 1, line: i + 1, sql: '', message: `row ${i + 1} is not an object` } };
    const values: Record<string, unknown> = {};
    for (const [k, v] of Object.entries(row)) {
      if (!cols.includes(k)) return { statements: n, error: { statement: n + 1, line: i + 1, sql: '', message: `unknown column "${k}"` } };
      values[k] = v === null ? null : typeof v === 'boolean' ? (v ? '1' : '0') : typeof v === 'object' ? JSON.stringify(v) : String(v);
    }
    try {
      insert(e, db, table, values);
    } catch (err) {
      const d = err as { number?: number; message: string };
      return { statements: n, error: { statement: n + 1, line: i + 1, sql: '', number: d.number, message: d.message } };
    }
    n++;
  }
  return { statements: n };
}

export { q };

// SPDX-License-Identifier: GPL-3.0-or-later

import type { Cell, Filter } from './cells';
import type { ColumnDef, TableOptions } from './ddl';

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
  expression?: string;
}

export interface Index {
  name: string;
  unique: boolean;
  primary: boolean;
  type: string;
  columns: string[];
}

export interface ForeignKey {
  name: string;
  columns: string[];
  refSchema: string;
  refTable: string;
  refColumns: string[];
}

export interface Trigger {
  name: string;
  timing: string;
  event: string;
  statement: string;
}

export interface Structure {
  columns: Column[];
  indexes: Index[];
  foreignKeys: ForeignKey[];
  triggers: Trigger[];
  key: string[] | null;
  view: boolean;
  // PostgreSQL's relation kind: r a table, v a view, m a materialized view, f a foreign table
  kind?: string;
  // only the structure endpoint sends these, for editing
  definitions?: ColumnDef[];
  options?: TableOptions;
}

export interface Page {
  rows: Cell[][];
  keys: Cell[][];
  total: number;
  exact: boolean;
  sql: string;
  ms: number;
}

export interface Change {
  sql: string;
  affected: number;
  insertId?: number;
}

export interface PageRequest {
  offset: number;
  limit: number;
  sort: { column: string; desc: boolean } | null;
  filters: Filter[];
}

// tablePath is a table's API address; a PostgreSQL table names its schema.
export function tablePath(db: string, table: string, schema?: string): string {
  const s = schema ? `/schemas/${encodeURIComponent(schema)}` : '';
  return `/api/databases/${encodeURIComponent(db)}${s}/tables/${encodeURIComponent(table)}`;
}

// enumValues reads the options out of enum('a','b''c') or set(...).
export function enumValues(type: string): string[] {
  const m = /^(?:enum|set)\((.*)\)$/is.exec(type.trim());
  if (!m) return [];
  const out: string[] = [];
  const re = /'((?:[^']|'')*)'/g;
  let x: RegExpExecArray | null;
  while ((x = re.exec(m[1])) !== null) out.push(x[1].replaceAll("''", "'"));
  return out;
}

// singleColumnFK maps a column to the table it references, for value links.
// fkTargets maps a single-column foreign key to the row it points at. MySQL's refSchema is a database;
// PostgreSQL's is a schema of the same database.
export function fkTargets(s: Structure, db: string, postgres = false): Map<string, { db: string; schema?: string; table: string; column: string }> {
  const out = new Map<string, { db: string; schema?: string; table: string; column: string }>();
  for (const fk of s.foreignKeys) {
    if (fk.columns.length !== 1) continue;
    if (postgres) out.set(fk.columns[0], { db, schema: fk.refSchema, table: fk.refTable, column: fk.refColumns[0] });
    else out.set(fk.columns[0], { db: fk.refSchema || db, table: fk.refTable, column: fk.refColumns[0] });
  }
  return out;
}

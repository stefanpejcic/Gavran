// SPDX-License-Identifier: GPL-3.0-or-later

import type { DiagramForeignKey } from './diagram';
import { quoteIdent } from './sql';

// QbeColumn is one column of the query builder grid.
export interface QbeColumn {
  table: string;
  column: string;
  alias: string;
  show: boolean;
  sort: '' | 'ASC' | 'DESC';
  op: string;
  value: string;
}

export interface QbeJoin {
  from: { table: string; column: string };
  to: { table: string; column: string };
  kind: 'INNER' | 'LEFT';
}

// QbeSpec is the whole query builder form; tables, joins and positions come from the visual canvas.
export interface QbeSpec {
  columns: QbeColumn[];
  match: 'AND' | 'OR';
  distinct: boolean;
  limit: string;
  tables: string[];
  joins: QbeJoin[];
  positions: Record<string, { x: number; y: number }>;
  visual: boolean;
}

// the comparisons offered, with the ones that take no value marked
export const OPERATORS = ['=', '<>', '>', '>=', '<', '<=', 'LIKE', 'NOT LIKE', 'IN', 'NOT IN', 'IS NULL', 'IS NOT NULL'];
export const NO_VALUE = ['IS NULL', 'IS NOT NULL'];

// literal writes a value the way it would be typed in SQL; a number with a leading zero stays a string.
export function literal(v: string): string {
  if (/^-?(0|[1-9]\d*)(\.\d+)?$/.test(v)) return v;
  return "'" + v.replaceAll('\\', '\\\\').replaceAll("'", "''") + "'";
}

const qcol = (c: QbeColumn) => `${quoteIdent(c.table)}.${quoteIdent(c.column)}`;

function condition(c: QbeColumn): string | null {
  if (!c.op) return null;
  if (NO_VALUE.includes(c.op)) return `${qcol(c)} ${c.op}`;
  if (c.op === 'IN' || c.op === 'NOT IN') {
    const items = c.value
      .split(',')
      .map((x) => x.trim())
      .filter((x) => x !== '');
    return items.length ? `${qcol(c)} ${c.op} (${items.map(literal).join(', ')})` : null;
  }
  return `${qcol(c)} ${c.op} ${literal(c.value)}`;
}

// joinOn finds how a table joins one already in the query: joins drawn on the canvas first, then a foreign key.
function joinOn(table: string, joined: string[], joins: QbeJoin[], fks: DiagramForeignKey[]): { kind: string; on: string } | null {
  for (const other of joined) {
    const drawn = joins.filter((j) => (j.from.table === table && j.to.table === other) || (j.to.table === table && j.from.table === other));
    if (drawn.length) {
      const on = drawn.map((j) => `${quoteIdent(j.from.table)}.${quoteIdent(j.from.column)} = ${quoteIdent(j.to.table)}.${quoteIdent(j.to.column)}`).join(' AND ');
      return { kind: drawn[0].kind, on };
    }
  }
  for (const fk of fks) {
    const pair =
      fk.table === table && joined.includes(fk.refTable) ? [fk.table, fk.refTable] : fk.refTable === table && joined.includes(fk.table) ? [fk.table, fk.refTable] : null;
    if (!pair) continue;
    return { kind: 'LEFT', on: fk.columns.map((c, i) => `${quoteIdent(pair[0])}.${quoteIdent(c)} = ${quoteIdent(pair[1])}.${quoteIdent(fk.refColumns[i])}`).join(' AND ') };
  }
  return null;
}

// buildQuery writes the SELECT the form describes; tables join along foreign keys in the order they first appear.
// the parts of the form that make the query; canvas tables and joins are optional
export type QbeQuery = Pick<QbeSpec, 'columns' | 'match' | 'distinct' | 'limit'> & Partial<Pick<QbeSpec, 'tables' | 'joins'>>;

export function buildQuery(spec: QbeQuery, fks: DiagramForeignKey[]): string {
  const used = spec.columns.filter((c) => c.table && c.column);
  const tables = [...new Set([...(spec.tables ?? []), ...used.map((c) => c.table)])];
  if (!tables.length) return '';
  const shown = used.filter((c) => c.show).map((c) => (c.alias ? `${qcol(c)} AS ${quoteIdent(c.alias)}` : qcol(c)));
  const lines = [`SELECT ${spec.distinct ? 'DISTINCT ' : ''}${shown.length ? shown.join(', ') : '*'}`, `FROM ${quoteIdent(tables[0])}`];
  for (let i = 1; i < tables.length; i++) {
    const j = joinOn(tables[i], tables.slice(0, i), spec.joins ?? [], fks);
    lines.push(j ? `${j.kind} JOIN ${quoteIdent(tables[i])} ON ${j.on}` : `CROSS JOIN ${quoteIdent(tables[i])}`);
  }
  const where = used.map(condition).filter((x): x is string => x !== null);
  if (where.length) lines.push(`WHERE ${where.join(`\n  ${spec.match} `)}`);
  const order = used.filter((c) => c.sort).map((c) => `${qcol(c)} ${c.sort}`);
  if (order.length) lines.push(`ORDER BY ${order.join(', ')}`);
  const limit = spec.limit.trim();
  if (/^\d+$/.test(limit)) lines.push(`LIMIT ${limit}`);
  return lines.join('\n');
}

export const emptyColumn = (): QbeColumn => ({ table: '', column: '', alias: '', show: true, sort: '', op: '', value: '' });
export const emptySpec = (): QbeSpec => ({
  columns: [emptyColumn(), emptyColumn(), emptyColumn()],
  match: 'AND',
  distinct: false,
  limit: '',
  tables: [],
  joins: [],
  positions: {},
  visual: true,
});

// toggleColumn puts a column into the first free slot of the grid, or takes it out when it is there.
export function toggleColumn(spec: QbeSpec, table: string, column: string): void {
  const has = spec.columns.some((c) => c.table === table && c.column === column);
  if (has) {
    spec.columns = spec.columns.filter((c) => c.table !== table || c.column !== column);
    while (spec.columns.length < 3) spec.columns.push(emptyColumn());
    return;
  }
  const free = spec.columns.findIndex((c) => !c.table);
  const c = { ...emptyColumn(), table, column };
  if (free >= 0) spec.columns[free] = c;
  else spec.columns.push(c);
}

// removeTable takes a table off the canvas with everything that names it.
export function removeTable(spec: QbeSpec, table: string): void {
  spec.tables = spec.tables.filter((t) => t !== table);
  spec.columns = spec.columns.filter((c) => c.table !== table);
  spec.joins = spec.joins.filter((j) => j.from.table !== table && j.to.table !== table);
  spec.positions = Object.fromEntries(Object.entries(spec.positions).filter(([name]) => name !== table));
}

const specKey = (server: string, db: string) => `gavran.qbe.${JSON.stringify([server, db])}`;

// loadSpec reads the form last used for a database in this browser.
export function loadSpec(server: string, db: string, storage: Storage = localStorage): QbeSpec {
  try {
    const v = JSON.parse(storage.getItem(specKey(server, db)) ?? 'null') as QbeSpec | null;
    if (v && Array.isArray(v.columns) && v.columns.length) return { ...emptySpec(), ...v, columns: v.columns.map((c) => ({ ...emptyColumn(), ...c })) };
  } catch {
    // a broken entry just starts a new form
  }
  return emptySpec();
}

export function saveSpec(server: string, db: string, spec: QbeSpec, storage: Storage = localStorage): void {
  try {
    storage.setItem(specKey(server, db), JSON.stringify(spec));
  } catch {
    // a full storage only loses the form
  }
}

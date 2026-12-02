// SPDX-License-Identifier: GPL-3.0-or-later

import { api } from './api';
import { dialog } from './dialog.svelte';
import { notice } from './notice.svelte';

export interface DefaultDef {
  kind: 'null' | 'value' | 'expression';
  value: string;
}

export interface ColumnDef {
  name: string;
  type: string;
  nullable: boolean;
  default: DefaultDef | null;
  autoIncrement: boolean;
  onUpdateNow: boolean;
  collation: string;
  comment: string;
  generated: { expression: string; stored: boolean } | null;
}

export interface Position {
  first?: boolean;
  after?: string;
}

export interface IndexDef {
  name: string;
  kind: 'primary' | 'unique' | 'index' | 'fulltext' | 'spatial';
  columns: { column: string; length: number }[];
}

export interface ForeignKeyDef {
  name: string;
  columns: string[];
  refDatabase: string;
  refTable: string;
  refColumns: string[];
  onDelete: string;
  onUpdate: string;
}

export interface TableOptions {
  engine: string;
  collation: string;
  comment: string;
}

export function emptyColumn(): ColumnDef {
  return {
    name: '',
    type: 'varchar(255)',
    nullable: true,
    default: null,
    autoIncrement: false,
    onUpdateNow: false,
    collation: '',
    comment: '',
    generated: null,
  };
}

export const TYPE_SUGGESTIONS = [
  'int', 'int unsigned', 'bigint', 'bigint unsigned', 'tinyint', 'smallint', 'decimal(10,2)', 'double', 'float',
  'varchar(255)', 'char(36)', 'text', 'mediumtext', 'longtext', 'json', 'enum(\'a\',\'b\')', 'set(\'a\',\'b\')',
  'date', 'datetime', 'timestamp', 'time', 'year', 'bit(1)',
  'blob', 'mediumblob', 'longblob', 'binary(16)', 'varbinary(255)', 'point', 'geometry',
];

export const REF_ACTIONS = ['RESTRICT', 'CASCADE', 'SET NULL', 'NO ACTION'];

// takesCollation tells whether a type stores text, so a collation applies.
export function takesCollation(type: string): boolean {
  return /^(char|varchar|tinytext|text|mediumtext|longtext|enum|set)\b/i.test(type.trim());
}

export function takesOnUpdate(type: string): boolean {
  return /^(timestamp|datetime)\b/i.test(type.trim());
}

export function describeColumn(c: ColumnDef): string {
  const parts = [c.type, c.nullable ? 'NULL' : 'NOT NULL'];
  if (c.generated) parts.push(`AS (${c.generated.expression})`);
  else if (c.default?.kind === 'null') parts.push('DEFAULT NULL');
  else if (c.default?.kind === 'value') parts.push(`DEFAULT '${c.default.value}'`);
  else if (c.default?.kind === 'expression') parts.push(`DEFAULT ${c.default.value}`);
  if (c.autoIncrement) parts.push('AUTO_INCREMENT');
  return parts.join(' ');
}

export interface Ask {
  title: string;
  confirm: string;
  danger?: boolean;
  text?: string;
}

// applyDDL asks the server for the exact SQL, shows it, and only runs it once confirmed.
// It returns the SQL that ran, or null when the user said no; errors are thrown for the form to show.
export async function applyDDL(path: string, body: Record<string, unknown>, ask: Ask, success: string): Promise<string | null> {
  const preview = await api<{ sql: string }>('POST', path, { ...body, preview: true });
  const ok = await dialog.confirm({ ...ask, sql: preview.sql });
  if (!ok) return null;
  const res = await api<{ sql: string }>('POST', path, body);
  notice.show({ kind: 'success', text: success, sql: res.sql });
  return res.sql;
}

// SPDX-License-Identifier: GPL-3.0-or-later

import { ApiError, csrfToken } from './api';
import { apiURL } from './route';
import { tablePath } from './table';

// the formats besides SQL hold one table's rows
export const TABLE_FORMATS = ['csv', 'json', 'md', 'xlsx'] as const;
export type ExportFormat = 'sql' | (typeof TABLE_FORMATS)[number];

export interface ExportOptions {
  format: ExportFormat;
  tables: string[];
  structure: boolean;
  data: boolean;
  drop: boolean;
  gzip: boolean;
  // procedures, functions and events; only a whole-database export takes them
  routines?: boolean;
  // schema is a PostgreSQL table's schema
  schema?: string;
}

export function exportURL(db: string, o: ExportOptions): string {
  const q = new URLSearchParams({ format: o.format, gzip: o.gzip ? '1' : '0' });
  if (o.tables.length) q.set('tables', JSON.stringify(o.tables));
  if (o.schema) q.set('schema', o.schema);
  if (o.format === 'sql') {
    q.set('structure', o.structure ? '1' : '0');
    q.set('data', o.data ? '1' : '0');
    q.set('drop', o.drop ? '1' : '0');
    if (!o.tables.length) q.set('routines', o.routines === false ? '0' : '1');
  }
  return apiURL(`/api/databases/${encodeURIComponent(db)}/export?${q}`);
}

export interface ImportProgress {
  statements: number;
  bytes: number;
}

export interface ImportFailure {
  statement: number;
  line: number;
  sql: string;
  number?: number;
  sqlstate?: string;
  message: string;
}

export interface ImportEvent {
  progress?: ImportProgress;
  done?: ImportProgress;
  error?: ImportFailure;
}

export type ImportFormat = 'sql' | 'csv' | 'json' | 'xlsx';

// formatOf guesses the import format from the file name; anything unknown is SQL.
export function formatOf(name: string): ImportFormat {
  const m = /\.(csv|json|xlsx)(\.gz)?$/i.exec(name);
  return m ? (m[1].toLowerCase() as ImportFormat) : 'sql';
}

// parseLines splits a chunked NDJSON stream; it returns the complete events and the unfinished rest.
export function parseLines(buffer: string): { events: ImportEvent[]; rest: string } {
  const parts = buffer.split('\n');
  const rest = parts.pop() ?? '';
  const events: ImportEvent[] = [];
  for (const p of parts) if (p.trim()) events.push(JSON.parse(p));
  return { events, rest };
}

// runImport uploads a file and reports each event the server streams back; it resolves with the last one.
export async function runImport(
  db: string,
  file: File,
  format: ImportFormat,
  table: string,
  onEvent: (e: ImportEvent) => void,
  signal?: AbortSignal,
  schema?: string,
): Promise<ImportEvent> {
  const q = new URLSearchParams({ format });
  if (format !== 'sql') q.set('table', table);
  if (format !== 'sql' && schema) q.set('schema', schema);
  let res: Response;
  try {
    res = await fetch(apiURL(`/api/databases/${encodeURIComponent(db)}/import?${q}`), {
      method: 'POST',
      credentials: 'same-origin',
      headers: { 'Content-Type': 'application/octet-stream', 'X-CSRF-Token': csrfToken() },
      body: file,
      signal,
    });
  } catch {
    throw new ApiError('network', 0);
  }
  if (!res.ok || !res.body) {
    const data = await res.json().catch(() => undefined);
    throw new ApiError(data?.error ?? 'server.error', res.status, data?.number, data?.message, data);
  }
  const reader = res.body.pipeThrough(new TextDecoderStream()).getReader();
  let buffer = '';
  let last: ImportEvent = {};
  for (;;) {
    const { value, done } = await reader.read();
    if (done) break;
    const { events, rest } = parseLines(buffer + value);
    buffer = rest;
    for (const e of events) {
      last = e;
      onEvent(e);
    }
  }
  if (buffer.trim()) {
    last = JSON.parse(buffer);
    onEvent(last);
  }
  return last;
}

// downloadSelection fetches the selected rows and saves them through a temporary link.
export async function downloadSelection(db: string, table: string, keys: unknown[][], format: ExportFormat, schema?: string): Promise<void> {
  const res = await fetch(apiURL(`${tablePath(db, table, schema)}/rows/export`), {
    method: 'POST',
    credentials: 'same-origin',
    headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': csrfToken() },
    body: JSON.stringify({ keys, format }),
  }).catch(() => {
    throw new ApiError('network', 0);
  });
  if (!res.ok) {
    const data = await res.json().catch(() => undefined);
    throw new ApiError(data?.error ?? 'server.error', res.status, data?.number, data?.message, data);
  }
  const url = URL.createObjectURL(await res.blob());
  const a = document.createElement('a');
  a.href = url;
  a.download = `${db}-${table}-selection.${format}`;
  document.body.append(a);
  a.click();
  a.remove();
  setTimeout(() => URL.revokeObjectURL(url), 10_000);
}

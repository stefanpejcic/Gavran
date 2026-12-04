// SPDX-License-Identifier: GPL-3.0-or-later

import type { Cell } from './cells';

export interface QueryResult {
  sql: string;
  line: number;
  columns?: { name: string; type: string }[];
  rows?: Cell[][];
  truncated?: boolean;
  affected?: number;
  insertId?: number;
  warnings?: number;
  ms: number;
  error?: { number?: number; sqlstate?: string; message: string };
}

export interface QueryResponse {
  results: QueryResult[];
  stopped: boolean;
}

// newQueryID names a run so the cancel button can find it on the server.
export function newQueryID(): string {
  const b = new Uint8Array(8);
  crypto.getRandomValues(b);
  return Array.from(b, (x) => x.toString(16).padStart(2, '0')).join('');
}

const DRAFT_KEY = 'gavran.sql.draft';

// the editor text stays in this browser only, per database
export function loadDraft(db: string): string {
  try {
    const all = JSON.parse(localStorage.getItem(DRAFT_KEY) ?? '{}');
    return typeof all[db] === 'string' ? all[db] : '';
  } catch {
    return '';
  }
}

export function saveDraft(db: string, text: string): void {
  try {
    const all = JSON.parse(localStorage.getItem(DRAFT_KEY) ?? '{}');
    if (text) all[db] = text.slice(0, 200_000);
    else delete all[db];
    localStorage.setItem(DRAFT_KEY, JSON.stringify(all));
  } catch {
    // storage full or blocked: the draft is a convenience only
  }
}

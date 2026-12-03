// SPDX-License-Identifier: GPL-3.0-or-later

// Query history and saved queries live in this browser only; the server never stores them.

export interface HistoryEntry {
  sql: string;
  db: string;
  at: number;
  ok: boolean;
}

export interface SavedQuery {
  name: string;
  sql: string;
  db: string;
}

const HISTORY_KEY = 'gavran.sql.history';
const SAVED_KEY = 'gavran.sql.saved';
export const HISTORY_MAX = 200;
const SQL_MAX = 100_000;

function read<T>(key: string): T[] {
  try {
    const v = JSON.parse(localStorage.getItem(key) ?? '[]');
    return Array.isArray(v) ? v : [];
  } catch {
    return [];
  }
}

function write(key: string, v: unknown[]) {
  try {
    localStorage.setItem(key, JSON.stringify(v));
  } catch {
    // storage full or blocked: history is a convenience only
  }
}

export function loadHistory(): HistoryEntry[] {
  return read<HistoryEntry>(HISTORY_KEY).filter((e) => typeof e?.sql === 'string' && typeof e.db === 'string' && typeof e.at === 'number');
}

// addHistory puts a run first; running the same text again on the same database moves it up instead of repeating it
export function addHistory(e: HistoryEntry): HistoryEntry[] {
  const sql = e.sql.trim().slice(0, SQL_MAX);
  if (!sql) return loadHistory();
  const list = [{ ...e, sql }, ...loadHistory().filter((x) => x.sql !== sql || x.db !== e.db)].slice(0, HISTORY_MAX);
  write(HISTORY_KEY, list);
  return list;
}

export function clearHistory() {
  write(HISTORY_KEY, []);
}

export function loadSaved(): SavedQuery[] {
  return read<SavedQuery>(SAVED_KEY).filter((q) => typeof q?.name === 'string' && typeof q.sql === 'string' && typeof q.db === 'string');
}

// saveQuery stores a query under a name, replacing one of the same name
export function saveQuery(q: SavedQuery): SavedQuery[] {
  const list = [...loadSaved().filter((x) => x.name !== q.name), { ...q, sql: q.sql.slice(0, SQL_MAX) }].sort((a, b) => a.name.localeCompare(b.name));
  write(SAVED_KEY, list);
  return list;
}

export function deleteSaved(name: string): SavedQuery[] {
  const list = loadSaved().filter((x) => x.name !== name);
  write(SAVED_KEY, list);
  return list;
}

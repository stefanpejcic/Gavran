// SPDX-License-Identifier: GPL-3.0-or-later

import { beforeEach, describe, expect, it } from 'vitest';
import { addHistory, clearHistory, deleteSaved, HISTORY_MAX, loadHistory, loadSaved, saveQuery } from './history';

const store = new Map<string, string>();
globalThis.localStorage = {
  getItem: (k: string) => store.get(k) ?? null,
  setItem: (k: string, v: string) => void store.set(k, v),
  removeItem: (k: string) => void store.delete(k),
  clear: () => store.clear(),
  key: () => null,
  length: 0,
} as Storage;

describe('query history', () => {
  beforeEach(() => store.clear());

  it('keeps the newest first without repeats, up to a limit', () => {
    addHistory({ sql: 'SELECT 1', db: 'a', at: 1, ok: true });
    addHistory({ sql: 'SELECT 2', db: 'a', at: 2, ok: false });
    addHistory({ sql: ' SELECT 1 ', db: 'a', at: 3, ok: true });
    addHistory({ sql: 'SELECT 1', db: 'b', at: 4, ok: true });
    expect(loadHistory().map((e) => `${e.db}:${e.sql}`)).toEqual(['b:SELECT 1', 'a:SELECT 1', 'a:SELECT 2']);
    for (let i = 0; i < HISTORY_MAX + 10; i++) addHistory({ sql: `SELECT ${i}`, db: 'c', at: i, ok: true });
    expect(loadHistory()).toHaveLength(HISTORY_MAX);
    clearHistory();
    expect(loadHistory()).toEqual([]);
  });

  it('survives junk in storage', () => {
    store.set('gavran.sql.history', '{"not":"a list"}');
    expect(loadHistory()).toEqual([]);
    store.set('gavran.sql.history', '[{"sql":1},null,{"sql":"x","db":"","at":1,"ok":true}]');
    expect(loadHistory()).toHaveLength(1);
  });

  it('saves queries by name', () => {
    saveQuery({ name: 'b', sql: 'SELECT 2', db: '' });
    saveQuery({ name: 'a', sql: 'SELECT 1', db: 'shop' });
    saveQuery({ name: 'b', sql: 'SELECT 3', db: '' });
    expect(loadSaved()).toEqual([
      { name: 'a', sql: 'SELECT 1', db: 'shop' },
      { name: 'b', sql: 'SELECT 3', db: '' },
    ]);
    expect(deleteSaved('a').map((q) => q.name)).toEqual(['b']);
  });
});

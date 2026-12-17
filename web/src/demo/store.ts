// SPDX-License-Identifier: GPL-3.0-or-later
// The demo's databases live in this browser's IndexedDB, so changes survive a reload but never leave the device.

import type { DBState } from './engine';

export const STATE_VERSION = 2;

interface Saved {
  version: number;
  dbs: Record<string, DBState>;
}

function open(): Promise<IDBDatabase> {
  return new Promise((resolve, reject) => {
    const r = indexedDB.open('gavran-demo', 1);
    r.onupgradeneeded = () => r.result.createObjectStore('state');
    r.onsuccess = () => resolve(r.result);
    r.onerror = () => reject(r.error);
  });
}

async function get<T>(key: string): Promise<T | undefined> {
  const db = await open();
  return new Promise((resolve, reject) => {
    const r = db.transaction('state').objectStore('state').get(key);
    r.onsuccess = () => resolve(r.result as T | undefined);
    r.onerror = () => reject(r.error);
  });
}

async function put(key: string, value: unknown): Promise<void> {
  const db = await open();
  return new Promise((resolve, reject) => {
    const t = db.transaction('state', 'readwrite');
    t.objectStore('state').put(value, key);
    t.oncomplete = () => resolve();
    t.onerror = () => reject(t.error);
  });
}

export const load = () => get<Saved>('current');
export const save = (dbs: Record<string, DBState>) => put('current', { version: STATE_VERSION, dbs } satisfies Saved);

// PostgreSQL's data directory, as it dumps it
interface SavedPostgres {
  version: number;
  data: Blob;
}
export const loadPostgres = () => get<SavedPostgres>('postgres').then((s) => (s?.version === STATE_VERSION && s.data.size ? s.data : undefined));
export const savePostgres = (data: Blob) => put('postgres', { version: STATE_VERSION, data } satisfies SavedPostgres);

// who is signed in, since the browser stops an idle worker and starts it again; key seals the PostgreSQL half's cookie
export interface SavedSession {
  server: string;
  user: string;
  cookie: string;
  key: Uint8Array;
}
export const loadSession = () => get<SavedSession>('session');
export const saveSession = (s: SavedSession) => put('session', s);

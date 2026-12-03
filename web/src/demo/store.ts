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

export async function load(): Promise<Saved | undefined> {
  const db = await open();
  return new Promise((resolve, reject) => {
    const r = db.transaction('state').objectStore('state').get('current');
    r.onsuccess = () => resolve(r.result as Saved | undefined);
    r.onerror = () => reject(r.error);
  });
}

export async function save(dbs: Record<string, DBState>): Promise<void> {
  const db = await open();
  return new Promise((resolve, reject) => {
    const t = db.transaction('state', 'readwrite');
    t.objectStore('state').put({ version: STATE_VERSION, dbs } satisfies Saved, 'current');
    t.oncomplete = () => resolve();
    t.onerror = () => reject(t.error);
  });
}

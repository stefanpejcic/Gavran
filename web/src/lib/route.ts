// SPDX-License-Identifier: GPL-3.0-or-later

export interface Route {
  db?: string;
  table?: string;
}

// Paths are /db/<name> and /db/<name>/table/<name>; names are percent-encoded so any character works.
export function parseRoute(path: string): Route {
  const parts = path.split('/').filter(Boolean);
  const dec = (s: string) => {
    try {
      return decodeURIComponent(s);
    } catch {
      return undefined;
    }
  };
  if (parts[0] !== 'db' || parts.length < 2) return {};
  const db = dec(parts[1]);
  if (db === undefined) return {};
  if (parts[2] === 'table' && parts.length >= 4) {
    const table = dec(parts[3]);
    if (table !== undefined) return { db, table };
  }
  return { db };
}

export function routePath(r: Route): string {
  if (!r.db) return '/';
  const db = `/db/${encodeURIComponent(r.db)}`;
  return r.table === undefined ? db : `${db}/table/${encodeURIComponent(r.table)}`;
}

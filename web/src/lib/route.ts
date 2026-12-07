// SPDX-License-Identifier: GPL-3.0-or-later

import type { Filter } from './cells';

export interface Route {
  db?: string;
  table?: string;
  // filters opened from a foreign key link travel in ?f=
  filters?: Filter[];
  // a search across all columns travels in ?q=
  search?: string;
  // the SQL editor lives at /sql
  sql?: boolean;
  // the server pages live at /server/<tab>
  server?: string;
  // the designer lives at /db/<name>/designer
  designer?: boolean;
  // the other database tabs live at /db/<name>/<tab>
  dbtab?: string;
  // table tabs other than Browse live at /db/<name>/table/<name>/<tab>
  tabletab?: string;
  // a PostgreSQL table's schema travels in ?schema=
  schema?: string;
}

// readBase finds the path the app is served under: one a panel's proxy writes into the page, or a folder
// the build was made for, such as a demo on a static host; the app's own relative build has none.
export function readBase(fromPage: string | null | undefined, fromBuild: string): string {
  if (fromPage) return fromPage.replace(/\/$/, '');
  return fromBuild.startsWith('/') ? fromBuild.replace(/\/$/, '') : '';
}

// BASE is that path without the trailing slash, empty when the app is served at the root.
export const BASE = readBase(
  typeof document === 'undefined' ? null : document.querySelector('meta[name="gavran-base"]')?.getAttribute('content'),
  import.meta.env.BASE_URL ?? '/',
);

// apiURL is an API path as the page must ask for it.
export function apiURL(path: string): string {
  return withBase(path);
}

export function withBase(path: string, base = BASE): string {
  return base + path;
}

export function stripBase(path: string, base = BASE): string {
  if (!base || (path !== base && !path.startsWith(base + '/'))) return path;
  return path.slice(base.length) || '/';
}

// href is a route as a link: its path with the folder the app is served from.
export function href(r: Route): string {
  return withBase(routePath(r));
}

// Paths are /db/<name> and /db/<name>/table/<name>; names are percent-encoded so any character works.
export function parseRoute(path: string, search = ''): Route {
  const parts = path.split('/').filter(Boolean);
  if (parts[0] === 'server') {
    return { server: parts[1] && /^[a-z]+$/.test(parts[1]) ? parts[1] : 'overview' };
  }
  if (parts[0] === 'sql') {
    const db = new URLSearchParams(search).get('db');
    return db ? { sql: true, db } : { sql: true };
  }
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
    if (table !== undefined) {
      const params = new URLSearchParams(search);
      const r: Route = { db, table };
      if (parts.length === 5 && /^[a-z]+$/.test(parts[4])) r.tabletab = parts[4];
      const schema = params.get('schema');
      if (schema) r.schema = schema;
      const filters = parseFilters(params.get('f'));
      if (filters) r.filters = filters;
      const q = params.get('q');
      if (q) r.search = q;
      return r;
    }
  }
  if (parts[2] === 'designer') return { db, designer: true };
  if (parts.length === 3 && /^[a-z]+$/.test(parts[2]) && parts[2] !== 'table') return { db, dbtab: parts[2] };
  return { db };
}

function parseFilters(v: string | null): Filter[] | undefined {
  if (!v) return undefined;
  try {
    const list = JSON.parse(v);
    if (!Array.isArray(list)) return undefined;
    const ok = list.filter(
      (f) => f && typeof f.column === 'string' && typeof f.op === 'string' && typeof f.value === 'string',
    );
    return ok.length ? ok.map((f) => ({ column: f.column, op: f.op, value: f.value })) : undefined;
  } catch {
    return undefined;
  }
}

export function routePath(r: Route): string {
  if (r.server) return r.server === 'overview' ? '/server' : `/server/${r.server}`;
  if (r.sql) return r.db ? `/sql?db=${encodeURIComponent(r.db)}` : '/sql';
  if (!r.db) return '/';
  const db = `/db/${encodeURIComponent(r.db)}`;
  if (r.designer) return `${db}/designer`;
  if (r.dbtab) return `${db}/${r.dbtab}`;
  if (r.table === undefined) return db;
  const path = `${db}/table/${encodeURIComponent(r.table)}${r.tabletab ? `/${r.tabletab}` : ''}`;
  const params = new URLSearchParams();
  if (r.schema) params.set('schema', r.schema);
  if (r.filters?.length) params.set('f', JSON.stringify(r.filters));
  if (r.search) params.set('q', r.search);
  const qs = params.toString();
  return qs ? `${path}?${qs}` : path;
}

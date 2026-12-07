// SPDX-License-Identifier: GPL-3.0-or-later

import type { Route } from './route';

export interface Tab {
  id: string;
  route: Route;
  // pg marks the tabs that work on PostgreSQL so far
  pg?: boolean;
  // pgLabel names the tab on PostgreSQL where it shows that server's counterpart
  pgLabel?: string;
}

// The server tabs, in the order phpMyAdmin users know them.
export const SERVER_TABS: Tab[] = [
  { id: 'databases', route: { server: 'databases' }, pg: true },
  { id: 'sql', route: { sql: true }, pg: true },
  { id: 'status', route: { server: 'overview' }, pg: true },
  { id: 'users', route: { server: 'users' }, pg: true },
  { id: 'export', route: { server: 'export' } },
  { id: 'import', route: { server: 'import' } },
  { id: 'settings', route: { server: 'settings' }, pg: true },
  { id: 'replication', route: { server: 'replication' }, pg: true },
  { id: 'variables', route: { server: 'variables' }, pg: true, pgLabel: 'pg_settings' },
  { id: 'charsets', route: { server: 'charsets' }, pg: true, pgLabel: 'collations' },
  { id: 'engines', route: { server: 'engines' } },
  { id: 'plugins', route: { server: 'plugins' }, pg: true, pgLabel: 'extensions' },
];

// serverTabs are the server tabs for this session: PostgreSQL's so far, and none for accounts when a panel
// that manages them embeds Gavran.
export function serverTabs(postgres: boolean, embedded: boolean): Tab[] {
  return SERVER_TABS.filter((t) => (!postgres || t.pg) && !(embedded && t.id === 'users'));
}

// the pages under the Status tab
export const STATUS_TABS = ['overview', 'processes', 'status'];

const UNDER: Record<string, string> = { overview: 'status', processes: 'status', status: 'status', collations: 'charsets' };

// activeServerTab names the server tab a route sits under; null on the home page and inside a database.
export function activeServerTab(r: Route): string | null {
  if (r.sql) return r.db ? null : 'sql';
  if (r.server) return UNDER[r.server] ?? r.server;
  return null;
}

// dbTabs are the database tabs, in phpMyAdmin's order; Structure is the database page itself.
export function dbTabs(db: string, postgres = false): Tab[] {
  const at = (dbtab: string): Route => ({ db, dbtab });
  const all: Tab[] = [
    { id: 'structure', route: { db }, pg: true },
    { id: 'sql', route: { sql: true, db }, pg: true },
    { id: 'search', route: at('search'), pg: true },
    { id: 'query', route: at('query') },
    { id: 'export', route: at('export'), pg: true },
    { id: 'import', route: at('import'), pg: true },
    { id: 'operations', route: at('operations'), pg: true },
    { id: 'privileges', route: at('privileges'), pg: true },
    { id: 'routines', route: at('routines') },
    { id: 'events', route: at('events') },
    { id: 'triggers', route: at('triggers') },
    { id: 'designer', route: { db, designer: true } },
  ];
  return postgres ? all.filter((t) => t.pg) : all;
}

// activeDbTab names the database tab a route sits under; null outside a database or inside a table.
export function activeDbTab(r: Route): string | null {
  if (r.db === undefined || r.table !== undefined) return null;
  if (r.sql) return 'sql';
  if (r.designer) return 'designer';
  return r.dbtab ?? 'structure';
}

// tableTabs are the table tabs, in phpMyAdmin's order; Browse is the table page itself.
export function tableTabs(db: string, table: string, postgres = false, schema?: string): Tab[] {
  const with_ = (r: Route): Route => (schema ? { ...r, schema } : r);
  const at = (tabletab: string): Route => with_({ db, table, tabletab });
  const all: Tab[] = [
    { id: 'browse', route: with_({ db, table }), pg: true },
    { id: 'structure', route: at('structure'), pg: true },
    { id: 'sql', route: { sql: true, db }, pg: true },
    { id: 'search', route: at('search'), pg: true },
    { id: 'insert', route: at('insert'), pg: true },
    { id: 'export', route: at('export'), pg: true },
    { id: 'import', route: at('import'), pg: true },
    { id: 'privileges', route: at('privileges'), pg: true },
    { id: 'operations', route: at('operations'), pg: true },
    { id: 'triggers', route: at('triggers') },
  ];
  return postgres ? all.filter((t) => t.pg) : all;
}

export function activeTableTab(r: Route): string | null {
  if (r.db === undefined || r.table === undefined) return null;
  return r.tabletab ?? 'browse';
}

// SPDX-License-Identifier: GPL-3.0-or-later

import type { Route } from './route';

export interface Tab {
  id: string;
  route: Route;
}

// The server tabs, in the order phpMyAdmin users know them.
export const SERVER_TABS: Tab[] = [
  { id: 'databases', route: { server: 'databases' } },
  { id: 'sql', route: { sql: true } },
  { id: 'status', route: { server: 'overview' } },
  { id: 'users', route: { server: 'users' } },
  { id: 'export', route: { server: 'export' } },
  { id: 'import', route: { server: 'import' } },
  { id: 'settings', route: { server: 'settings' } },
  { id: 'replication', route: { server: 'replication' } },
  { id: 'variables', route: { server: 'variables' } },
  { id: 'charsets', route: { server: 'charsets' } },
  { id: 'engines', route: { server: 'engines' } },
  { id: 'plugins', route: { server: 'plugins' } },
];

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
export function dbTabs(db: string): Tab[] {
  const at = (dbtab: string): Route => ({ db, dbtab });
  return [
    { id: 'structure', route: { db } },
    { id: 'sql', route: { sql: true, db } },
    { id: 'search', route: at('search') },
    { id: 'query', route: at('query') },
    { id: 'export', route: at('export') },
    { id: 'import', route: at('import') },
    { id: 'operations', route: at('operations') },
    { id: 'privileges', route: at('privileges') },
    { id: 'routines', route: at('routines') },
    { id: 'events', route: at('events') },
    { id: 'triggers', route: at('triggers') },
    { id: 'designer', route: { db, designer: true } },
  ];
}

// activeDbTab names the database tab a route sits under; null outside a database or inside a table.
export function activeDbTab(r: Route): string | null {
  if (r.db === undefined || r.table !== undefined) return null;
  if (r.sql) return 'sql';
  if (r.designer) return 'designer';
  return r.dbtab ?? 'structure';
}

// tableTabs are the table tabs, in phpMyAdmin's order; Browse is the table page itself.
export function tableTabs(db: string, table: string): Tab[] {
  const at = (tabletab: string): Route => ({ db, table, tabletab });
  return [
    { id: 'browse', route: { db, table } },
    { id: 'structure', route: at('structure') },
    { id: 'sql', route: { sql: true, db } },
    { id: 'search', route: at('search') },
    { id: 'insert', route: at('insert') },
    { id: 'export', route: at('export') },
    { id: 'import', route: at('import') },
    { id: 'privileges', route: at('privileges') },
    { id: 'operations', route: at('operations') },
    { id: 'triggers', route: at('triggers') },
  ];
}

export function activeTableTab(r: Route): string | null {
  if (r.db === undefined || r.table === undefined) return null;
  return r.tabletab ?? 'browse';
}

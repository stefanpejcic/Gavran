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

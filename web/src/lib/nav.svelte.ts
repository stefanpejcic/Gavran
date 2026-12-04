// SPDX-License-Identifier: GPL-3.0-or-later

import { api } from './api';

export interface DatabaseInfo {
  name: string;
  tables: number;
  size: number;
}

export interface TableInfo {
  // schema is a PostgreSQL table's schema; MySQL tables have none
  schema?: string;
  name: string;
  view: boolean;
  engine: string;
  rows: number | null;
  dataSize: number;
  indexSize: number;
  collation: string;
  comment: string;
}

export interface ServerInfo {
  name: string;
  account: string;
  server: { flavor: string; version: string };
}

const state = $state<{
  server: ServerInfo | null;
  databases: DatabaseInfo[] | null;
  tables: Record<string, TableInfo[]>;
  error: unknown;
}>({ server: null, databases: null, tables: {}, error: null });

export const nav = {
  get server() {
    return state.server;
  },
  // postgres tells the pages to offer only what works on PostgreSQL so far
  get postgres() {
    return state.server?.server.flavor === 'postgresql';
  },
  get databases() {
    return state.databases;
  },
  get error() {
    return state.error;
  },
  tablesOf(db: string): TableInfo[] | undefined {
    return state.tables[db];
  },
  async loadServer() {
    state.server = await api<ServerInfo>('GET', '/api/server');
  },
  async loadDatabases() {
    try {
      state.databases = await api<DatabaseInfo[]>('GET', '/api/databases');
      state.error = null;
    } catch (e) {
      state.error = e;
    }
  },
  async loadTables(db: string) {
    try {
      // the list is fetched before the state is read: reading it first would make a calling effect depend on it,
      // so every answer would start the effect, and the request, again
      const list = await api<TableInfo[]>('GET', `/api/databases/${encodeURIComponent(db)}/tables`);
      state.tables = { ...state.tables, [db]: list };
      state.error = null;
    } catch (e) {
      state.error = e;
    }
  },
  async createDatabase(name: string, collation: string): Promise<string> {
    const res = await api<{ sql: string }>('POST', '/api/databases', { name, collation });
    await nav.loadDatabases();
    return res.sql;
  },
  async dropDatabase(name: string): Promise<string> {
    const res = await api<{ sql: string }>('DELETE', `/api/databases/${encodeURIComponent(name)}`);
    const { [name]: _dropped, ...rest } = state.tables;
    void _dropped;
    state.tables = rest;
    await nav.loadDatabases();
    return res.sql;
  },
  reset() {
    state.server = null;
    state.databases = null;
    state.tables = {};
    state.error = null;
  },
};

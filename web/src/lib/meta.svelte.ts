// SPDX-License-Identifier: GPL-3.0-or-later

import { api } from './api';

export interface Collation {
  name: string;
  charset: string;
  default: boolean;
}

const state = $state<{ collations: Collation[]; defaultCollation: string; engines: string[]; columns: Record<string, Record<string, string[]>> }>({
  collations: [],
  defaultCollation: '',
  engines: [],
  columns: {},
});

// meta caches server lists that forms need and that rarely change during a session.
export const meta = {
  get collations() {
    return state.collations;
  },
  get defaultCollation() {
    return state.defaultCollation;
  },
  get engines() {
    return state.engines;
  },
  columnsOf(db: string): Record<string, string[]> | undefined {
    return state.columns[db];
  },
  async loadCollations() {
    if (state.collations.length) return;
    const r = await api<{ default: string; collations: Collation[] }>('GET', '/api/collations');
    state.collations = r.collations;
    state.defaultCollation = r.default;
  },
  async loadEngines() {
    if (state.engines.length) return;
    state.engines = await api<string[]>('GET', '/api/engines');
  },
  async loadColumns(db: string, force = false) {
    if (state.columns[db] && !force) return;
    state.columns[db] = await api<Record<string, string[]>>('GET', `/api/databases/${encodeURIComponent(db)}/columns`);
  },
};

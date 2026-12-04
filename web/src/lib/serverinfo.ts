// SPDX-License-Identifier: GPL-3.0-or-later

export interface Listing {
  sql: string;
  columns: string[];
  rows: (string | null)[][];
}

export interface Overview {
  version: string;
  uptime: number;
  threadsConnected: number;
  threadsRunning: number;
  maxConnections: number;
  maxUsed: number;
  connections: number;
  abortedConnects: number;
  abortedClients: number;
  bytesReceived: number;
  bytesSent: number;
  questions: number;
  selects: number;
  inserts: number;
  updates: number;
  deletes: number;
  slow: number;
  bufferPool: number;
  // the share of InnoDB page reads served from memory; null before any read
  hitRatio: number | null;
}

function pairs(l: Listing): Map<string, string> {
  const m = new Map<string, string>();
  for (const r of l.rows) if (r[0] !== null) m.set(r[0].toLowerCase(), r[1] ?? '');
  return m;
}

// overview reads the numbers the server overview shows from SHOW GLOBAL STATUS and VARIABLES
export function overview(status: Listing, variables: Listing): Overview {
  const s = pairs(status);
  const v = pairs(variables);
  const n = (m: Map<string, string>, k: string) => Number(m.get(k.toLowerCase()) ?? 0) || 0;
  const requests = n(s, 'Innodb_buffer_pool_read_requests');
  const reads = n(s, 'Innodb_buffer_pool_reads');
  return {
    version: v.get('version') ?? '',
    uptime: n(s, 'Uptime'),
    threadsConnected: n(s, 'Threads_connected'),
    threadsRunning: n(s, 'Threads_running'),
    maxConnections: n(v, 'max_connections'),
    maxUsed: n(s, 'Max_used_connections'),
    connections: n(s, 'Connections'),
    abortedConnects: n(s, 'Aborted_connects'),
    abortedClients: n(s, 'Aborted_clients'),
    bytesReceived: n(s, 'Bytes_received'),
    bytesSent: n(s, 'Bytes_sent'),
    questions: n(s, 'Questions'),
    selects: n(s, 'Com_select'),
    inserts: n(s, 'Com_insert'),
    updates: n(s, 'Com_update'),
    deletes: n(s, 'Com_delete'),
    slow: n(s, 'Slow_queries'),
    bufferPool: n(v, 'innodb_buffer_pool_size'),
    hitRatio: requests > 0 ? 1 - reads / requests : null,
  };
}

export interface PGOverview {
  version: string;
  uptime: number;
  connections: number;
  active: number;
  maxConnections: number;
  commits: number;
  rollbacks: number;
  fetched: number;
  inserted: number;
  updated: number;
  deleted: number;
  deadlocks: number;
  tempBytes: number;
  // the share of block reads served from shared buffers; null before any read
  hitRatio: number | null;
}

// pgOverview reads the one row of PostgreSQL's overview listing, summed over all databases.
export function pgOverview(l: Listing): PGOverview | null {
  const row = l.rows[0];
  if (!row) return null;
  const get = (k: string) => row[l.columns.indexOf(k)] ?? '';
  const n = (k: string) => Number(get(k)) || 0;
  const hit = n('blks_hit');
  const read = n('blks_read');
  return {
    // version() reads "PostgreSQL 17.2 (Debian ...) on x86_64 ..."; the part before " on " says enough
    version: get('version').split(' on ')[0],
    uptime: n('uptime'),
    connections: n('connections'),
    active: n('active'),
    maxConnections: n('max_connections'),
    commits: n('commits'),
    rollbacks: n('rollbacks'),
    fetched: n('tup_fetched'),
    inserted: n('tup_inserted'),
    updated: n('tup_updated'),
    deleted: n('tup_deleted'),
    deadlocks: n('deadlocks'),
    tempBytes: n('temp_bytes'),
    hitRatio: hit + read > 0 ? hit / (hit + read) : null,
  };
}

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

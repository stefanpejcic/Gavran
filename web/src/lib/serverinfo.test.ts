// SPDX-License-Identifier: GPL-3.0-or-later

import { describe, expect, it } from 'vitest';
import { overview, pgOverview } from './serverinfo';

const list = (rows: [string, string][]) => ({ sql: '', columns: ['Variable_name', 'Value'], rows });

describe('overview', () => {
  it('reads status and variables, names in any case', () => {
    const o = overview(
      list([
        ['Uptime', '3600'],
        ['THREADS_CONNECTED', '4'],
        ['Innodb_buffer_pool_read_requests', '1000'],
        ['Innodb_buffer_pool_reads', '10'],
        ['Com_select', 'x'],
      ]),
      list([
        ['max_connections', '151'],
        ['version', '8.4.3'],
      ]),
    );
    expect(o).toMatchObject({ uptime: 3600, threadsConnected: 4, maxConnections: 151, version: '8.4.3', selects: 0, hitRatio: 0.99, bufferPool: 0 });
    expect(overview(list([]), list([])).hitRatio).toBeNull();
  });
});

describe('pgOverview', () => {
  it('reads the summed row', () => {
    const l = {
      sql: '',
      columns: ['started', 'uptime', 'version', 'connections', 'active', 'max_connections', 'commits', 'rollbacks', 'blks_hit', 'blks_read', 'tup_returned', 'tup_fetched', 'tup_inserted', 'tup_updated', 'tup_deleted', 'deadlocks', 'temp_bytes'],
      rows: [['2026-12-01', '3600', 'PostgreSQL 17.2 (Debian 17.2-1) on x86_64-pc-linux-gnu, compiled by gcc', '3', '1', '100', '50', '2', '90', '10', '0', '7', '4', '3', '1', '0', '0']],
    };
    const o = pgOverview(l)!;
    expect(o.version).toBe('PostgreSQL 17.2 (Debian 17.2-1)');
    expect(o.hitRatio).toBe(0.9);
    expect([o.uptime, o.connections, o.maxConnections, o.commits, o.inserted]).toEqual([3600, 3, 100, 50, 4]);
    expect(pgOverview({ sql: '', columns: [], rows: [] })).toBeNull();
  });
});

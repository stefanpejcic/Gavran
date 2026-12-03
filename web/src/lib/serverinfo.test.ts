// SPDX-License-Identifier: GPL-3.0-or-later

import { describe, expect, it } from 'vitest';
import { overview } from './serverinfo';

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

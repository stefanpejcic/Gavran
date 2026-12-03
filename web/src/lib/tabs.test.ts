// SPDX-License-Identifier: GPL-3.0-or-later

import { describe, expect, it } from 'vitest';
import { SERVER_TABS, STATUS_TABS, activeServerTab } from './tabs';

describe('server tabs', () => {
  it('come in the order people know', () => {
    expect(SERVER_TABS.map((x) => x.id)).toEqual(['databases', 'sql', 'status', 'users', 'export', 'import', 'settings', 'replication', 'variables', 'charsets', 'engines', 'plugins']);
    expect(STATUS_TABS).toEqual(['overview', 'processes', 'status']);
  });
  it('mark the tab a route belongs to', () => {
    expect(activeServerTab({})).toBeNull();
    expect(activeServerTab({ server: 'overview' })).toBe('status');
    expect(activeServerTab({ server: 'processes' })).toBe('status');
    expect(activeServerTab({ server: 'collations' })).toBe('charsets');
    expect(activeServerTab({ server: 'users' })).toBe('users');
    expect(activeServerTab({ sql: true })).toBe('sql');
    expect(activeServerTab({ sql: true, db: 'shop' })).toBeNull();
    expect(activeServerTab({ db: 'shop' })).toBeNull();
  });
});

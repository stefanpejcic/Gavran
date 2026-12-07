// SPDX-License-Identifier: GPL-3.0-or-later

import { describe, expect, it } from 'vitest';
import { SERVER_TABS, STATUS_TABS, activeDbTab, activeServerTab, activeTableTab, dbTabs, serverTabs, tableTabs } from './tabs';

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

describe('database tabs', () => {
  it('come in the order people know and point at this database', () => {
    expect(dbTabs('shop').map((x) => x.id)).toEqual(['structure', 'sql', 'search', 'query', 'export', 'import', 'operations', 'privileges', 'routines', 'events', 'triggers', 'designer']);
    expect(dbTabs('shop')[1].route).toEqual({ sql: true, db: 'shop' });
  });
  it('mark the tab a route belongs to', () => {
    expect(activeDbTab({ db: 'shop' })).toBe('structure');
    expect(activeDbTab({ db: 'shop', dbtab: 'events' })).toBe('events');
    expect(activeDbTab({ db: 'shop', designer: true })).toBe('designer');
    expect(activeDbTab({ sql: true, db: 'shop' })).toBe('sql');
    expect(activeDbTab({ db: 'shop', table: 't' })).toBeNull();
    expect(activeDbTab({})).toBeNull();
  });
});

describe('table tabs', () => {
  it('come in the order people know', () => {
    expect(tableTabs('shop', 't').map((x) => x.id)).toEqual(['browse', 'structure', 'sql', 'search', 'insert', 'export', 'import', 'privileges', 'operations', 'triggers']);
    expect(tableTabs('shop', 't')[0].route).toEqual({ db: 'shop', table: 't' });
  });
  it('mark the tab a route belongs to', () => {
    expect(activeTableTab({ db: 'shop', table: 't' })).toBe('browse');
    expect(activeTableTab({ db: 'shop', table: 't', tabletab: 'insert' })).toBe('insert');
    expect(activeTableTab({ db: 'shop' })).toBeNull();
  });
});

describe('PostgreSQL tabs', () => {
  it('offers only what works on PostgreSQL so far', () => {
    expect(SERVER_TABS.filter((t) => t.pg).map((t) => t.id)).toEqual(['databases', 'sql', 'status', 'users', 'settings', 'replication', 'variables', 'charsets', 'plugins']);
    expect(dbTabs('shop', true).map((t) => t.id)).toEqual(['structure', 'sql', 'search', 'export', 'import', 'operations', 'privileges']);
    const tabs = tableTabs('shop', 'daily_sales', true, 'reports');
    expect(tabs.map((t) => t.id)).toEqual(['browse', 'structure', 'sql', 'search', 'insert', 'export', 'import', 'privileges', 'operations']);
    expect(tabs[1].route).toEqual({ db: 'shop', table: 'daily_sales', tabletab: 'structure', schema: 'reports' });
  });
});

describe('serverTabs', () => {
  it('leaves user accounts to the panel that embeds Gavran', () => {
    expect(serverTabs(false, false).map((t) => t.id)).toContain('users');
    expect(serverTabs(false, true).map((t) => t.id)).not.toContain('users');
    expect(serverTabs(true, true).map((t) => t.id)).toEqual(['databases', 'sql', 'status', 'settings', 'replication', 'variables', 'charsets', 'plugins']);
  });
});

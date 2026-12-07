// SPDX-License-Identifier: GPL-3.0-or-later

import { describe, expect, it } from 'vitest';
import { parseRoute, readBase, routePath } from './route';

describe('routes', () => {
  it('round-trips odd names', () => {
    for (const r of [{}, { db: 'shop' }, { db: 'shop', table: 'orders' }, { db: 'a/b c', table: "<script>'x'</script>" }, { db: '100%', table: 'ћирилица' }]) {
      expect(parseRoute(routePath(r))).toEqual(r);
    }
  });
  it('carries filters and the SQL editor', () => {
    const r = { db: 'shop', table: 'orders', filters: [{ column: 'customer_id', op: 'eq', value: '1' }] };
    const [path, search] = routePath(r).split('?');
    expect(parseRoute(path, '?' + search)).toEqual(r);
    expect(parseRoute('/sql', '?db=shop')).toEqual({ sql: true, db: 'shop' });
    expect(parseRoute('/server')).toEqual({ server: 'overview' });
    expect(parseRoute(routePath({ server: 'processes' }))).toEqual({ server: 'processes' });
    expect(parseRoute('/server/../x')).toEqual({ server: 'overview' });
    expect(routePath({ sql: true, db: 'a b' })).toBe('/sql?db=a%20b');
    expect(routePath({ db: 'a b', designer: true })).toBe('/db/a%20b/designer');
    expect(parseRoute('/db/a%20b/designer')).toEqual({ db: 'a b', designer: true });
    expect(parseRoute(routePath({ db: 'a b', dbtab: 'operations' }))).toEqual({ db: 'a b', dbtab: 'operations' });
    expect(parseRoute('/db/shop/Bad')).toEqual({ db: 'shop' });
    expect(parseRoute(routePath({ db: 'shop', table: 'a/b', tabletab: 'operations' }))).toEqual({ db: 'shop', table: 'a/b', tabletab: 'operations' });
    expect(parseRoute('/db/shop/table/t/Nope')).toEqual({ db: 'shop', table: 't' });
    expect(parseRoute('/db/shop/table/t', '?f=nope')).toEqual({ db: 'shop', table: 't' });
    const s = { db: 'shop', table: 'orders', search: '50% & more', filters: [{ column: 'id', op: 'ge', value: '2' }] };
    const [p2, q2] = routePath(s).split('?');
    expect(parseRoute(p2, '?' + q2)).toEqual(s);
  });
  it('ignores unknown or broken paths', () => {
    expect(parseRoute('/')).toEqual({});
    expect(parseRoute('/settings')).toEqual({});
    expect(parseRoute('/db/%E0%A4%A')).toEqual({});
    expect(parseRoute('/db/shop/table/%ZZ')).toEqual({ db: 'shop' });
  });
});

describe('base path', () => {
  it('adds and strips the folder an app is served from', async () => {
    const { stripBase, withBase } = await import('./route');
    expect(withBase('/db/shop', '/Gavran/demo')).toBe('/Gavran/demo/db/shop');
    expect(withBase('/', '/Gavran/demo')).toBe('/Gavran/demo/');
    expect(withBase('/sql?db=a', '')).toBe('/sql?db=a');
    expect(stripBase('/Gavran/demo/db/shop', '/Gavran/demo')).toBe('/db/shop');
    expect(stripBase('/Gavran/demo', '/Gavran/demo')).toBe('/');
    expect(stripBase('/Gavran/demo/', '/Gavran/demo')).toBe('/');
    expect(stripBase('/db/shop', '')).toBe('/db/shop');
    // a path outside the folder is left as it is
    expect(stripBase('/elsewhere', '/Gavran/demo')).toBe('/elsewhere');
  });
});

describe('PostgreSQL schemas', () => {
  it('keeps the schema of a table in the address', () => {
    const r = parseRoute('/db/shop/table/daily_sales/structure', '?schema=reports');
    expect(r).toEqual({ db: 'shop', table: 'daily_sales', tabletab: 'structure', schema: 'reports' });
    expect(routePath(r)).toBe('/db/shop/table/daily_sales/structure?schema=reports');
    expect(routePath({ db: 'shop', table: 'customers', schema: 'public', filters: [{ column: 'id', op: 'eq', value: '1' }] })).toBe(
      '/db/shop/table/customers?schema=public&f=' + encodeURIComponent(JSON.stringify([{ column: 'id', op: 'eq', value: '1' }])),
    );
  });
});

describe('readBase', () => {
  it('prefers the base a panel writes into the page', () => {
    expect(readBase('/cpsess1/3rdparty/gavran/index.php', './')).toBe('/cpsess1/3rdparty/gavran/index.php');
  });
  it('takes a folder from the build, and nothing from a relative build', () => {
    expect(readBase(null, '/Gavran/demo/')).toBe('/Gavran/demo');
    expect(readBase(null, './')).toBe('');
    expect(readBase(null, '/')).toBe('');
  });
});

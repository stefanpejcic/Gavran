// SPDX-License-Identifier: GPL-3.0-or-later

import { describe, expect, it } from 'vitest';
import { DemoUsers } from './users';

describe('demo users', () => {
  it('lists accounts and their grants', () => {
    const u = new DemoUsers();
    expect(u.list().map((a) => `${a.user}@${a.host}`)).toContain('shop_app@10.0.0.%');
    const g = u.grantsOf({ user: 'shop_app', host: '10.0.0.%' });
    expect(g.grants[0].text).toBe('GRANT USAGE ON *.* TO `shop_app`@`10.0.0.%`');
    expect(g.grants[0].revocable).toBe(false);
    expect(g.grants[1].on).toBe('`shop`.*');
  });
  it('lists who may use a database or a table, at which level', () => {
    const u = new DemoUsers();
    u.change('grant', { user: 'shop_app', host: '10.0.0.%', grant: { privileges: ['UPDATE'], database: 'shop', table: 'customers', columns: ['city'] } });
    const db = u.holders('shop');
    expect(db.find((h) => h.user === 'demo')).toMatchObject({ level: 'global', privileges: 'ALL PRIVILEGES', grant: true });
    expect(db.find((h) => h.user === 'shop_app')).toMatchObject({ level: 'database', on: '`shop`.*' });
    expect(db.some((h) => h.level === 'column')).toBe(false);
    expect(db.some((h) => h.on.includes('library'))).toBe(false);
    expect(u.holders('shop', 'customers').find((h) => h.level === 'column')).toMatchObject({ user: 'shop_app', privileges: 'UPDATE (`city`)' });
    expect(u.holders('shop', 'orders').some((h) => h.level === 'column')).toBe(false);
  });
  it('previews without changing, then creates, grants, revokes and drops', () => {
    const u = new DemoUsers();
    const who = { user: "o'neil", host: '%' };
    expect(u.change('create', { ...who, password: 'x', preview: true })).toBe("CREATE USER 'o\\'neil'@'%' IDENTIFIED BY '********'");
    expect(u.list().some((a) => a.user === who.user)).toBe(false);
    u.change('create', { ...who, password: 'x' });
    expect(u.change('grant', { ...who, grant: { privileges: ['select'], database: 'shop', table: 'orders', columns: ['id'] } })).toBe(
      "GRANT SELECT (`id`) ON `shop`.`orders` TO 'o\\'neil'@'%'",
    );
    expect(() => u.change('grant', { ...who, grant: { privileges: ['SUPER'], database: 'shop' } })).toThrow();
    expect(u.grantsOf(who).grants).toHaveLength(2);
    u.change('revoke', { ...who, line: 1 });
    expect(u.grantsOf(who).grants).toHaveLength(1);
    expect(() => u.change('revoke', { ...who, line: 0 })).toThrow();
    u.change('option', { ...who, option: 'lock' });
    expect(u.list().find((a) => a.user === who.user)?.locked).toBe(true);
    u.change('rename', { ...who, to: { user: 'neil', host: 'localhost' } });
    u.change('drop', { user: 'neil', host: 'localhost' });
    expect(u.list().some((a) => a.user === 'neil')).toBe(false);
  });
  it('makes roles and hands them out', () => {
    const u = new DemoUsers();
    u.change('role', { user: '', host: '', name: 'writer' });
    const ran = u.change('grant-role', { user: 'shop_app', host: '10.0.0.%', grantRole: { user: 'writer', host: '%' } });
    expect(ran).toContain('SET DEFAULT ROLE ALL');
    expect(u.grantsOf({ user: 'shop_app', host: '10.0.0.%' }).grants.some((g) => g.roles && g.privileges === '`writer`@`%`')).toBe(true);
  });
});

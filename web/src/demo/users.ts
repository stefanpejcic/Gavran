// SPDX-License-Identifier: GPL-3.0-or-later
// Accounts, roles and grants for the demo, kept in memory the way mysql.user would hold them.

import { DemoError } from './engine';

interface Account {
  user: string;
  host: string;
  locked: boolean;
  expired: boolean;
  plugin: string;
  role: boolean;
}

interface Grant {
  privileges: string;
  on: string;
  grantOption: boolean;
  roles: boolean;
}

interface Who {
  user: string;
  host: string;
  role?: boolean;
}

export interface UserBody extends Who {
  password?: string;
  option?: string;
  to?: Who;
  grant?: { privileges: string[]; database?: string; table?: string; columns?: string[]; grantOption?: boolean };
  line?: number;
  grantRole?: Who;
  name?: string;
  preview?: boolean;
}

export const GLOBAL = ['ALL PRIVILEGES', 'SELECT', 'INSERT', 'UPDATE', 'DELETE', 'CREATE', 'DROP', 'RELOAD', 'SHUTDOWN', 'PROCESS', 'FILE', 'REFERENCES', 'INDEX', 'ALTER', 'SHOW DATABASES', 'SUPER', 'CREATE TEMPORARY TABLES', 'LOCK TABLES', 'EXECUTE', 'REPLICATION SLAVE', 'REPLICATION CLIENT', 'CREATE VIEW', 'SHOW VIEW', 'CREATE ROUTINE', 'ALTER ROUTINE', 'CREATE USER', 'EVENT', 'TRIGGER', 'CREATE TABLESPACE'];
export const DATABASE = ['ALL PRIVILEGES', 'SELECT', 'INSERT', 'UPDATE', 'DELETE', 'CREATE', 'DROP', 'REFERENCES', 'INDEX', 'ALTER', 'CREATE TEMPORARY TABLES', 'LOCK TABLES', 'EXECUTE', 'CREATE VIEW', 'SHOW VIEW', 'CREATE ROUTINE', 'ALTER ROUTINE', 'EVENT', 'TRIGGER'];
export const TABLE = ['ALL PRIVILEGES', 'SELECT', 'INSERT', 'UPDATE', 'DELETE', 'CREATE', 'DROP', 'REFERENCES', 'INDEX', 'ALTER', 'CREATE VIEW', 'SHOW VIEW', 'TRIGGER'];
const COLUMN = ['SELECT', 'INSERT', 'UPDATE', 'REFERENCES'];

const str = (s: string) => "'" + s.replaceAll('\\', '\\\\').replaceAll("'", "\\'") + "'";
const bt = (s: string) => '`' + s.replaceAll('`', '``') + '`';
const acct = (a: Who) => `${str(a.user)}@${str(a.host)}`;
const shown = (a: Who) => `${bt(a.user)}@${bt(a.host)}`;
const key = (a: Who) => JSON.stringify([a.user, a.host]);
const invalid = (msg: string) => new DemoError(400, 'ddl.invalid', msg);

export class DemoUsers {
  private accounts: Account[] = [
    { user: 'demo', host: '%', locked: false, expired: false, plugin: 'caching_sha2_password', role: false },
    { user: 'root', host: 'localhost', locked: false, expired: false, plugin: 'caching_sha2_password', role: false },
    { user: 'shop_app', host: '10.0.0.%', locked: false, expired: false, plugin: 'caching_sha2_password', role: false },
    { user: 'reporting', host: '%', locked: true, expired: false, plugin: 'caching_sha2_password', role: false },
    { user: 'read_only', host: '%', locked: true, expired: false, plugin: 'caching_sha2_password', role: true },
  ];
  private grants = new Map<string, Grant[]>([
    [key({ user: 'demo', host: '%' }), [{ privileges: 'ALL PRIVILEGES', on: '*.*', grantOption: true, roles: false }]],
    [key({ user: 'root', host: 'localhost' }), [{ privileges: 'ALL PRIVILEGES', on: '*.*', grantOption: true, roles: false }]],
    [key({ user: 'shop_app', host: '10.0.0.%' }), [{ privileges: 'SELECT, INSERT, UPDATE, DELETE', on: '`shop`.*', grantOption: false, roles: false }]],
    [key({ user: 'reporting', host: '%' }), [{ privileges: '`read_only`@`%`', on: '', grantOption: false, roles: true }]],
    [key({ user: 'read_only', host: '%' }), [{ privileges: 'SELECT', on: '`shop`.*', grantOption: false, roles: false }, { privileges: 'SELECT', on: '`library`.*', grantOption: false, roles: false }]],
  ]);

  list() {
    return [...this.accounts]
      .sort((a, b) => (a.user + '\u0000' + a.host < b.user + '\u0000' + b.host ? -1 : 1))
      .map((a) => {
        const g = (this.grants.get(key(a)) ?? []).find((x) => x.on === '*.*' && !x.roles);
        return { ...a, password: !a.role, global: g?.privileges ?? 'USAGE', grant: g?.grantOption ?? false };
      });
  }

  // holders answers a Privileges tab: who may use a database, or one of its tables
  holders(db: string, table = '') {
    const out: { user: string; host: string; level: string; on: string; privileges: string; grant: boolean }[] = [];
    const onDb = `${bt(db)}.*`;
    const onTable = `${bt(db)}.${bt(table)}`;
    for (const a of this.list()) {
      for (const g of this.grants.get(key(a)) ?? []) {
        if (g.roles) continue;
        const h = { user: a.user, host: a.host, on: g.on, privileges: g.privileges, grant: g.grantOption };
        if (g.on === '*.*') out.push({ ...h, level: 'global' });
        else if (g.on === onDb) out.push({ ...h, level: 'database' });
        else if (table && g.on === onTable) out.push({ ...h, level: g.privileges.includes('(') ? 'column' : 'table' });
        else if (!table && g.on.startsWith(`${bt(db)}.`) && !g.privileges.includes('(')) out.push({ ...h, level: 'table' });
      }
    }
    const order = ['global', 'database', 'table', 'column'];
    return out.sort((x, y) => order.indexOf(x.level) - order.indexOf(y.level));
  }

  private find(a: Who): Account {
    const found = this.accounts.find((x) => x.user === a.user && x.host === a.host);
    if (!found) throw new DemoError(422, 'db.error', `Operation failed for ${acct(a)}`, 1396);
    return found;
  }

  grantsOf(a: Who) {
    this.find(a);
    const lines = [{ privileges: 'USAGE', on: '*.*', grantOption: false, roles: false }, ...(this.grants.get(key(a)) ?? [])];
    return {
      grants: lines.map((g) => ({
        text: g.roles ? `GRANT ${g.privileges} TO ${shown(a)}` : `GRANT ${g.privileges} ON ${g.on} TO ${shown(a)}${g.grantOption ? ' WITH GRANT OPTION' : ''}`,
        privileges: g.privileges,
        on: g.on,
        roles: g.roles,
        grantOption: g.grantOption,
        revocable: g.privileges !== 'USAGE',
      })),
      privileges: { global: GLOBAL, database: DATABASE, table: TABLE },
    };
  }

  // change answers with the SQL the real server would run; a preview changes nothing.
  change(op: string, b: UserBody): string {
    const who = { user: b.user ?? '', host: b.host ?? '' };
    if (op !== 'role' && (!who.user && !who.host)) throw invalid('invalid account');
    let sql: string;
    let apply: () => void;
    switch (op) {
      case 'create':
        if (!b.password) throw invalid('the account needs a password');
        sql = `CREATE USER ${acct(who)} IDENTIFIED BY '********'`;
        apply = () => this.add({ ...who, locked: false, expired: false, plugin: 'caching_sha2_password', role: false });
        break;
      case 'role': {
        const name = (b.name ?? '').trim();
        if (!name) throw invalid('invalid role name');
        const r = { user: name, host: '%' };
        sql = `CREATE ROLE ${acct(r)}`;
        apply = () => this.add({ ...r, locked: true, expired: true, plugin: 'caching_sha2_password', role: true });
        break;
      }
      case 'password':
        if (!b.password) throw invalid('the password is empty');
        this.find(who);
        sql = `ALTER USER ${acct(who)} IDENTIFIED BY '********'`;
        apply = () => (this.find(who).expired = false);
        break;
      case 'option': {
        const clause = { lock: 'ACCOUNT LOCK', unlock: 'ACCOUNT UNLOCK', expire: 'PASSWORD EXPIRE' }[b.option ?? ''];
        if (!clause) throw invalid(`unknown account option "${b.option}"`);
        const a = this.find(who);
        sql = `ALTER USER ${acct(who)} ${clause}`;
        apply = () => (b.option === 'expire' ? (a.expired = true) : (a.locked = b.option === 'lock'));
        break;
      }
      case 'rename': {
        const to = { user: b.to?.user ?? '', host: b.to?.host ?? '' };
        if (!to.user && !to.host) throw invalid('invalid account');
        const a = this.find(who);
        sql = `RENAME USER ${acct(who)} TO ${acct(to)}`;
        apply = () => {
          if (this.accounts.some((x) => x.user === to.user && x.host === to.host)) throw new DemoError(422, 'db.error', `Operation RENAME USER failed for ${acct(who)}`, 1396);
          const g = this.grants.get(key(who));
          this.grants.delete(key(who));
          if (g) this.grants.set(key(to), g);
          a.user = to.user;
          a.host = to.host;
        };
        break;
      }
      case 'drop':
        this.find(who);
        sql = `DROP USER ${acct(who)}`;
        apply = () => {
          this.accounts = this.accounts.filter((x) => key(x) !== key(who));
          this.grants.delete(key(who));
        };
        break;
      case 'grant': {
        const g = b.grant;
        if (!g?.privileges?.length) throw invalid('no privileges');
        if (g.table && !g.database) throw invalid('a table needs its database');
        if (g.columns?.length && !g.table) throw invalid('columns need a table');
        const allowed = g.columns?.length ? COLUMN : g.table ? TABLE : g.database ? DATABASE : GLOBAL;
        const cols = g.columns?.length ? ` (${g.columns.map(bt).join(', ')})` : '';
        const privs = g.privileges.map((p) => {
          const up = p.trim().toUpperCase();
          if (!allowed.includes(up)) throw invalid(`privilege "${p}" does not apply here`);
          return up + cols;
        });
        const on = g.table ? `${bt(g.database!)}.${bt(g.table)}` : g.database ? `${bt(g.database.replace(/[_%]/g, '\\$&'))}.*` : '*.*';
        this.find(who);
        sql = `GRANT ${privs.join(', ')} ON ${on} TO ${acct(who)}${g.grantOption ? ' WITH GRANT OPTION' : ''}`;
        apply = () => this.addGrant(who, { privileges: privs.join(', '), on, grantOption: !!g.grantOption, roles: false });
        break;
      }
      case 'revoke': {
        const list = this.grantsOf(who).grants;
        const line = list[b.line ?? -1];
        if (!line || !line.revocable) throw new DemoError(400, 'request.invalid');
        sql = line.roles ? `REVOKE ${line.privileges} FROM ${acct(who)}` : `REVOKE ${line.privileges}${line.grantOption ? ', GRANT OPTION' : ''} ON ${line.on} FROM ${acct(who)}`;
        apply = () => {
          const own = this.grants.get(key(who)) ?? [];
          own.splice((b.line ?? 1) - 1, 1);
        };
        break;
      }
      case 'grant-role': {
        const role = { user: b.grantRole?.user ?? '', host: b.grantRole?.host ?? '' };
        const r = this.find(role);
        if (!r.role) throw invalid('not a role');
        this.find(who);
        sql = `GRANT ${acct(role)} TO ${acct(who)};\nSET DEFAULT ROLE ALL TO ${acct(who)}`;
        apply = () => this.addGrant(who, { privileges: shown(role), on: '', grantOption: false, roles: true });
        break;
      }
      default:
        throw new DemoError(404, 'not_found');
    }
    if (!b.preview) apply();
    return sql;
  }

  private add(a: Account) {
    if (this.accounts.some((x) => key(x) === key(a))) throw new DemoError(422, 'db.error', `Operation CREATE USER failed for ${acct(a)}`, 1396);
    this.accounts.push(a);
  }

  private addGrant(a: Who, g: Grant) {
    const own = this.grants.get(key(a)) ?? [];
    if (!own.some((x) => x.on === g.on && x.privileges === g.privileges && x.roles === g.roles)) own.push(g);
    this.grants.set(key(a), own);
  }
}

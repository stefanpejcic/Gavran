// SPDX-License-Identifier: GPL-3.0-or-later
// Views for the demo: the same statements the real server builds, run on SQLite.

import { DemoError, type Engine, q, sq } from './engine';
import { toSQLite } from './query';

export interface ViewBody {
  name?: string;
  definition?: string;
  algorithm?: string;
  security?: string;
  checkOption?: string;
}

const invalid = (msg: string) => new DemoError(400, 'ddl.invalid', msg);

function pick(v: string | undefined, allowed: string[], what: string): string {
  const u = (v ?? '').toUpperCase();
  if (u && !allowed.includes(u)) throw invalid(`unknown ${what} "${v}"`);
  return u;
}

// viewSQL matches ViewSQL in the Go ddl package
export function viewSQL(db: string, b: ViewBody, replace: boolean) {
  const name = b.name ?? '';
  if (!name || name.length > 64 || name.endsWith(' ')) throw invalid(`invalid view name "${name}"`);
  const definition = (b.definition ?? '').trim().replace(/[;\s]+$/, '');
  if (!definition) throw invalid('the view needs a SELECT');
  const algorithm = pick(b.algorithm, ['UNDEFINED', 'MERGE', 'TEMPTABLE'], 'algorithm');
  const security = pick(b.security, ['DEFINER', 'INVOKER'], 'SQL security');
  const checkOption = pick(b.checkOption, ['CASCADED', 'LOCAL'], 'check option');
  let sql = 'CREATE ' + (replace ? 'OR REPLACE ' : '');
  if (algorithm) sql += `ALGORITHM=${algorithm} `;
  if (security) sql += `SQL SECURITY ${security} `;
  sql += `VIEW ${q(db)}.${q(name)} AS ${definition}`;
  if (checkOption) sql += ` WITH ${checkOption} CHECK OPTION`;
  return { sql, name, definition, algorithm, security, checkOption };
}

export function saveView(e: Engine, db: string, b: ViewBody, replace: boolean, preview: boolean): string {
  const v = viewSQL(db, b, replace);
  if (preview) return v.sql;
  if (!replace && e.tableNames(db).includes(v.name)) throw new DemoError(422, 'db.error', `Table '${v.name}' already exists`, 1050);
  e.run(db, 'SAVEPOINT view');
  try {
    if (replace) e.run(db, `DROP VIEW ${sq(v.name)}`);
    e.run(db, `CREATE VIEW ${sq(v.name)} AS ${toSQLite(v.definition)}`);
    // SQLite checks the SELECT only when the view is read, MySQL when it is made
    e.exec(db, `SELECT * FROM ${sq(v.name)} LIMIT 0`);
    e.run(db, 'RELEASE view');
  } catch (err) {
    e.run(db, 'ROLLBACK TO view');
    e.run(db, 'RELEASE view');
    throw err;
  }
  e.meta(db, v.name).view = { definition: v.definition, algorithm: v.algorithm, security: v.security, checkOption: v.checkOption };
  return v.sql;
}

export function readView(e: Engine, db: string, name: string) {
  if (!e.isView(db, name)) throw new DemoError(409, 'ddl.not_view');
  const m = e.meta(db, name).view;
  const definition = m?.definition ?? (/\bAS\b\s*([\s\S]*)$/i.exec(e.createSQL(db, name))?.[1] ?? '').trim();
  return { definition, algorithm: m?.algorithm || 'UNDEFINED', security: m?.security || 'DEFINER', checkOption: m?.checkOption ?? '', definer: '`demo`@`%`' };
}

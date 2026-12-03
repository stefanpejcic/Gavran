// SPDX-License-Identifier: GPL-3.0-or-later
// A stand-in for the Go API: the same routes and JSON shapes, answered from the in-browser database.

import { insert, page, remove, searchWhere, update, value } from './browse';
import { alterTable, copyTable, createTable, dropTable, renameTable, truncateTable } from './ddl';
import { exportCSV, exportRows, exportSQL, importCSV, importJSON, importSQL } from './dump';
import { DemoError, type Engine, q, quoteValue, sq } from './engine';
import { destructive, Session, splitStatements } from './query';
import { readView, saveView, type ViewBody } from './views';
import { DemoUsers, type UserBody } from './users';

const SERVER_NAME = 'Demo';
const json = (status: number, body: unknown) => new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });
const none = () => new Response(null, { status: 204 });

const COLLATIONS = ['utf8mb4_0900_ai_ci', 'utf8mb4_unicode_ci', 'utf8mb4_unicode_520_ci', 'utf8mb4_general_ci', 'utf8mb4_bin', 'latin1_swedish_ci', 'ascii_general_ci'];

export interface Answer {
  response: Response;
  changed: boolean;
}

export class DemoServer {
  private loggedOut = false;
  private users = new DemoUsers();

  constructor(public engine: Engine) {}

  async handle(req: Request): Promise<Answer> {
    const url = new URL(req.url);
    try {
      const response = await this.route(req, url);
      return { response, changed: this.engine.dirty.size > 0 };
    } catch (err) {
      if (err instanceof DemoError) {
        const body: Record<string, unknown> = { error: err.code };
        if (err.number) body.number = err.number;
        if (err.message && err.message !== err.code) body.message = err.message;
        return { response: json(err.status, body), changed: false };
      }
      console.error(err);
      return { response: json(500, { error: 'server.error' }), changed: false };
    }
  }

  private session() {
    return { user: 'demo', server: SERVER_NAME, csrf: 'demo' };
  }

  private async body<T>(req: Request): Promise<T> {
    try {
      return (await req.json()) as T;
    } catch {
      throw new DemoError(400, 'request.invalid');
    }
  }

  private async route(req: Request, url: URL): Promise<Response> {
    const path = url.pathname;
    const m = req.method;
    const e = this.engine;
    if (path === '/healthz') return json(200, { status: 'ok', version: 'demo' });
    if (path === '/api/config') return json(200, { mode: 'fixed', servers: [], sso: false });
    if (path === '/api/login' && m === 'POST') {
      this.loggedOut = false;
      return json(200, this.session());
    }
    if (path === '/api/demo/reset' && m === 'POST') return json(200, { ok: true });
    if (this.loggedOut) return json(401, { error: 'auth.required' });
    if (path === '/api/session') return json(200, this.session());
    if (path === '/api/logout' && m === 'POST') {
      this.loggedOut = true;
      return none();
    }
    if (path === '/api/server') return json(200, { server: { flavor: 'mysql', version: '8.4.0', major: 8, minor: 4, patch: 0 }, name: 'MySQL 8.4.0', account: 'demo@%' });
    if (path === '/api/server/info') {
      const server = {
        version: '8.4.0-gavran-demo', comment: 'In-browser demo database', hostname: 'your-browser', port: 3306, protocol: 10, user: 'demo@localhost', account: 'demo@%',
        charset: 'utf8mb4', collation: COLLATIONS[0], connectionCharset: 'utf8mb4', timeZone: 'SYSTEM', systemTimeZone: Intl.DateTimeFormat().resolvedOptions().timeZone,
        sslCipher: '', uptime: Math.round(performance.now() / 1000), threads: 1, questions: 0,
      };
      return json(200, { name: 'MySQL', server, app: { version: 'demo', go: 'none, this demo runs in the browser', mode: 'fixed', queryTimeout: 30, maxRows: 1000, importMaxSize: 64 << 20 } });
    }
    if (path.startsWith('/api/server/show/')) return json(200, this.listing(path.slice('/api/server/show/'.length)));
    if (path.startsWith('/api/server/processes/')) throw new DemoError(422, 'db.error', 'Unknown thread id', 1094);
    if (path === '/api/server/binlog') throw new DemoError(404, 'server.no_binlog');
    if (path === '/api/users' && m === 'GET') return json(200, this.users.list());
    const holders = /^\/api\/databases\/([^/]+)(?:\/tables\/([^/]+))?\/privileges$/.exec(path);
    if (holders && m === 'GET') return json(200, this.users.holders(decodeURIComponent(holders[1]), holders[2] ? decodeURIComponent(holders[2]) : ''));
    if (path === '/api/users/grants' && m === 'GET') return json(200, this.users.grantsOf({ user: url.searchParams.get('user') ?? '', host: url.searchParams.get('host') ?? '' }));
    if (path.startsWith('/api/users/') && m === 'POST') return json(200, { sql: this.users.change(path.slice('/api/users/'.length), await this.body<UserBody>(req)) });
    if (path === '/api/account/password' && m === 'POST') {
      const b = await this.body<{ password?: string }>(req);
      if (!b.password) throw new DemoError(400, 'ddl.invalid', 'the password is empty');
      return json(200, { sql: "ALTER USER CURRENT_USER() IDENTIFIED BY '********'" });
    }
    if (path === '/api/collations') return json(200, { default: COLLATIONS[0], collations: COLLATIONS.map((name) => ({ name, charset: name.split('_')[0], default: name === COLLATIONS[0] })) });
    if (path === '/api/engines') return json(200, ['InnoDB', 'MyISAM', 'MEMORY']);
    if (path === '/api/query/cancel') return none();
    if (path === '/api/query' && m === 'POST') return this.query(await this.body(req));
    if (path === '/api/databases') {
      if (m === 'GET') return json(200, e.databases());
      const b = await this.body<{ name: string; collation?: string }>(req);
      e.createDatabase(b.name);
      return json(201, { sql: `CREATE DATABASE ${q(b.name)}${b.collation ? ` CHARACTER SET ${b.collation.split('_')[0]} COLLATE ${b.collation}` : ''}` });
    }
    const parts = path.split('/').slice(1).map(decodeURIComponent);
    // api databases {db} [...]
    if (parts[0] !== 'api' || parts[1] !== 'databases' || !parts[2]) throw new DemoError(404, 'not_found');
    const db = parts[2];
    if (parts.length === 3 && m === 'DELETE') {
      e.dropDatabase(db);
      return json(200, { sql: `DROP DATABASE ${q(db)}` });
    }
    if (parts[3] === 'columns') {
      const out: Record<string, string[]> = {};
      for (const t of e.tableNames(db)) out[t] = e.columns(db, t).map((c) => c.name);
      return json(200, out);
    }
    if (parts[3] === 'diagram') {
      const names = [...e.tableNames(db)].sort();
      return json(200, {
        tables: names.map((t) => ({ name: t, view: e.isView(db, t), columns: e.columns(db, t).map((c) => ({ name: c.name, type: c.type, key: c.key, nullable: c.nullable })) })),
        foreignKeys: names.flatMap((t) => e.meta(db, t).foreignKeys.map((f) => ({ table: t, name: f.name, columns: f.columns, refSchema: db, refTable: f.refTable, refColumns: f.refColumns }))),
      });
    }
    if (parts[3] === 'export') return this.exportDB(db, url);
    if (parts[3] === 'copy' && m === 'POST') {
      const b = await this.body<{ name?: string; data?: boolean; rename?: boolean; preview?: boolean }>(req);
      const name = (b.name ?? '').trim();
      if (!name || name === db || name.length > 64) throw new DemoError(400, 'db.invalid_name');
      const sql = [`CREATE DATABASE ${q(name)}`, `-- every table, view, trigger, routine and event of ${q(db)}${b.data ? '' : ', without rows'}`, ...(b.rename ? [`DROP DATABASE ${q(db)}`] : [])].join(';\n');
      if (b.preview) return json(200, { sql });
      e.createDatabase(name);
      const out = importSQL(e, name, exportSQL(e, db, [], { structure: true, data: !!b.data, drop: false }));
      if (out.error) {
        e.dropDatabase(name);
        throw new DemoError(422, 'db.copy_failed', out.error.message);
      }
      if (b.rename) e.dropDatabase(db);
      return json(201, { sql, statements: out.statements });
    }
    if (parts[3] === 'import') return this.importDB(req, db, url);
    if (parts[3] === 'search' && m === 'POST') {
      const b = await this.body<{ term?: string }>(req);
      const term = (b.term ?? '').trim();
      if (!term) throw new DemoError(400, 'search.empty');
      const hits = [];
      for (const t of e.tableNames(db)) {
        const s = searchWhere(e.columns(db, t), term);
        if (!s) continue;
        const count = Number(e.exec(db, `SELECT COUNT(*) FROM ${sq(t)} WHERE ${s.sql}`, s.args).values[0][0]);
        if (count) hits.push({ table: t, count });
      }
      return json(200, hits);
    }
    if (parts[3] === 'maintenance' && m === 'POST') {
      const b = await this.body<{ op?: string; tables?: string[] }>(req);
      const op = String(b.op ?? '').toUpperCase();
      const tables = b.tables ?? [];
      if (!['CHECK', 'ANALYZE', 'OPTIMIZE', 'REPAIR'].includes(op) || !tables.length) throw new DemoError(400, 'ddl.invalid');
      const results = tables.map((t) => {
        if (!e.tableNames(db, false).includes(t)) return { table: `${db}.${t}`, op: op.toLowerCase(), type: 'Error', message: `Table '${db}.${t}' doesn't exist` };
        if (op === 'ANALYZE') e.run(db, `ANALYZE ${sq(t)}`);
        return { table: `${db}.${t}`, op: op.toLowerCase(), type: 'status', message: 'OK' };
      });
      return json(200, { sql: `${op} TABLE ${tables.map((t) => `${q(db)}.${q(t)}`).join(', ')}`, results });
    }
    if (parts[3] === 'triggers' && m === 'GET') {
      const r = e.exec(db, "SELECT name, tbl_name, sql FROM sqlite_master WHERE type = 'trigger' ORDER BY tbl_name, name");
      return json(200, r.values.map(([name, table, sql]) => {
        const head = /\b(BEFORE|AFTER|INSTEAD OF)\s+(INSERT|UPDATE|DELETE)\b/i.exec(String(sql));
        return { name, table, timing: (head?.[1] ?? 'AFTER').toUpperCase(), event: (head?.[2] ?? '').toUpperCase(), statement: /\bBEGIN\b[\s\S]*$/i.exec(String(sql))?.[0] ?? String(sql) };
      }));
    }
    if (parts[3] === 'events' && m === 'GET') return json(200, { scheduler: 'OFF', events: [] });
    if (parts[3] === 'triggers' || parts[3] === 'events') {
      throw new DemoError(422, 'db.error', 'Changing triggers and events needs a real MySQL or MariaDB server; the demo runs on SQLite in your browser.', 1289);
    }
    if (parts[3] === 'routines') {
      // SQLite has no stored routines, so the demo lists none and says so when asked to make one
      if (m === 'GET' && parts.length === 4) return json(200, []);
      throw new DemoError(422, 'db.error', 'Stored procedures and functions need a real MySQL or MariaDB server; the demo runs on SQLite in your browser.', 1289);
    }
    if (parts[3] === 'views' && parts.length === 4 && m === 'POST') {
      const b = await this.body<ViewBody & { preview?: boolean }>(req);
      return json(b.preview ? 200 : 201, { sql: saveView(e, db, b, false, !!b.preview) });
    }
    if (parts[3] !== 'tables') throw new DemoError(404, 'not_found');
    if (parts.length === 4) {
      if (m === 'GET') return json(200, e.tables(db));
      const b = await this.body<Parameters<typeof createTable>[2] & { preview?: boolean }>(req);
      const sql = createTable(e, db, b, !!b.preview);
      return json(b.preview ? 200 : 201, { sql });
    }
    const table = parts[4];
    if (!e.tableNames(db).includes(table)) throw new DemoError(404, 'schema.table_not_found');
    const action = parts.slice(5).join('/');
    if (action === 'structure') return json(200, e.structure(db, table));
    // SQLite has no partitions, so demo tables are never partitioned and changing that needs the real server
    if (action === 'partitions' && m === 'GET') return json(200, { method: '', expression: '', subMethod: '', subExpression: '', partitions: [] });
    if (action === 'partition' || action === 'unpartition' || action.startsWith('partitions/')) throw new DemoError(400, 'demo.real_server');
    if (action === 'view' && m === 'GET') return json(200, readView(e, db, table));
    if (m === 'GET' && action === 'fk-values') {
      const column = url.searchParams.get('column') ?? '';
      const fk = e.meta(db, table).foreignKeys.find((f) => f.columns.length === 1 && f.columns[0] === column);
      if (!fk) throw new DemoError(404, 'browse.no_foreign_key');
      const refCol = fk.refColumns[0];
      const texts = e.columns(db, fk.refTable).filter((c) => c.kind === 'text' && c.name !== refCol).map((c) => c.name);
      const want = url.searchParams.get('display') ?? '';
      const display = texts.includes(want) ? want : (texts[0] ?? '');
      const term = url.searchParams.get('q') ?? '';
      const p = '%' + term.replace(/[\\%_]/g, (x) => '\\' + x) + '%';
      const cond = term ? ` WHERE CAST(${sq(refCol)} AS TEXT) LIKE ? ESCAPE '\\'${display ? ` OR ${sq(display)} LIKE ? ESCAPE '\\'` : ''}` : '';
      const r = e.exec(db, `SELECT CAST(${sq(refCol)} AS TEXT), ${display ? `substr(${sq(display)}, 1, 100)` : 'NULL'} FROM ${sq(fk.refTable)}${cond} ORDER BY ${sq(refCol)} LIMIT 100`, term ? (display ? [p, p] : [p]) : []);
      return json(200, { display, columns: texts, values: r.values.map(([v, l]) => ({ value: String(v), label: l === null ? null : String(l) })), limit: 100 });
    }
    if (m === 'GET' && action === 'rows/value') {
      let key: unknown[];
      try {
        key = JSON.parse(url.searchParams.get('key') ?? '');
      } catch {
        throw new DemoError(400, 'request.invalid');
      }
      const column = url.searchParams.get('column') ?? '';
      const v = value(e, db, table, key, column);
      return new Response(v.data as BodyInit, {
        headers: { 'Content-Type': v.binary ? 'application/octet-stream' : 'text/plain; charset=utf-8', 'Content-Disposition': `attachment; filename="${table}-${column}${v.binary ? '.bin' : '.txt'}"` },
      });
    }
    const b = await this.body<Record<string, unknown>>(req);
    const preview = !!b.preview;
    switch (action) {
      case 'rows/query':
        return json(200, page(e, db, table, b));
      case 'rows':
        return json(201, insert(e, db, table, (b.values ?? {}) as Record<string, unknown>));
      case 'rows/update':
        return json(200, update(e, db, table, b.key as unknown[], (b.values ?? {}) as Record<string, unknown>));
      case 'rows/delete':
        return json(200, remove(e, db, table, b.keys as unknown[][]));
      case 'rows/export':
        return this.exportRows(db, table, b);
      case 'replace': {
        const column = String(b.column ?? '');
        const c = e.columns(db, table).find((x) => x.name === column);
        const find = String(b.find ?? '');
        if (!c || !['text', 'json', 'enum', 'set'].includes(c.kind) || !find) throw new DemoError(400, 'browse.invalid');
        if (e.isView(db, table)) throw new DemoError(409, 'browse.read_only');
        const w = String(b.replace ?? '');
        const lit = `REPLACE(${q(column)}, ${quoteValue(find)}, ${quoteValue(w)})`;
        const sql = `UPDATE ${q(db)}.${q(table)} SET ${q(column)} = ${lit} WHERE ${q(column)} <> ${lit}`;
        const where = ` WHERE ${sq(column)} <> REPLACE(${sq(column)}, ?, ?)`;
        if (preview) return json(200, { sql, rows: Number(e.exec(db, `SELECT COUNT(*) FROM ${sq(table)}${where}`, [find, w]).values[0][0]) });
        const rows = e.run(db, `UPDATE ${sq(table)} SET ${sq(column)} = REPLACE(${sq(column)}, ?, ?)${where}`, [find, w, find, w]);
        return json(200, { sql, rows });
      }
      case 'alter':
        return json(200, { sql: alterTable(e, db, table, b.ops as never, preview) });
      case 'rename':
        return json(200, { sql: renameTable(e, db, table, String(b.database ?? ''), String(b.name ?? ''), preview) });
      case 'copy':
        return json(preview ? 200 : 201, { sql: copyTable(e, db, table, String(b.database ?? ''), String(b.name ?? ''), !!b.data, preview) });
      case 'truncate':
        return json(200, { sql: truncateTable(e, db, table, preview) });
      case 'view':
        if (!e.isView(db, table)) throw new DemoError(409, 'ddl.not_view');
        return json(200, { sql: saveView(e, db, { ...(b as ViewBody), name: table }, true, preview) });
      case 'drop':
        return json(200, { sql: dropTable(e, db, table, preview) });
    }
    throw new DemoError(404, 'not_found');
  }

  // the server pages get small stand-ins, since the browser database has no server around it
  private listing(what: string) {
    const up = String(Math.round(performance.now() / 1000));
    const kv = (rows: [string, string][]) => ({ sql: '', columns: ['Variable_name', 'Value'], rows });
    switch (what) {
      case 'variables':
        return kv([['version', '8.4.0-gavran-demo'], ['max_connections', '151'], ['character_set_server', 'utf8mb4'], ['collation_server', COLLATIONS[0]], ['innodb_buffer_pool_size', '134217728']]);
      case 'status':
        return kv([['Uptime', up], ['Threads_connected', '1'], ['Threads_running', '1'], ['Max_used_connections', '1'], ['Connections', '1'], ['Questions', '0']]);
      case 'processes':
        return { sql: 'SHOW FULL PROCESSLIST', columns: ['Id', 'User', 'Host', 'db', 'Command', 'Time', 'State', 'Info'], rows: [['1', 'demo', 'your-browser', null, 'Query', '0', 'executing', 'SHOW FULL PROCESSLIST']] };
      case 'charsets':
        return { sql: 'SHOW CHARACTER SET', columns: ['Charset', 'Description', 'Default collation', 'Maxlen'], rows: [['utf8mb4', 'UTF-8 Unicode', COLLATIONS[0], '4'], ['latin1', 'cp1252 West European', 'latin1_swedish_ci', '1']] };
      case 'collations':
        return { sql: 'SHOW COLLATION', columns: ['Collation', 'Charset'], rows: COLLATIONS.map((c) => [c, c.split('_')[0]]) };
      case 'engines':
        return { sql: 'SHOW ENGINES', columns: ['Engine', 'Support', 'Comment'], rows: [['InnoDB', 'DEFAULT', 'Here SQLite, in your browser']] };
      case 'plugins':
      case 'primary':
      case 'replica':
        return { sql: '', columns: ['Name'], rows: [] };
      case 'binlogs':
        throw new DemoError(422, 'db.error', 'You are not using binary logging', 1381);
    }
    throw new DemoError(404, 'not_found');
  }

  private query(b: { sql?: string; database?: string; confirmed?: boolean }): Response {
    const sts = splitStatements(b.sql ?? '');
    if (!sts.length) throw new DemoError(400, 'query.empty');
    if (sts.length > 500) throw new DemoError(400, 'query.too_many_statements');
    if (!b.confirmed) {
      const risky = sts.filter((s) => destructive(s.sql)).map((s) => s.sql);
      if (risky.length) return json(409, { error: 'query.confirm', statements: risky });
    }
    const s = new Session(this.engine, b.database ?? '');
    const results = [];
    let stopped = false;
    for (const st of sts) {
      const r = s.run(st);
      results.push(r);
      if (r.error) {
        stopped = results.length < sts.length;
        break;
      }
    }
    return json(200, { results, stopped });
  }

  private async exportDB(db: string, url: URL): Promise<Response> {
    const p = url.searchParams;
    let tables: string[];
    try {
      tables = p.get('tables') ? JSON.parse(p.get('tables')!) : [];
    } catch {
      throw new DemoError(400, 'request.invalid');
    }
    const format = p.get('format');
    const one = format === 'csv' || format === 'json' || format === 'md';
    if ((format !== 'sql' && !one) || (one && tables.length !== 1)) throw new DemoError(400, 'request.invalid', format === 'xlsx' ? 'Excel export needs the real server.' : '');
    const text =
      format === 'csv'
        ? exportCSV(this.engine, db, tables[0])
        : format === 'json' || format === 'md'
          ? exportRows(this.engine, db, tables[0], format)
          : exportSQL(this.engine, db, tables, { structure: p.get('structure') !== '0', data: p.get('data') !== '0', drop: p.get('drop') !== '0' });
    const stamp = new Date().toISOString().replace(/[-:]/g, '').replace('T', '-').slice(0, 15);
    let name = `${db}${tables.length === 1 ? '-' + tables[0] : ''}-${stamp}.${format}`;
    let body: BodyInit = text;
    if (p.get('gzip') === '1') {
      name += '.gz';
      body = new Blob([text]).stream().pipeThrough(new CompressionStream('gzip'));
    }
    return new Response(body, { headers: { 'Content-Type': 'application/octet-stream', 'Content-Disposition': `attachment; filename="${name}"` } });
  }

  private exportRows(db: string, table: string, b: Record<string, unknown>): Response {
    const keys = b.keys as unknown[][];
    const key = this.engine.key(db, table);
    if (!key || !Array.isArray(keys) || !keys.length) throw new DemoError(400, 'request.invalid');
    const cols = this.engine.columns(db, table);
    const conds: string[] = [];
    const args: unknown[] = [];
    for (const k of keys) {
      conds.push('(' + key.map((n) => `${sq(n)} = ?`).join(' AND ') + ')');
      key.forEach((n, i) => args.push(this.engine.writeValue(cols.find((c) => c.name === n)!, k[i])));
    }
    const where = ' WHERE ' + conds.join(' OR ');
    let text: string;
    if (b.format === 'csv') text = exportCSV(this.engine, db, table, where, args);
    else if (b.format === 'json' || b.format === 'md') text = exportRows(this.engine, db, table, b.format, where, args);
    else {
      const r = this.engine.exec(db, `SELECT * FROM ${sq(table)}${where}`, args as never[]);
      text = r.values.map((row) => `INSERT INTO ${q(table)} (${r.columns.map(q).join(', ')}) VALUES (${row.map(quoteValue).join(', ')});`).join('\n') + '\n';
    }
    return new Response(text, { headers: { 'Content-Disposition': `attachment; filename="${db}-${table}-selection.${['csv', 'json', 'md'].includes(String(b.format)) ? b.format : 'sql'}"` } });
  }

  private async importDB(req: Request, db: string, url: URL): Promise<Response> {
    const format = url.searchParams.get('format');
    if (format === 'xlsx') throw new DemoError(400, 'demo.real_server');
    if (format !== 'sql' && format !== 'csv' && format !== 'json') throw new DemoError(400, 'request.invalid');
    let raw = new Uint8Array(await req.arrayBuffer());
    if (raw[0] === 0x1f && raw[1] === 0x8b) raw = new Uint8Array(await new Response(new Blob([raw]).stream().pipeThrough(new DecompressionStream('gzip'))).arrayBuffer());
    const text = new TextDecoder().decode(raw);
    const table = url.searchParams.get('table') ?? '';
    const out = format === 'csv' ? importCSV(this.engine, db, table, text) : format === 'json' ? importJSON(this.engine, db, table, text) : importSQL(this.engine, db, text);
    const progress = { statements: out.statements, bytes: raw.length };
    const lines = [JSON.stringify({ progress })];
    lines.push(JSON.stringify(out.error ? { error: out.error, progress } : { done: progress }));
    return new Response(lines.join('\n') + '\n', { headers: { 'Content-Type': 'application/x-ndjson' } });
  }
}

// statements is re-exported for tests that split like the server
export { splitStatements };

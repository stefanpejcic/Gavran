// SPDX-License-Identifier: GPL-3.0-or-later
// The PostgreSQL half of the demo: PostgreSQL itself (PGlite) and Gavran's own Go API, both as WebAssembly in the service
// worker. Nothing of this half is imitated, so it answers exactly as a server would.

import { PGlite } from '@electric-sql/pglite';
import 'virtual:wasm-exec';
import { DATABASES, ROLES } from './seed-postgres';

interface Answer {
  status: number;
  headers: [string, string][];
  body: Uint8Array;
}
type Handle = (method: string, path: string, headers: [string, string][], body: Uint8Array) => Promise<Answer>;
declare const Go: new () => { importObject: WebAssembly.Imports; run(i: WebAssembly.Instance): Promise<void> };
declare const gavranStart: (start: unknown, exec: unknown, key: Uint8Array, server: string) => Handle | string;

// the database every server has; connections to it only read what all databases share
const HOME = 'postgres';

export class PostgresDemo {
  private pg!: PGlite;
  private database = '';
  private user = '';
  private handle!: Handle;
  private savedAt = '';

  private constructor(
    private fs: Blob,
    private modules: { pgliteWasmModule: WebAssembly.Module; initdbWasmModule: WebAssembly.Module },
  ) {}

  // start brings the server up from a saved copy of its data directory, or with the made-up data
  static async start(root: string, name: string, key: Uint8Array, saved?: Blob): Promise<PostgresDemo> {
    const file = async (f: string) => {
      const r = await fetch(new URL(f + '.gz', root));
      if (!r.ok || !r.body) throw new Error(`${f}: ${r.status}`);
      return new Response(r.body.pipeThrough(new DecompressionStream('gzip')), { headers: { 'Content-Type': f.endsWith('.wasm') ? 'application/wasm' : 'application/octet-stream' } });
    };
    const wasm = async (f: string) => WebAssembly.compileStreaming(file(f));
    const [api, pgliteWasmModule, initdbWasmModule, fs] = await Promise.all([wasm('gavran.wasm'), wasm('pglite.wasm'), wasm('initdb.wasm'), file('pglite.data').then((r) => r.blob())]);
    const d = new PostgresDemo(fs, { pgliteWasmModule, initdbWasmModule });
    if (saved) await d.open(HOME, saved);
    else await d.seed();
    d.savedAt = await d.position();
    const go = new Go();
    void go.run(await WebAssembly.instantiate(api, go.importObject));
    const handle = gavranStart(d.admit, d.exec, key, name);
    if (typeof handle === 'string') throw new Error(handle);
    d.handle = handle;
    return d;
  }

  // Gavran may hold several connections at once, and changing the database must not happen under another one
  private last: Promise<unknown> = Promise.resolve();
  private alone<T>(run: () => Promise<T>): Promise<T> {
    const mine = this.last.then(run);
    this.last = mine.catch((e) => console.error(e));
    return mine;
  }

  private async open(database: string, data?: Blob) {
    this.pg = await PGlite.create({ ...this.modules, fsBundle: this.fs, loadDataDir: data, database });
    this.database = database;
    this.user = '';
  }

  // one PostgreSQL process serves one database here, so another one means starting it again on the same files
  private async use(database: string) {
    if (database === this.database) return;
    const data = await this.pg.dumpDataDir('none');
    await this.pg.close();
    await this.open(database, data);
  }

  private async seed() {
    await this.open(HOME);
    await this.pg.exec(ROLES);
    for (const { name } of DATABASES) await this.pg.exec(`CREATE DATABASE ${name} OWNER demo`);
    for (const { name, sql } of DATABASES) {
      await this.use(name);
      await this.pg.exec(`SET SESSION AUTHORIZATION demo;\n${sql}\nRESET SESSION AUTHORIZATION;\nANALYZE;`);
    }
  }

  private async position(): Promise<string> {
    return (await this.pg.query<{ at: string }>('SELECT pg_current_wal_lsn()::text AS at')).rows[0].at;
  }

  // admit refuses what PostgreSQL would refuse at sign-in; any password does in a demo
  private admit = (database: string, user: string) => this.alone(async () => {
    const { rows } = await this.pg.query<{ role: boolean | null; db: boolean }>(
      'SELECT (SELECT rolcanlogin FROM pg_roles WHERE rolname = $1) AS role, EXISTS (SELECT FROM pg_database WHERE datname = $2) AS db',
      [user, database],
    );
    if (rows[0].role === null) return { code: '28000', message: `role "${user}" does not exist` };
    if (!rows[0].role) return { code: '28000', message: `role "${user}" is not permitted to log in` };
    return rows[0].db ? null : { code: '3D000', message: `database "${database}" does not exist` };
  });

  private exec = (database: string, user: string, messages: Uint8Array): Promise<Uint8Array> => this.alone(async () => {
    // a database cannot be dropped, renamed or copied while the process is in it, so those run in the home one
    const outside = /\b(CREATE|DROP|ALTER)\s+DATABASE\b/i.test(new TextDecoder().decode(messages.subarray(0, 2000)));
    if (database !== HOME || outside) await this.use(database);
    if (user !== this.user) {
      await this.pg.exec(`RESET SESSION AUTHORIZATION; SET SESSION AUTHORIZATION "${user.replaceAll('"', '""')}"`);
      this.user = user;
    }
    return this.pg.execProtocolRaw(messages, { syncToFs: false });
  });

  async fetch(req: Request, path: string, cookie: string): Promise<{ response: Response; cookie: string }> {
    const headers: [string, string][] = [['Cookie', cookie]];
    for (const h of ['Content-Type', 'X-CSRF-Token', 'Accept']) if (req.headers.has(h)) headers.push([h, req.headers.get(h)!]);
    const a = await this.handle(req.method, path, headers, new Uint8Array(await req.arrayBuffer()));
    // statements typed in the editor may have left a transaction or another role behind; a new connection would not
    await this.alone(async () => {
      await this.pg.exec('ROLLBACK').catch(() => undefined);
      await this.pg.exec('RESET SESSION AUTHORIZATION; DISCARD ALL').catch(() => undefined);
      this.user = '';
    });
    // a page's script cannot be given cookies by a worker, so the worker keeps them
    for (const [name, value] of a.headers) if (name === 'Set-Cookie') cookie = value.split(';')[0];
    const empty = a.status === 204 || a.status === 304;
    return { response: new Response(empty ? null : (a.body as BodyInit), { status: a.status, headers: a.headers.filter(([n]) => n !== 'Set-Cookie') }), cookie };
  }

  // changed returns the data directory when something was written since the last call
  changed(): Promise<Blob | undefined> {
    return this.alone(async () => {
      const at = await this.position();
      if (at === this.savedAt) return undefined;
      this.savedAt = at;
      return this.pg.dumpDataDir('gzip');
    });
  }

  close(): Promise<void> {
    return this.pg.close();
  }
}

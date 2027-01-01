// SPDX-License-Identifier: GPL-3.0-or-later
// Service worker for the demo build: answers the API from a database in the browser, so the real UI runs without a server.
// MySQL is played by SQLite, PostgreSQL is PostgreSQL itself.

import initSqlJs from 'sql.js';
import { Engine } from './engine';
import { PostgresDemo } from './postgres';
import { seed } from './seed';
import { DemoServer } from './server';
import { load, loadPostgres, loadSession, save, savePostgres, type SavedSession, saveSession, STATE_VERSION } from './store';

// the DOM and WebWorker type libraries clash, so only the few pieces used here are typed
interface ExtendableEvent extends Event {
  waitUntil(p: Promise<unknown>): void;
}
interface FetchEvent extends ExtendableEvent {
  request: Request;
  respondWith(r: Promise<Response> | Response): void;
}
interface Scope {
  addEventListener(type: 'install' | 'activate' | 'message', fn: (e: ExtendableEvent) => void): void;
  addEventListener(type: 'fetch', fn: (e: FetchEvent) => void): void;
  skipWaiting(): Promise<void>;
  clients: { claim(): Promise<void> };
  location: Location;
  registration: { scope: string };
}
const sw = self as unknown as Scope;

// the engine file sits next to the worker, wherever the demo is published
const sqlReady = initSqlJs({ locateFile: () => new URL('sql-wasm.wasm', sw.location.href).href });
let server: Promise<DemoServer> | null = null;
// requests run one at a time so two quick clicks cannot interleave their changes
let queue: Promise<unknown> = Promise.resolve();

function current(): Promise<DemoServer> {
  server ??= (async () => {
    const SQL = await sqlReady;
    const saved = await load().catch(() => undefined);
    return new DemoServer(new Engine(SQL, saved?.version === STATE_VERSION ? saved.dbs : seed(SQL)));
  })();
  return server;
}

const MYSQL = 'MySQL';
const POSTGRES = 'PostgreSQL';
const json = (status: number, body: unknown) => new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });

let session: Promise<SavedSession> | null = null;
function currentSession(): Promise<SavedSession> {
  session ??= loadSession()
    .catch(() => undefined)
    .then((s) => s ?? { server: '', user: '', cookie: '', key: crypto.getRandomValues(new Uint8Array(32)) });
  return session;
}

// the PostgreSQL half is several megabytes, so it is only fetched for visitors who pick it
let postgres: Promise<PostgresDemo> | null = null;
function currentPostgres(key: Uint8Array): Promise<PostgresDemo> {
  if (!postgres) {
    const root = new URL('./', sw.location.href).href;
    const start = (saved?: Blob) => PostgresDemo.start(root, POSTGRES, key, saved);
    postgres = loadPostgres()
      .catch(() => undefined)
      .then((saved) => start(saved).catch((e) => (saved ? start() : Promise.reject(e))));
    postgres.catch(() => (postgres = null));
  }
  return postgres;
}

async function reset(s: SavedSession) {
  const fresh = new DemoServer(new Engine(await sqlReady, seed(await sqlReady)));
  server = Promise.resolve(fresh);
  await save(fresh.engine.dump()).catch(() => undefined);
  if (s.server !== POSTGRES) {
    // a PostgreSQL demo left earlier starts over too, the next time it is picked
    await savePostgres(new Blob()).catch(() => undefined);
    await postgres?.then((p) => p.close()).catch(() => undefined);
    postgres = null;
    return;
  }
  await postgres?.then((p) => p.close()).catch(() => undefined);
  postgres = PostgresDemo.start(new URL('./', sw.location.href).href, POSTGRES, s.key);
  await postgres;
}

async function answer(req: Request): Promise<Response> {
  const url = new URL(req.url);
  const path = url.pathname;
  const s = await currentSession();
  if (path === '/api/demo/reset') {
    await reset(s);
    return json(200, { ok: true });
  }
  // the login form offers both servers, like any server list
  if (path === '/api/config') return json(200, { mode: 'list', servers: [MYSQL, POSTGRES], sso: false });
  if (path === '/api/brand') return json(200, { name: 'Gavran', accent: '', logo: false, logoDark: false });
  let target = s.server;
  if (path === '/api/login' && req.method === 'POST') {
    const form = (await req.clone().json()) as { server?: string; user?: string };
    target = form.server ?? '';
    if (target === MYSQL) {
      Object.assign(s, { server: MYSQL, user: form.user || 'demo', cookie: '' });
      await saveSession(s).catch(() => undefined);
    }
  }
  if (target === POSTGRES) {
    const { response, cookie } = await (await currentPostgres(s.key)).fetch(req, path + url.search, s.cookie);
    const signedIn = path === '/api/login' && response.ok;
    const signedOut = path === '/api/logout' && response.ok;
    if (signedIn || signedOut) {
      Object.assign(s, { server: signedIn ? POSTGRES : '', cookie: signedIn ? cookie : '' });
      await saveSession(s).catch(() => undefined);
    }
    return response;
  }
  if (!target) return json(401, { error: 'auth.required' });
  if (path === '/api/login' || path === '/api/session') return json(200, { user: s.user, server: MYSQL, csrf: 'demo' });
  if (path === '/api/logout') {
    s.server = '';
    await saveSession(s).catch(() => undefined);
    return new Response(null, { status: 204 });
  }
  const mysql = await current();
  const { response, changed } = await mysql.handle(req);
  if (changed) {
    mysql.engine.dirty.clear();
    await save(mysql.engine.dump()).catch(() => undefined);
  }
  return response;
}

// PostgreSQL's data directory takes a moment to write out, so that waits until the requests pause
let requests = 0;
async function persist(mine: number) {
  await new Promise((r) => setTimeout(r, 700));
  if (mine !== requests || !postgres) return;
  const run = queue.then(async () => {
    const data = await (await postgres)?.changed();
    if (data) await savePostgres(data);
  });
  queue = run.catch(() => undefined);
  await queue;
}

sw.addEventListener('install', (e) => e.waitUntil(sw.skipWaiting()));
sw.addEventListener('activate', (e) => e.waitUntil(sw.clients.claim()));
// a hard reload leaves the page uncontrolled; the page asks to be taken over again
sw.addEventListener('message', (e) => e.waitUntil(sw.clients.claim()));

// the folder the demo is published in, such as /gavran-demo on GitHub Pages; the API is answered as if at the root
const base = new URL(sw.registration.scope).pathname.replace(/\/$/, '');

sw.addEventListener('fetch', (e) => {
  const url = new URL(e.request.url);
  if (url.origin !== sw.location.origin) return;
  const path = base && url.pathname.startsWith(base + '/') ? url.pathname.slice(base.length) : url.pathname;
  if (path.startsWith('/api/') || path === '/healthz') {
    const req = path === url.pathname ? e.request : new Request(url.origin + path + url.search, e.request);
    const run = queue.then(() => answer(req));
    queue = run.catch((err) => console.error(err));
    const mine = ++requests;
    e.waitUntil(queue.then(() => persist(mine)));
    e.respondWith(run.catch(() => json(500, { error: 'server.error' })));
    return;
  }
  // app routes like /db/shop have no file behind them on a static host
  if (e.request.mode === 'navigate' && !/\.[a-z0-9]+$/i.test(path)) {
    e.respondWith(fetch(sw.registration.scope));
  }
});

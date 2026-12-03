// SPDX-License-Identifier: GPL-3.0-or-later
// Service worker for the demo build: answers the API from a database in the browser, so the real UI runs without a server.

import initSqlJs from 'sql.js';
import { Engine } from './engine';
import { seed } from './seed';
import { DemoServer } from './server';
import { load, save, STATE_VERSION } from './store';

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

async function fresh(): Promise<DemoServer> {
  const SQL = await sqlReady;
  return new DemoServer(new Engine(SQL, seed(SQL)));
}

function current(): Promise<DemoServer> {
  server ??= (async () => {
    const SQL = await sqlReady;
    const saved = await load().catch(() => undefined);
    return new DemoServer(new Engine(SQL, saved?.version === STATE_VERSION ? saved.dbs : seed(SQL)));
  })();
  return server;
}

async function answer(req: Request): Promise<Response> {
  if (new URL(req.url).pathname === '/api/demo/reset') {
    const s = await fresh();
    server = Promise.resolve(s);
    await save(s.engine.dump()).catch(() => undefined);
    return new Response('{"ok":true}', { headers: { 'Content-Type': 'application/json' } });
  }
  const s = await current();
  const { response, changed } = await s.handle(req);
  if (changed) {
    s.engine.dirty.clear();
    await save(s.engine.dump()).catch(() => undefined);
  }
  return response;
}

sw.addEventListener('install', (e) => e.waitUntil(sw.skipWaiting()));
sw.addEventListener('activate', (e) => e.waitUntil(sw.clients.claim()));
// a hard reload leaves the page uncontrolled; the page asks to be taken over again
sw.addEventListener('message', (e) => e.waitUntil(sw.clients.claim()));

sw.addEventListener('fetch', (e) => {
  const url = new URL(e.request.url);
  if (url.origin !== sw.location.origin) return;
  if (url.pathname.startsWith('/api/') || url.pathname === '/healthz') {
    const run = queue.then(() => answer(e.request));
    queue = run.catch(() => undefined);
    e.respondWith(run.catch(() => new Response(JSON.stringify({ error: 'server.error' }), { status: 500 })));
    return;
  }
  // app routes like /db/shop have no file behind them on a static host
  if (e.request.mode === 'navigate' && !/\.[a-z0-9]+$/i.test(url.pathname)) {
    e.respondWith(fetch(sw.registration.scope));
  }
});

// SPDX-License-Identifier: GPL-3.0-or-later
// Local preview of gavrandb.com: builds into _site, rebuilds on a page load when anything in site/ changed, serves on PORT (default 4793).
// node site/serve.mjs

import { execFileSync } from 'node:child_process';
import { createReadStream, existsSync, readdirSync, statSync } from 'node:fs';
import { createServer } from 'node:http';
import { dirname, extname, join, normalize } from 'node:path';
import { fileURLToPath } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const out = join(here, '..', '_site');
const port = Number(process.env.PORT ?? 4793);
const types = {
  '.html': 'text/html; charset=utf-8',
  '.css': 'text/css',
  '.js': 'text/javascript',
  '.svg': 'image/svg+xml',
  '.png': 'image/png',
  '.jpg': 'image/jpeg',
  '.woff2': 'font/woff2',
  '.xml': 'application/xml',
  '.txt': 'text/plain',
};

function build() {
  try {
    execFileSync(process.execPath, [join(here, 'build.mjs'), out], { stdio: 'inherit', env: { ...process.env, GAVRAN_SITE_DRAFTS: '1' } });
  } catch {
    console.error('build failed, serving the previous one');
  }
}

// file watchers miss editors that replace files, so compare modification times instead
function newest(dir) {
  return readdirSync(dir, { withFileTypes: true }).reduce((m, e) => {
    const p = join(dir, e.name);
    return Math.max(m, e.isDirectory() ? newest(p) : statSync(p).mtimeMs);
  }, 0);
}
let built = 0;
function fresh() {
  const t = newest(here);
  if (t > built) {
    built = t;
    build();
  }
}
fresh();

createServer((req, res) => {
  if (!extname(new URL(req.url, 'http://x').pathname)) fresh();
  let path = normalize(decodeURIComponent(new URL(req.url, 'http://x').pathname));
  let file = join(out, path);
  if (!file.startsWith(out)) file = join(out, '404.html');
  if (existsSync(file) && statSync(file).isDirectory()) {
    if (!path.endsWith('/')) {
      res.writeHead(301, { Location: path + '/' }).end();
      return;
    }
    file = join(file, 'index.html');
  }
  const found = existsSync(file);
  if (!found) file = join(out, '404.html');
  res.writeHead(found ? 200 : 404, { 'Content-Type': types[extname(file)] ?? 'application/octet-stream', 'Cache-Control': 'no-store' });
  createReadStream(file).pipe(res);
}).listen(port, () => console.log(`gavrandb.com preview at http://localhost:${port}/`));

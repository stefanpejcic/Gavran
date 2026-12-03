// SPDX-License-Identifier: GPL-3.0-or-later
// Checks a built site before it goes out: every internal link, anchor and image resolves, no {{placeholder}} is left,
// and each page has one title, a description and one h1. node site/check.mjs [siteDir]

import { existsSync, readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';

const root = process.argv[2] ?? join(import.meta.dirname, '..', '_site');
if (!existsSync(join(root, 'index.html'))) {
  console.error(`no built site in ${root}; run node site/build.mjs first`);
  process.exit(2);
}

const pages = (dir) =>
  readdirSync(dir).flatMap((f) => {
    const p = join(dir, f);
    return statSync(p).isDirectory() ? pages(p) : f.endsWith('.html') ? [p] : [];
  });

const files = pages(root);
const ids = new Map(files.map((f) => [f, new Set([...readFileSync(f, 'utf8').matchAll(/\sid="([^"]+)"/g)].map((m) => m[1]))]));
const problems = [];

// the file an internal URL is served from, the way GitHub Pages resolves it
function target(from, url) {
  const path = decodeURIComponent(url.split(/[?#]/)[0]);
  if (!path) return from;
  let p = path.startsWith('/') ? join(root, path) : join(from, '..', path);
  if (existsSync(p) && statSync(p).isDirectory()) p = join(p, 'index.html');
  return p;
}

for (const f of files) {
  const html = readFileSync(f, 'utf8');
  const page = '/' + relative(root, f);
  const note = (msg) => problems.push(`${page}: ${msg}`);

  for (const m of html.matchAll(/\{\{[a-z-]+\}\}/g)) note(`placeholder left: ${m[0]}`);
  if (!/<title>[^<]+<\/title>/.test(html)) note('no title');
  const description = /<meta name="description" content="([^"]*)"/.exec(html)?.[1] ?? '';
  if (!f.endsWith('404.html')) {
    // a description is the search snippet and the llms.txt line, so a lead-in like "Start with the logs:" is not one
    if (!description) note('no description');
    else if (description.length < 50 || description.length > 160 || /:$/.test(description))
      note(`weak description (${description.length} chars; 50 to 160, not ending in a colon): ${description}`);
  }
  const h1 = (html.match(/<h1[\s>]/g) ?? []).length;
  if (h1 !== 1) note(`${h1} h1 elements`);

  // the social image is an absolute URL on the site; it has to be in the build too
  const og = /<meta property="og:image" content="https:\/\/gavrandb\.com([^"]+)"/.exec(html)?.[1];
  if (!og) note('no og:image');
  else if (!existsSync(join(root, og))) note(`og:image points nowhere: ${og}`);

  for (const [, attr, url] of html.matchAll(/\s(href|src)="([^"]+)"/g)) {
    if (/^(https?:|mailto:|data:|#$)/.test(url)) continue;
    const t = target(f, url);
    if (!existsSync(t)) {
      note(`${attr} points nowhere: ${url}`);
      continue;
    }
    const hash = url.split('#')[1];
    if (hash && t.endsWith('.html') && !ids.get(t)?.has(decodeURIComponent(hash))) note(`no #${hash} on ${relative(root, t)}`);
  }
  for (const [, set] of html.matchAll(/\ssrcset="([^"]+)"/g)) {
    for (const part of set.split(',')) {
      const url = part.trim().split(/\s+/)[0];
      if (url && !url.startsWith('http') && !existsSync(target(f, url))) note(`srcset points nowhere: ${url}`);
    }
  }
}

for (const extra of ['robots.txt', 'sitemap.xml', 'llms.txt', 'llms-full.txt', '.well-known/security.txt']) {
  if (!existsSync(join(root, extra))) problems.push(`missing /${extra}`);
}

if (problems.length) {
  console.error(problems.join('\n'));
  console.error(`\n${problems.length} problems in ${files.length} pages`);
  process.exit(1);
}
console.log(`site ok: ${files.length} pages, every link, anchor and image resolves`);

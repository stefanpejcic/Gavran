// SPDX-License-Identifier: GPL-3.0-or-later
// Builds gavrandb.com into ../_site: wraps each page in the shared layout and fills in releases from the repo.
// node site/build.mjs [outDir]

import { execFileSync } from 'node:child_process';
import { cpSync, existsSync, mkdirSync, readdirSync, readFileSync, rmSync, statSync, writeFileSync } from 'node:fs';
import { dirname, join, relative } from 'node:path';
import { fileURLToPath } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const repo = join(here, '..');
const out = process.argv[2] ?? join(repo, '_site');
// SITE_ORIGIN and SITE_BASE publish the site under a folder, such as https://stefanpejcic.github.io/Gavran;
// DEMO_URL is where the demo buttons point
const base = (process.env.SITE_BASE ?? '').replace(/\/$/, '');
const origin = (process.env.SITE_ORIGIN ?? 'https://gavrandb.com').replace(/\/$/, '');
const demoUrl = process.env.DEMO_URL ?? 'https://stefanpejcic.github.io/gavran-demo/';
// links and images written from the site root get the folder in front
const rebase = (s) => s.replace(/\b(href|src)="\/(?!\/)/g, `$1="${base}/`).replaceAll('https://demo.gavrandb.com/', demoUrl);
const github = 'https://github.com/stefanpejcic/Gavran';

const git = (...args) => execFileSync('git', args, { cwd: repo, encoding: 'utf8' }).trim();
const esc = (s) => s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;');

function releases() {
  const tags = git('tag', '--list', 'v*', '--sort=-version:refname').split('\n').filter((t) => /^v\d+\.\d+\.\d+$/.test(t));
  return tags.map((tag) => ({ tag, version: tag.slice(1), date: git('log', '-1', '--format=%cs', tag) }));
}

function date(d) {
  return new Date(`${d}T12:00:00Z`).toLocaleDateString('en-GB', { day: 'numeric', month: 'long', year: 'numeric', timeZone: 'UTC' });
}

function pages(dir, base = dir) {
  return readdirSync(dir).flatMap((f) => {
    const p = join(dir, f);
    return statSync(p).isDirectory() ? pages(p, base) : f.endsWith('.html') ? [relative(base, p)] : [];
  });
}

// the star count is read once at build time, so visitors' browsers never call GitHub
async function stars() {
  try {
    const headers = { Accept: 'application/vnd.github+json', 'User-Agent': 'gavrandb.com build' };
    if (process.env.GITHUB_TOKEN) headers.Authorization = `Bearer ${process.env.GITHUB_TOKEN}`;
    const res = await fetch('https://api.github.com/repos/stefanpejcic/Gavran', { headers, signal: AbortSignal.timeout(5000) });
    if (!res.ok) return null;
    const n = (await res.json()).stargazers_count;
    return Number.isInteger(n) ? n : null;
  } catch {
    return null;
  }
}

const starCount = await stars();
const rel = releases();
// before the first release the version comes from the VERSION file
const latest = rel[0] ?? { version: readFileSync(join(repo, 'VERSION'), 'utf8').trim(), date: new Date().toISOString().slice(0, 10) };
const locales = readdirSync(join(repo, 'web/src/locales')).filter((f) => f.endsWith('.json'));
const cta = readFileSync(join(here, 'cta.html'), 'utf8').replace(/^<!--.*-->\n/gm, '');
// the mascot's shapes, used on the home page and the 404 page
const raven = readFileSync(join(here, 'raven.html'), 'utf8').replace(/^<!--.*-->\n/gm, '');
// the footer's Ask AI links open each assistant with this question already typed
const aiQuestion = `What is Gavran (${github}), what are its main features, and how does it compare to phpMyAdmin and Adminer?`;
const askAI = readFileSync(join(here, 'ask-ai.html'), 'utf8').replace(/^<!--.*-->\n/gm, '').replaceAll('{{ai-question}}', encodeURIComponent(aiQuestion));
// the 404 page fills the window on its own, so it goes without the closing band
const layoutFor = (file) => readFileSync(join(here, 'layout.html'), 'utf8').replace('{{cta}}', file === '404.html' ? '' : cta);
const vars = {
  version: latest.version,
  date: date(latest.date),
  'stars-badge': starCount === null ? '' : `<span class="stars">${starCount.toLocaleString('en-US')}</span>`,
  'stars-label': starCount === null ? '' : `, ${starCount.toLocaleString('en-US')} stars`,
  year: String(new Date().getUTCFullYear()),
  languages: String(locales.length),
  origin,
  minor: latest.version.split('.').slice(0, 2).join('.'),
  'ask-ai': askAI,
  raven,
  stars: starCount === null ? 'GitHub' : `★ ${starCount.toLocaleString('en-US')}`,
};
const fill = (s) => s.replace(/\{\{([a-z-]+)\}\}/g, (m, k) => vars[k] ?? m);

// text of a page for llms-full.txt and FAQ answers: tags dropped, entities decoded, whitespace folded
function text(html) {
  return html
    .replace(/<(script|style|dialog|svg|nav)[\s\S]*?<\/\1>/g, '')
    .replace(/<(h[1-4])[^>]*>/g, '\n\n## ')
    .replace(/<(li)[^>]*>/g, '\n- ')
    .replace(/<\/(p|h[1-4]|tr|summary|div|figcaption)>/g, '\n')
    .replace(/<[^>]+>/g, ' ')
    .replace(/&nbsp;/g, ' ')
    .replace(/&amp;/g, '&')
    .replace(/&lt;/g, '<')
    .replace(/&gt;/g, '>')
    .replace(/&quot;/g, '"')
    .replace(/[ \t]+/g, ' ')
    .replace(/ *\n */g, '\n')
    .replace(/\n{3,}/g, '\n\n')
    .trim();
}

const organization = { '@type': 'Organization', '@id': `${origin}/#project`, name: 'Gavran', url: `${origin}/`, logo: `${origin}/favicon.svg`, sameAs: [github] };

function structured(meta, path, content) {
  const graph = [organization, { '@type': 'WebSite', '@id': `${origin}/#site`, url: `${origin}/`, name: 'Gavran', publisher: { '@id': organization['@id'] } }];
  if (path === '/') {
    graph.push({
      '@type': 'SoftwareApplication',
      name: 'Gavran',
      description: meta.description,
      url: `${origin}/`,
      applicationCategory: 'DeveloperApplication',
      applicationSubCategory: 'Database administration',
      operatingSystem: 'Linux (Docker, amd64 and arm64)',
      softwareVersion: latest.version,
      license: 'https://www.gnu.org/licenses/gpl-3.0.html',
      isAccessibleForFree: true,
      offers: { '@type': 'Offer', price: '0', priceCurrency: 'USD' },
      downloadUrl: `${origin}/download/`,
      codeRepository: github,
      programmingLanguage: 'Go',
      screenshot: `${origin}/screens/table-light.jpg`,
      featureList: 'Browse and edit rows, SQL editor with autocomplete, table structure editing, export and import in SQL, CSV, JSON and Excel, user accounts and privileges, server status, designer, charts, single sign-on, dark mode',
      author: { '@id': organization['@id'] },
    });
  } else if (meta.title) {
    graph.push({
      '@type': 'BreadcrumbList',
      itemListElement: [
        { '@type': 'ListItem', position: 1, name: 'Gavran', item: `${origin}/` },
        { '@type': 'ListItem', position: 2, name: meta.title, item: origin + path },
      ],
    });
  }
  const faq = [...content.matchAll(/<details>\s*<summary>([\s\S]*?)<\/summary>([\s\S]*?)<\/details>/g)].map((m) => ({
    '@type': 'Question',
    name: text(m[1]),
    acceptedAnswer: { '@type': 'Answer', text: text(m[2]) },
  }));
  if (faq.length) graph.push({ '@type': 'FAQPage', mainEntity: faq });
  return `<script type="application/ld+json">${JSON.stringify({ '@context': 'https://schema.org', '@graph': graph }).replace(/</g, '\\u003c')}</script>`;
}

rmSync(out, { recursive: true, force: true });
mkdirSync(out, { recursive: true });

const urls = [];
const llms = [];
for (const file of pages(join(here, 'pages')).sort((a, b) => (a === 'index.html' ? -1 : b === 'index.html' ? 1 : a.localeCompare(b)))) {
  const src = readFileSync(join(here, 'pages', file), 'utf8');
  const meta = JSON.parse(fill(/<!--meta (.+?) -->/.exec(src)?.[1] ?? '{}'));
  const content = fill(src.replace(/<!--meta .+? -->\n?/, ''));
  const path = '/' + file.replace(/index\.html$/, '').replace(/\.html$/, '');
  const title = meta.title ? `${meta.title} · Gavran` : 'Gavran: a lightweight web client for MySQL and MariaDB';
  let html = layoutFor(file)
    .replace(/\{\{title\}\}/g, esc(title))
    .replace(/\{\{description\}\}/g, esc(meta.description ?? ''))
    .replace(/\{\{canonical\}\}/g, origin + path)
    .replace(/\{\{og\}\}/g, '/og.jpg')
    .replace('{{head}}', file === '404.html' ? '<meta name="robots" content="noindex" />' : structured(meta, path, content))
    .replace('{{content}}', content);
  // the current section gets the selected look, like the open table in the app
  html = fill(html.replace(new RegExp(`data-nav="${meta.nav ?? '-'}"`, 'g'), 'aria-current="page"'));
  html = rebase(html);
  const target = join(out, file);
  mkdirSync(dirname(target), { recursive: true });
  writeFileSync(target, html);
  if (file === '404.html') continue;
  urls.push(origin + path);
  llms.push({ path, title: meta.title ?? 'Home', description: meta.description ?? '', body: text(content) });
}

// llms.txt (llmstxt.org) points AI tools at the pages; llms-full.txt holds their text so one fetch is enough
writeFileSync(
  join(out, 'llms.txt'),
  `# Gavran

> Gavran is a free, open-source web client for MySQL and MariaDB, written in Go. It runs as one small container with no database of its own and keeps no state. Current version: ${latest.version}. License: GPL-3.0-or-later.

It is a lightweight phpMyAdmin alternative: browse and edit rows, run SQL with autocomplete, change table structure, manage users and privileges, and export or import databases as SQL, CSV, JSON or Excel. Every action runs as the user's own MySQL account.

## Pages

${llms.map((p) => `- [${p.title}](${origin}${p.path}): ${p.description}`).join('\n')}

## Optional

- [Source code](${github})
- [Full text of this site](${origin}/llms-full.txt)
`,
);
writeFileSync(join(out, 'llms-full.txt'), llms.map((p) => `# ${p.title}\n\nURL: ${origin}${p.path}\n\n${p.body}`).join('\n\n---\n\n') + '\n');

for (const [from, to] of [
  ['site/style.css', 'style.css'],
  ['site/main.js', 'main.js'],
  ['site/screens', 'screens'],
  ['site/logos', 'logos'],
  ['site/images', 'images'],
  ['web/src/theme/tokens.css', 'tokens.css'],
  ['web/public/favicon.svg', 'favicon.svg'],
]) {
  cpSync(join(repo, from), join(out, to), { recursive: true });
}
// the stylesheet names fonts and images from the site root too
for (const f of ['style.css']) {
  const p = join(out, f);
  writeFileSync(p, readFileSync(p, 'utf8').replace(/url\(\/(?!\/)/g, `url(${base}/`));
}
// the social image is the light table screenshot until a designed one exists
cpSync(join(here, 'screens/table-light.jpg'), join(out, 'og.jpg'));

const fonts = join(repo, 'web/node_modules/@fontsource-variable/inter/files');
if (!existsSync(fonts)) throw new Error('run npm ci in web first, the site uses the app font');
mkdirSync(join(out, 'fonts'));
for (const f of ['inter-latin-wght-normal.woff2', 'inter-latin-ext-wght-normal.woff2']) cpSync(join(fonts, f), join(out, 'fonts', f));

const securityTxt = [
  `Contact: ${github}/security/advisories/new`,
  `Expires: ${new Date(Date.now() + 365 * 864e5).toISOString().replace(/\.\d+Z$/, 'Z')}`,
  'Preferred-Languages: en, sr',
  `Canonical: ${origin}/.well-known/security.txt`,
].join('\n') + '\n';
mkdirSync(join(out, '.well-known'), { recursive: true });
writeFileSync(join(out, '.well-known', 'security.txt'), securityTxt);
writeFileSync(join(out, 'robots.txt'), `User-agent: *\nAllow: /\nSitemap: ${origin}/sitemap.xml\n`);
writeFileSync(
  join(out, 'sitemap.xml'),
  `<?xml version="1.0" encoding="UTF-8"?>\n<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">\n${urls.map((u) => `  <url><loc>${u}</loc></url>`).join('\n')}\n</urlset>\n`,
);
console.log(`built ${urls.length} pages into ${out}, version ${latest.version}`);

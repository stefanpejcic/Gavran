// SPDX-License-Identifier: GPL-3.0-or-later
// Compares database clients against the same MySQL in Chromium: page weight, requests and user-visible timings.
// Usage: E2E_PASSWORD=... node bench/pages.mjs gavran=<url> phpmyadmin=<url> adminer=<url> [runs=5]
import { chromium } from '@playwright/test';

const args = Object.fromEntries(process.argv.slice(2).map((a) => a.split('=')));
const RUNS = Number(args.runs ?? 5);
const PASS = process.env.E2E_PASSWORD;

const clients = {
  gavran: {
    login: async (p) => {
      // in list mode the server is chosen first; the bench container has one fixed server
      const server = p.getByTestId('login-server');
      if (await server.count()) await server.selectOption({ label: 'MySQL 8.4' });
      await p.getByTestId('login-user').fill('alice');
      await p.getByTestId('login-password').fill(PASS);
      await p.getByTestId('login-submit').click();
    },
    home: (p) => p.getByTestId('nav-databases').getByText('alice_perf'),
    table: (base) => `${base}/db/alice_perf/table/big`,
    rows: (p) => p.getByTestId('rows-grid').locator('tbody tr').nth(49),
  },
  phpmyadmin: {
    login: async (p) => {
      await p.locator('#input_username').fill('alice');
      await p.locator('#input_password').fill(PASS);
      await p.locator('#input_go').click();
    },
    // its start page shows the server panel once signed in; the database tree may keep alice_perf in a collapsed group
    home: (p) => p.getByText('Database server', { exact: true }),
    table: (base) => `${base}/index.php?route=/sql&db=alice_perf&table=big&pos=0&session_max_rows=50`,
    rows: (p) => p.locator('table.table_results tbody tr').nth(49),
  },
  adminer: {
    login: async (p) => {
      await p.locator('input[name="auth[username]"]').fill('alice');
      await p.locator('input[name="auth[password]"]').fill(PASS);
      await p.locator('input[type=submit][value=Login]').click();
    },
    home: (p) => p.locator('#content').getByText('alice_perf').first(),
    table: (base) => `${base}/?server=mysql84&username=alice&db=alice_perf&select=big&limit=50`,
    rows: (p) => p.locator('#content table tbody tr').nth(49),
  },
};

const median = (xs) => [...xs].sort((a, b) => a - b)[Math.floor(xs.length / 2)];

async function measure(browser, c, url) {
  const ctx = await browser.newContext({ locale: 'en-US', viewport: { width: 1400, height: 900 } });
  const page = await ctx.newPage();
  let requests = 0;
  let bytes = 0;
  page.on('request', () => requests++);
  page.on('requestfinished', async (r) => {
    const s = await r.sizes().catch(() => null);
    if (s) bytes += s.responseBodySize + s.responseHeadersSize;
  });

  await page.goto(url, { waitUntil: 'load' });
  await page.waitForTimeout(300);
  const loginPage = { bytes, requests };

  let t = Date.now();
  await c.login(page);
  await c.home(page).waitFor({ timeout: 30000 });
  const signInMs = Date.now() - t;

  t = Date.now();
  await page.goto(c.table(url));
  await c.rows(page).waitFor({ timeout: 60000 });
  const bigTableMs = Date.now() - t;

  await page.waitForTimeout(500);
  const result = { loginPage, signInMs, bigTableMs, sessionBytes: bytes, sessionRequests: requests };
  await ctx.close();
  return result;
}

const browser = await chromium.launch();
const out = {};
for (const [name, c] of Object.entries(clients)) {
  if (!args[name]) continue;
  const runs = [];
  for (let i = 0; i < RUNS; i++) runs.push(await measure(browser, c, args[name].replace(/\/$/, '')));
  out[name] = {
    loginPageKB: Math.round(median(runs.map((r) => r.loginPage.bytes)) / 1024),
    loginPageRequests: median(runs.map((r) => r.loginPage.requests)),
    signInMs: median(runs.map((r) => r.signInMs)),
    bigTableMs: median(runs.map((r) => r.bigTableMs)),
    sessionKB: Math.round(median(runs.map((r) => r.sessionBytes)) / 1024),
    sessionRequests: median(runs.map((r) => r.sessionRequests)),
  };
}
await browser.close();
console.log(JSON.stringify(out, null, 2));

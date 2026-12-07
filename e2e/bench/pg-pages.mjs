// SPDX-License-Identifier: GPL-3.0-or-later
// Compares PostgreSQL clients in Chromium: page weight, requests and user-visible timings, as pages.mjs does for MySQL.
// Usage: E2E_PASSWORD=... BENCH_PGADMIN_PASSWORD=... node bench/pg-pages.mjs gavran=<url> pgadmin=<url> adminer=<url> pgweb=<url> [runs=5]
// pgweb and pgAdmin have no address for a table: pgweb opens it from its table list, pgAdmin from its object tree,
// which is expanded before the clock starts, so their "open the table" times start one click before the rows.
import { chromium } from '@playwright/test';

const args = Object.fromEntries(process.argv.slice(2).map((a) => a.split('=')));
const RUNS = Number(args.runs ?? 5);
const PASS = process.env.E2E_PASSWORD;

const clients = {
  gavran: {
    login: async (p) => {
      await p.getByTestId('login-user').fill('alice');
      await p.getByTestId('login-password').fill(PASS);
      await p.getByTestId('login-submit').click();
    },
    home: (p) => p.getByTestId('nav-databases').getByText('alice_perf'),
    open: (p, base) => p.goto(`${base}/db/alice_perf/table/big?schema=public`),
    rows: (p) => p.getByTestId('rows-grid').locator('tbody tr').nth(49),
  },
  pgadmin: {
    login: async (p) => {
      await p.locator('input[name=email]').fill('bench@example.com');
      await p.locator('input[name=password]').fill(process.env.BENCH_PGADMIN_PASSWORD);
      await p.getByRole('button', { name: 'Login' }).click();
    },
    home: (p) => p.getByText('Servers', { exact: true }).first(),
    prepare: async (p) => {
      // signing in to pgAdmin does not reach the database: the server asks for the role's password in the tree
      const node = (t) => p.getByText(new RegExp(`^${t}( \\(\\d+\\))?$`)).first();
      // it reopens the tabs of the last session; close them so every run starts alike
      await node('Servers').waitFor();
      await p.waitForTimeout(1500);
      for (let tab = p.locator('.dock-tab').filter({ has: p.locator('[title^="View/Edit Data - public.big"]') }); await tab.count(); ) {
        await tab.first().hover();
        await tab.first().getByRole('button', { name: 'Close' }).click();
        const discard = p.getByRole('button', { name: /^(Don't save|Yes|OK)$/ });
        if (await discard.count()) await discard.first().click();
        await p.waitForTimeout(300);
      }
      await node('Servers').dblclick();
      const dlg = p.locator('[role=dialog]');
      await dlg.locator('input[type=password]').fill(PASS);
      await dlg.getByRole('button', { name: 'OK' }).click();
      const path = ['Databases', 'alice_perf', 'Schemas', 'public', 'Tables', 'big'];
      for (let i = 0; i < path.length - 1; i++) {
        await node(path[i]).waitFor({ timeout: 30000 });
        for (let k = 0; k < 5 && !(await node(path[i + 1]).isVisible()); k++) {
          await node(path[i]).dblclick();
          await p.waitForTimeout(1000);
        }
      }
    },
    open: async (p) => {
      await p.getByText('big', { exact: true }).first().click({ button: 'right' });
      await p.getByText('View/Edit Data', { exact: true }).click();
      await p.getByText('First 100 Rows', { exact: true }).click();
    },
    // the data view is a page of its own in a frame
    rows: (p) => p.locator('iframe').last().contentFrame().getByText('row 10', { exact: true }),
  },
  adminer: {
    login: async (p) => {
      await p.locator('select[name="auth[driver]"]').selectOption('pgsql');
      await p.locator('input[name="auth[server]"]').fill('postgres17');
      await p.locator('input[name="auth[username]"]').fill('alice');
      await p.locator('input[name="auth[password]"]').fill(PASS);
      await p.locator('input[type=submit][value=Login]').click();
    },
    home: (p) => p.locator('#content').getByText('alice_perf').first(),
    open: (p, base) => p.goto(`${base}/?pgsql=postgres17&username=alice&db=alice_perf&ns=public&select=big&limit=50`),
    rows: (p) => p.locator('#content table tbody tr').nth(49),
  },
  pgweb: {
    // its form asks for the database too; sessions mode keeps each browser on its own connection
    login: async (p) => {
      await p.locator('#pg_host').fill('postgres17');
      await p.locator('#pg_user').fill('alice');
      await p.locator('#pg_password').fill(PASS);
      await p.locator('#pg_db').fill('alice_perf');
      await p.locator('#connection_ssl').selectOption('disable');
      await p.locator('#connection_form button[type=submit], #connection_form .open-connection').first().click();
    },
    home: (p) => p.locator('li[data-id="public.big"]'),
    open: (p) => p.locator('li[data-id="public.big"]').click(),
    // it shows 100 rows a page
    rows: (p) => p.locator('#results tbody tr').nth(99),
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

  if (c.prepare) await c.prepare(page);
  t = Date.now();
  await c.open(page, url);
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

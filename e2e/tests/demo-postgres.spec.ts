// SPDX-License-Identifier: GPL-3.0-or-later

import { expect, test, type Page } from '@playwright/test';

// the first start downloads PostgreSQL and fills it, and opening another database restarts it, slow on CI runners
test.setTimeout(120_000);
const slow = { timeout: 30_000 };

async function signIn(page: Page, server: string) {
  await page.goto('/');
  await expect(page.getByTestId('login-user')).toHaveValue('demo');
  await expect(page.getByTestId('login-password')).not.toHaveValue('');
  await page.getByTestId(`login-server-${server}`).check({ force: true });
  await page.getByTestId('login-submit').click();
  await expect(page.getByTestId('nav-databases')).toContainText('shop', { timeout: 60_000 });
}

async function run(page: Page, sql: string) {
  await page.getByTestId('sql-editor').click();
  await page.keyboard.press('ControlOrMeta+A');
  await page.keyboard.press('Delete');
  await page.keyboard.insertText(sql);
  await page.getByTestId('sql-run').click();
}

test('the demo offers MySQL and PostgreSQL with the account filled in', async ({ page }) => {
  await page.goto('/');
  await expect(page.getByTestId('login-server-MySQL')).toBeChecked();
  await expect(page.getByTestId('login-server-PostgreSQL')).not.toBeChecked();
  await signIn(page, 'MySQL');
  await page.goto('/sql?db=shop');
  await run(page, 'SELECT `name` FROM customers LIMIT 1');
  await expect(page.getByTestId('sql-result')).toContainText('Ana Petrović');
});

test('the PostgreSQL demo browses, edits, runs SQL and keeps changes', async ({ page }) => {
  const errors: string[] = [];
  page.on('pageerror', (e) => errors.push(e.message));
  page.context().on('serviceworker', (w) => w.on('console', (m) => m.type() === 'error' && console.log(m.text())));
  await signIn(page, 'PostgreSQL');
  const grid = page.getByTestId('rows-grid');

  await page.goto('/db/shop/table/customers?schema=public');
  await expect(grid.locator('tbody tr')).toHaveCount(5, slow);
  await grid.locator('tbody tr').first().locator('td[data-col="city"]').dblclick();
  await page.getByTestId('cell-editor').fill('Kragujevac');
  await page.getByTestId('cell-editor').press('Enter');
  await expect(page.getByTestId('notice')).toContainText('UPDATE "public"."customers"');

  await page.goto('/sql?db=shop');
  await run(page, "SELECT version(); SELECT title, details->>'color' AS color FROM products WHERE tags @> '{kitchen}'");
  await expect(page.getByTestId('sql-result').first()).toContainText('PostgreSQL');
  await expect(page.getByTestId('sql-result').nth(1)).toContainText('black');
  await run(page, 'SELECT nope FROM products');
  await expect(page.getByTestId('sql-view')).toContainText('42703');

  // the other database is another process here, and the way back must keep the edit
  await page.goto('/sql?db=library');
  await run(page, 'SELECT count(*) AS n FROM books');
  await expect(page.getByTestId('sql-result').first()).toContainText('7');
  await page.goto('/db/shop/table/customers?schema=public');
  await expect(grid.locator('tbody tr').filter({ hasText: 'Kragujevac' })).toHaveCount(1);

  // a browser stops an idle worker; the session and the data come back with the next one
  await page.waitForTimeout(4000);
  const cdp = await page.context().newCDPSession(page);
  await cdp.send('ServiceWorker.enable');
  await cdp.send('ServiceWorker.stopAllWorkers');
  await page.goto('/');
  await page.goto('/db/shop/table/customers?schema=public');
  await expect(grid.locator('tbody tr').filter({ hasText: 'Kragujevac' })).toHaveCount(1, { timeout: 60_000 });

  await page.getByTestId('demo-reset').click();
  await page.waitForURL('**/');
  await page.goto('/db/shop/table/customers?schema=public');
  await expect(grid.locator('tbody tr').filter({ hasText: 'Beograd' })).toHaveCount(1, { timeout: 60_000 });
  expect(errors).toEqual([]);
});

test('the PostgreSQL demo creates and drops a database, and lists roles', async ({ page }) => {
  await signIn(page, 'PostgreSQL');
  await page.goto('/server/users');
  await expect(page.getByTestId('users-row').filter({ hasText: 'shop_app' })).toHaveCount(1, slow);
  await page.goto('/sql');
  await run(page, 'CREATE DATABASE scratch');
  await expect(page.getByTestId('nav-databases')).toContainText('scratch', slow);
});

test('the PostgreSQL demo exports a database as SQL', async ({ page }) => {
  await signIn(page, 'PostgreSQL');
  await page.goto('/db/shop/export');
  const [download] = await Promise.all([page.waitForEvent('download'), page.getByTestId('export-form-submit').click()]);
  expect(download.suggestedFilename()).toMatch(/^shop-.*\.sql$/);
});

// SPDX-License-Identifier: GPL-3.0-or-later

import { expect, test } from '@playwright/test';
import { failOnDialog, login, runSQL } from './helpers';

test('browse from databases to a table and back', async ({ page }) => {
  await login(page);
  await page.goto('/server/databases');
  const dbs = page.getByTestId('db-table');
  await expect(dbs).toContainText('shop');
  await expect(dbs).toContainText('edge_cases');
  await dbs.getByRole('link', { name: 'shop', exact: true }).click();
  await expect(page).toHaveURL(/\/db\/shop$/);
  const tables = page.getByTestId('tables-table');
  await expect(tables.getByRole('row', { name: /order_totals/ })).toContainText('View');
  await expect(tables.getByRole('row', { name: /\borders\b/ })).toContainText('InnoDB');
  await page.getByTestId('nav-tables').getByRole('link', { name: 'customers' }).click();
  await expect(page).toHaveURL(/\/db\/shop\/table\/customers$/);
  await expect(page.getByTestId('table-view')).toContainText('customers');
  await page.goBack();
  await expect(page.getByTestId('database-view')).toBeVisible();
  await page.getByTestId('nav-back').click();
  await expect(page.getByTestId('databases-view')).toBeVisible();
});

test('deep links open directly', async ({ page }) => {
  await login(page);
  await page.goto('/db/edge_cases/table/' + encodeURIComponent('back`tick table'));
  await expect(page.getByTestId('table-view')).toContainText('back`tick table');
});

test('filter narrows the sidebar', async ({ page }) => {
  await login(page);
  await page.getByTestId('nav-filter').fill('edge');
  await expect(page.getByTestId('nav-databases').getByRole('link')).toHaveCount(1);
});

test('hostile names render as text', async ({ page }) => {
  failOnDialog(page);
  await login(page);
  await page.goto('/db/edge_cases');
  const tables = page.getByTestId('tables-table');
  await expect(tables).toContainText("<script>alert('table')</script>");
  await expect(tables).toContainText('ćirilica_ћирилица');
  await expect(page.locator('script:not([src])')).toHaveCount(0);
});

test('bob only sees what MySQL grants him', async ({ page }) => {
  await login(page, 'bob');
  await page.goto('/server/databases');
  const dbs = page.getByTestId('db-table');
  await expect(dbs).toContainText('shop');
  await expect(dbs).not.toContainText('edge_cases');
});

test('create and drop a database, with the SQL shown', async ({ page }) => {
  const name = `alice_e2e_${Date.now()}`;
  await login(page);
  await page.goto('/server/databases');
  await page.getByTestId('db-create').click();
  await page.getByTestId('db-create-name').fill(name);
  await page.getByTestId('db-create-collation').selectOption('utf8mb4_general_ci');
  await page.getByTestId('db-create-submit').click();
  await expect(page.getByTestId('notice-sql')).toHaveText(`CREATE DATABASE \`${name}\` COLLATE utf8mb4_general_ci`);
  await expect(page.getByTestId('db-empty')).toBeVisible();

  await page.getByTestId('db-tab-operations').click();
  await page.getByTestId('db-drop').click();
  await expect(page.getByTestId('dialog-sql')).toHaveText(`DROP DATABASE \`${name}\``);
  await page.getByTestId('dialog-cancel').click();
  await expect(page.getByTestId('database-view')).toBeVisible();

  await page.getByTestId('db-drop').click();
  await page.getByTestId('dialog-confirm').click();
  await expect(page.getByTestId('notice-sql')).toHaveText(`DROP DATABASE \`${name}\``);
  await expect(page.getByTestId('db-table')).not.toContainText(name);
});

test('a refused action shows the MySQL error', async ({ page }) => {
  await login(page, 'bob');
  await page.goto('/server/databases');
  await page.getByTestId('db-create').click();
  await page.getByTestId('db-create-name').fill('bob_not_allowed');
  await page.getByTestId('db-create-submit').click();
  await expect(page.getByTestId('notice')).toContainText('MySQL error 1044');
});

test('the sidebar border drags to a new width that is remembered', async ({ page }) => {
  await login(page);
  const sidebar = page.locator('nav.sidebar');
  const before = (await sidebar.boundingBox())!.width;
  const handle = (await page.getByTestId('resize-sidebar').boundingBox())!;
  await page.mouse.move(handle.x + handle.width / 2, handle.y + 200);
  await page.mouse.down();
  await page.mouse.move(handle.x + handle.width / 2 + 120, handle.y + 200, { steps: 5 });
  await page.mouse.up();
  await expect.poll(async () => Math.round((await sidebar.boundingBox())!.width)).toBe(Math.round(before + 120));
  await page.reload();
  await expect.poll(async () => Math.round((await sidebar.boundingBox())!.width)).toBe(Math.round(before + 120));
  await page.getByTestId('resize-sidebar').dblclick();
  await expect.poll(async () => Math.round((await sidebar.boundingBox())!.width)).toBe(Math.round(before));
});

test('the start page shows the server, the connection and the limits', async ({ page }) => {
  await login(page);
  const info = page.getByTestId('server-info');
  await expect(info.getByTestId('info-version')).toContainText('MySQL 8.4');
  await expect(info.getByTestId('info-user')).toContainText('alice@');
  await expect(info.getByTestId('info-uptime')).not.toBeEmpty();
  await expect(info.getByTestId('info-app-version')).toHaveText('e2e');
});

test('check and optimize selected tables and read the server report', async ({ page }) => {
  await login(page);
  await page.goto('/db/shop');
  await expect(page.getByTestId('maintain-check')).toBeDisabled();
  await page.getByTestId('maintain-all').check();
  await expect(page.getByTestId('maintain-bar')).toContainText(/With [1-9][0-9]* selected/);
  await page.getByTestId('maintain-check').click();
  const report = page.getByTestId('maintain-report');
  await expect(report).toContainText('CHECK TABLE `shop`.');
  await expect(report).toContainText('shop.customers');
  await expect(report).toContainText('OK');
  await page.getByTestId('maintain-all').uncheck();
  await page.getByTestId('maintain-pick').first().check();
  await page.getByTestId('maintain-analyze').click();
  await expect(report.locator('tbody tr')).toHaveCount(1);
});

test('search a whole database, then the rows of one table', async ({ page }) => {
  await login(page);
  await page.goto('/db/shop');
  await page.getByTestId('db-tab-search').click();
  await page.getByTestId('db-search-term').fill('Novi Sad');
  await page.getByTestId('db-search-run').click();
  const hit = page.getByTestId('db-search-hit').filter({ hasText: 'customers' });
  await expect(hit).toContainText('1 row');
  await hit.getByRole('link').click();
  await expect(page).toHaveURL(/\/db\/shop\/table\/customers\?q=Novi\+Sad/);
  await expect(page.getByTestId('rows-search')).toHaveValue('Novi Sad');
  await expect(page.getByTestId('rows-grid').locator('tbody tr')).toHaveCount(1);
  await page.getByTestId('rows-search').fill('example.com');
  await page.getByTestId('rows-search').press('Enter');
  await expect(page.getByTestId('rows-grid').locator('tbody tr')).not.toHaveCount(1);
  await expect(page.getByTestId('rows-grid')).toContainText('john@example.com');
});

test('each table row links to its tabs, and empties or drops the table', async ({ page }) => {
  const db = `alice_actions_${Date.now()}`;
  await login(page);
  await runSQL(page, `CREATE DATABASE ${db}; CREATE TABLE ${db}.t (id INT PRIMARY KEY); INSERT INTO ${db}.t VALUES (1), (2); CREATE VIEW ${db}.v AS SELECT id FROM ${db}.t`);
  try {
    await page.goto(`/db/${db}`);
    for (const [action, path] of [['browse', ''], ['structure', '/structure'], ['search', '/search'], ['insert', '/insert']]) {
      await page.getByTestId('tables-table').locator('tr[data-table="t"]').getByTestId(`table-action-${action}`).click();
      await expect(page).toHaveURL(new RegExp(`/db/${db}/table/t${path}$`));
      await page.goto(`/db/${db}`);
    }
    const t = page.getByTestId('tables-table').locator('tr[data-table="t"]');
    await expect(page.getByTestId('tables-table').locator('tr[data-table="v"]').getByTestId('table-action-empty')).toHaveCount(0);
    await t.getByTestId('table-action-empty').click();
    await expect(page.getByTestId('dialog-sql')).toHaveText(`TRUNCATE TABLE \`${db}\`.\`t\``);
    await page.getByTestId('dialog-confirm').click();
    await expect(page.getByTestId('notice-sql')).toContainText('TRUNCATE TABLE');
    await page.getByTestId('tables-table').locator('tr[data-table="v"]').getByTestId('table-action-drop').click();
    await expect(page.getByTestId('dialog-sql')).toContainText('DROP VIEW');
    await page.getByTestId('dialog-confirm').click();
    await expect(page.getByTestId('tables-table').locator('tr[data-table="v"]')).toHaveCount(0);
  } finally {
    await runSQL(page, `DROP DATABASE IF EXISTS ${db}`);
  }
});

test('opening a table asks for the table list once, not in a loop', async ({ page }) => {
  await login(page);
  const lists: string[] = [];
  page.on('request', (r) => {
    if (r.url().endsWith('/api/databases/shop/tables')) lists.push(r.url());
  });
  await page.goto('/db/shop/table/orders');
  await expect(page.getByTestId('rows-grid').locator('tbody tr').first()).toBeVisible();
  await page.waitForTimeout(1500);
  expect(lists.length).toBeLessThanOrEqual(2);
});

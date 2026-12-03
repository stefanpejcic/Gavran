// SPDX-License-Identifier: GPL-3.0-or-later

import { expect, test, type Page } from '@playwright/test';

// the service worker answers deep links only once the start page has installed it
async function start(page: Page, path: string) {
  await page.goto('/');
  await expect(page.getByTestId('demo-banner')).toBeVisible();
  await expect(page.getByTestId('nav-databases')).toContainText('shop');
  await page.goto(path);
}

async function editor(page: Page, sql: string) {
  await page.getByTestId('sql-editor').click();
  await page.keyboard.press('ControlOrMeta+A');
  await page.keyboard.press('Delete');
  await page.keyboard.insertText(sql);
}

test('the demo runs the real interface on a database in the browser', async ({ page }) => {
  const errors: string[] = [];
  page.on('pageerror', (e) => errors.push(e.message));
  await page.goto('/');
  await expect(page.getByTestId('demo-banner')).toBeVisible();
  await page.getByTestId('top-tab-databases').click();
  await expect(page.getByTestId('db-table')).toContainText('shop');
  await expect(page.getByTestId('db-table')).toContainText('library');

  await page.goto('/db/shop/table/orders');
  const grid = page.getByTestId('rows-grid');
  await expect(grid.locator('tbody tr')).toHaveCount(6);
  await grid.locator('td[data-col="customer_id"] a').first().click();
  await expect(page).toHaveURL(/\/db\/shop\/table\/customers\?f=/);
  await expect(grid.locator('tbody tr')).toHaveCount(1);

  await page.goto('/db/shop/table/customers');
  await grid.locator('tbody tr').first().locator('td[data-col="city"]').dblclick();
  await page.getByTestId('cell-editor').fill('Kragujevac');
  await page.getByTestId('cell-editor').press('Enter');
  await expect(page.getByTestId('notice')).toContainText('UPDATE `shop`.`customers`');
  await expect(grid.locator('tbody tr').first()).toContainText('Kragujevac');

  await page.getByTestId('table-tab-structure').click();
  await expect(page.getByTestId('structure-fk')).toHaveCount(0);
  await page.getByTestId('column-add').click();
  await page.getByTestId('column-name').fill('phone');
  await page.getByTestId('column-type').fill('varchar(30)');
  await page.getByTestId('column-position').selectOption('email');
  await page.getByTestId('column-form-submit').click();
  await expect(page.getByTestId('dialog-sql')).toContainText('ADD COLUMN `phone` varchar(30) NULL AFTER `email`');
  await page.getByTestId('dialog-confirm').click();
  await expect(page.getByTestId('structure-column').nth(2)).toContainText('phone');

  await page.goto('/sql?db=library');
  await editor(page, 'SELECT a.name, COUNT(*) AS books FROM authors a JOIN books b ON b.author_id = a.id GROUP BY a.id ORDER BY books DESC;\nSHOW TABLES');
  await page.getByTestId('sql-run').click();
  await expect(page.getByTestId('sql-result')).toHaveCount(2);
  await expect(page.getByTestId('sql-result').first()).toContainText('Ivo Andrić');

  // changes survive a reload, the reset brings the made-up data back
  await page.goto('/db/shop/table/customers');
  await expect(grid.locator('tbody tr').first()).toContainText('Kragujevac');
  await page.getByTestId('demo-reset').click();
  await page.waitForURL('**/');
  await page.goto('/db/shop/table/customers');
  await expect(grid.locator('tbody tr').first()).toContainText('Beograd');
  expect(errors).toEqual([]);
});

test('the demo exports a database', async ({ page }) => {
  // a plain static host has no page at /db/shop until the service worker is in place
  await page.goto('/');
  await expect(page.getByTestId('demo-banner')).toBeVisible();
  await page.goto('/db/shop');
  await page.getByTestId('db-tab-export').click();
  const [download] = await Promise.all([page.waitForEvent('download'), page.getByTestId('export-form-submit').click()]);
  expect(download.suggestedFilename()).toMatch(/^shop-.*\.sql$/);
});

test('the demo draws the designer', async ({ page }) => {
  await start(page, '/db/shop');
  await page.getByTestId('db-tab-designer').click();
  const canvas = page.getByTestId('designer-canvas');
  await expect(canvas.locator('[data-table="orders"]')).toBeVisible();
  await expect(canvas.getByTestId('designer-link').first()).toBeAttached();
});

test('the demo manages user accounts', async ({ page }) => {
  await start(page, '/server/users');
  await expect(page.getByTestId('users-row').filter({ hasText: 'shop_app' })).toHaveCount(1);
  await page.getByTestId('users-create').click();
  await page.getByTestId('account-user').fill('visitor');
  await page.getByTestId('account-password').fill('secret');
  await page.getByTestId('account-form-submit').click();
  await expect(page.getByTestId('dialog-sql')).toContainText("CREATE USER 'visitor'@'%' IDENTIFIED BY '********'");
  await page.getByTestId('dialog-confirm').click();
  const row = page.getByTestId('users-row').filter({ hasText: 'visitor' });
  await expect(row).toHaveCount(1);
  await row.getByTestId('users-privileges').click();
  await page.getByTestId('grant-database').selectOption('shop');
  await page.getByTestId('grant-priv-SELECT').check();
  await page.getByTestId('privileges-submit').click();
  await page.getByTestId('dialog-confirm').click();
  await expect(page.getByTestId('grant-line').filter({ hasText: 'GRANT SELECT ON `shop`.*' })).toHaveCount(1);
});

test('the demo charts a query result', async ({ page }) => {
  await start(page, '/sql?db=shop');
  await editor(page, 'SELECT status, COUNT(*) AS n FROM orders GROUP BY status ORDER BY status');
  await page.getByTestId('sql-run').click();
  await page.getByTestId('sql-chart-toggle').click();
  await expect(page.getByTestId('chart-bar').first()).toBeVisible();
});

test('the demo lists who may use a database and a table', async ({ page }) => {
  await start(page, '/db/shop/privileges');
  await expect(page.getByTestId('holder-row').filter({ hasText: 'shop_app' })).toContainText('Database-specific');
  await page.goto('/db/shop/table/orders/privileges');
  await expect(page.getByTestId('holder-row').filter({ hasText: 'root' })).toContainText('Global');
  await page.getByTestId('holder-row').filter({ hasText: 'shop_app' }).getByTestId('holder-edit').click();
  await expect(page.getByTestId('privileges')).toContainText('shop_app');
});

test('the demo builds a query and runs it', async ({ page }) => {
  await start(page, '/db/shop/query');
  await page.getByTestId('qbe-field-0').selectOption(JSON.stringify(['customers', 'name']));
  await page.getByTestId('qbe-field-1').selectOption(JSON.stringify(['orders', 'status']));
  await page.getByTestId('qbe-sort-0').selectOption('ASC');
  await expect(page.getByTestId('qbe-sql')).toContainText('LEFT JOIN `orders`');
  await page.getByTestId('qbe-run').click();
  await page.getByTestId('sql-run').click();
  await expect(page.getByTestId('sql-result').first()).toContainText('Ana Petrović');
});

test('the demo shows tables as not partitioned and says partitioning needs the real server', async ({ page }) => {
  await start(page, '/db/shop/table/orders/structure');
  const section = page.getByTestId('partitions');
  await expect(section).toContainText('not partitioned');
  await section.getByTestId('partition-submit').click();
  await expect(page.getByTestId('notice')).toContainText('needs a real MySQL or MariaDB server');
});

test('the demo draws geometry from a query result', async ({ page }) => {
  await start(page, '/sql?db=shop');
  await page.getByTestId('sql-view').getByTestId('sql-editor').click();
  await page.keyboard.press('ControlOrMeta+A');
  await page.keyboard.insertText("SELECT 'Beograd' AS city, 'POINT(20.46 44.81)' AS here UNION ALL SELECT 'Novi Sad', 'POINT(19.84 45.25)'");
  await page.getByTestId('sql-run').click();
  await page.getByTestId('sql-gis-toggle').click();
  await expect(page.getByTestId('gis').getByTestId('gis-point')).toHaveCount(2);
});

test('the demo imports rows from JSON and says Excel needs the real server', async ({ page }) => {
  await start(page, '/db/shop/table/customers/import');
  const json = JSON.stringify([{ id: 50, email: 'json@example.com', name: 'From JSON', city: null, created_at: '2025-05-01 10:00:00' }]);
  await page.getByTestId('import-file').setInputFiles({ name: 'people.json', mimeType: 'application/json', buffer: Buffer.from(json) });
  await page.getByTestId('import-form-submit').click();
  await expect(page.getByTestId('rows-grid')).toContainText('From JSON');
  await page.goto('/db/shop/table/customers/import');
  await page.getByTestId('import-file').setInputFiles({ name: 'people.xlsx', mimeType: 'application/octet-stream', buffer: Buffer.from('PK') });
  await page.getByTestId('import-form-submit').click();
  await expect(page.getByTestId('import-form')).toContainText('needs a real MySQL or MariaDB server');
});

test('the demo builds a query on the visual canvas', async ({ page }) => {
  await start(page, '/db/shop/query');
  await page.getByTestId('qbe-visual-add-orders').click();
  await page.getByTestId('qbe-visual-add-customers').click();
  await page.getByTestId('qbe-canvas').locator('[data-col="customers.name"]').click();
  await page.getByTestId('qbe-canvas').locator('[data-col="orders.status"]').click();
  await expect(page.getByTestId('qbe-sql')).toContainText('LEFT JOIN `customers` ON `orders`.`customer_id` = `customers`.`id`');
  await page.getByTestId('qbe-run').click();
  await page.getByTestId('sql-run').click();
  await expect(page.getByTestId('sql-result').first()).toContainText('Ana Petrović');
});

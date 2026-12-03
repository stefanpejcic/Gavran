// SPDX-License-Identifier: GPL-3.0-or-later

import { readFile } from 'node:fs/promises';
import { expect, test } from '@playwright/test';
import { failOnDialog, login, runSQL } from './helpers';

test('page, sort and filter rows', async ({ page }) => {
  await login(page);
  await page.goto('/db/shop/table/customers');
  const grid = page.getByTestId('rows-grid');
  await expect(grid.locator('tbody tr')).toHaveCount(5);
  await expect(page.getByTestId('rows-range')).toHaveText('1–5 of 5');

  await page.getByTestId('sort-name').click();
  const first = grid.locator('tbody tr').first().locator('td[data-col="name"]');
  await expect(first).toHaveText('Ana Petrović');
  await page.getByTestId('sort-name').click();
  await expect(first).not.toHaveText('Ana Petrović');

  await page.getByTestId('rows-filter-toggle').click();
  await page.getByTestId('filter-id').fill('<=2');
  await page.getByTestId('filter-id').press('Enter');
  await expect(grid.locator('tbody tr')).toHaveCount(2);
  await expect(page.getByTestId('rows-range')).toHaveText('1–2 of 2');
  await page.getByText('Show query').click();
  await expect(page.getByTestId('rows-sql')).toContainText("WHERE `id` <= '2'");
});

test('foreign key values link to the referenced row', async ({ page }) => {
  await login(page);
  await page.goto('/db/shop/table/orders');
  await page.getByTestId('rows-grid').locator('td[data-col="customer_id"] a').first().click();
  await expect(page).toHaveURL(/\/db\/shop\/table\/customers\?f=/);
  await expect(page.getByTestId('rows-grid').locator('tbody tr')).toHaveCount(1);
  await expect(page.getByTestId('filter-id')).toHaveValue(/^=\d+$/);
});

test('odd values render safely', async ({ page }) => {
  failOnDialog(page);
  await login(page);
  await page.goto('/db/edge_cases/table/xss');
  const grid = page.getByTestId('rows-grid');
  await expect(grid).toContainText('<script>alert(1)</script>');
  await expect(grid).toContainText('<img src=x onerror=alert(1)>');
  await page.goto('/db/edge_cases/table/blobs');
  await expect(grid).toContainText('0x00FF10AB');
  await expect(grid.getByRole('link', { name: '70,000 bytes' })).toBeVisible();
  await page.goto('/db/edge_cases/table/numbers');
  await expect(grid).toContainText('18446744073709551615');
  await expect(grid.locator('.null').first()).toHaveText('NULL');
});

test('tables without a key are read-only', async ({ page }) => {
  await login(page);
  await page.goto('/db/edge_cases/table/no_primary_key');
  await expect(page.getByTestId('readonly-notice')).toBeVisible();
  await expect(page.getByTestId('row-insert')).toHaveCount(0);
});

test('structure and triggers tabs list columns, indexes, keys and triggers', async ({ page }) => {
  await login(page);
  await page.goto('/db/shop/table/orders');
  await page.getByTestId('table-tab-structure').click();
  await expect(page.getByTestId('structure-column')).toHaveCount(5);
  await expect(page.getByTestId('structure-fk')).toContainText('customers');
  await page.getByTestId('table-tab-triggers').click();
  await expect(page.getByTestId('trigger-row')).toHaveCount(1);
});

test('insert, edit inline, duplicate and delete rows', async ({ page }) => {
  const db = `alice_browse_${Date.now()}`;
  await login(page);
  await runSQL(page, `CREATE DATABASE ${db}; CREATE TABLE ${db}.notes (id INT AUTO_INCREMENT PRIMARY KEY, title VARCHAR(50) NOT NULL, body TEXT NULL)`);
  try {
    await page.goto(`/db/${db}/table/notes`);
    const grid = page.getByTestId('rows-grid');

    await page.getByTestId('row-insert').click();
    await page.getByTestId('field-title').fill('first note');
    await page.getByTestId('row-form-save').click();
    await expect(page.getByTestId('notice')).toContainText('1 row affected');
    await expect(page.getByTestId('notice')).toContainText('INSERT INTO');
    await expect(grid.locator('tbody tr')).toHaveCount(1);
    await expect(grid.locator('td[data-col="body"]')).toHaveText('NULL');

    await grid.locator('td[data-col="title"]').dblclick();
    await page.getByTestId('cell-editor').fill("it's edited");
    await page.getByTestId('cell-editor').press('Enter');
    await expect(grid.locator('td[data-col="title"]')).toHaveText("it's edited");
    await expect(page.getByTestId('notice')).toContainText('UPDATE');

    await page.getByTestId('row-duplicate').click();
    await page.getByTestId('row-form-save').click();
    await expect(grid.locator('tbody tr')).toHaveCount(2);

    await page.getByTestId('row-edit').first().click();
    await page.getByTestId('null-body').uncheck();
    await page.getByTestId('field-body').fill('line one\nline two');
    await page.getByTestId('row-form-save').click();
    await expect(grid.locator('tbody tr').first().locator('td[data-col="body"]')).toContainText('line one');

    await grid.locator('tbody input[type="checkbox"]').first().check();
    await grid.locator('tbody input[type="checkbox"]').nth(1).check();
    await page.getByTestId('rows-delete-selected').click();
    await expect(page.getByTestId('dialog')).toContainText('DELETE FROM');
    await page.getByTestId('dialog-confirm').click();
    await expect(page.getByText('No rows.')).toBeVisible();
  } finally {
    await runSQL(page, `DROP DATABASE ${db}`);
  }
});

test('export selected rows and jump to the filter with /', async ({ page }) => {
  await login(page);
  await page.goto('/db/shop/table/customers');
  const grid = page.getByTestId('rows-grid');
  await grid.locator('tbody input[type="checkbox"]').nth(0).check();
  await grid.locator('tbody input[type="checkbox"]').nth(2).check();
  const [download] = await Promise.all([page.waitForEvent('download'), page.getByTestId('rows-export-csv').click()]);
  expect(download.suggestedFilename()).toBe('shop-customers-selection.csv');
  const text = (await readFile(await download.path())).toString().trim().split('\n');
  expect(text).toHaveLength(3);
  await page.locator('body').press('/');
  await expect(page.getByTestId('nav-filter')).toBeFocused();
});

test('a foreign key field suggests referenced rows with a chosen display column', async ({ page }) => {
  await login(page);
  await page.goto('/db/shop/table/orders');
  await page.getByTestId('row-insert').click();
  const field = page.getByTestId('field-customer_id');
  await field.focus();
  const options = page.getByTestId('fk-options-customer_id').locator('option');
  await expect(options.first()).toHaveAttribute('label', 'ana@example.com');
  await field.pressSequentially('marko');
  await expect(options).toHaveCount(1);
  await expect(options.first()).toHaveAttribute('label', 'marko@example.com');
  await page.getByTestId('fk-display-customer_id').selectOption('name');
  await expect(options.first()).toHaveAttribute('label', 'Ana Petrović');
  await field.fill('2');
  await expect(page.getByTestId('fk-label-customer_id')).toHaveText('Marko Jovanović');
  await page.keyboard.press('Escape');

  // the display column is remembered in this browser
  await page.reload();
  await page.getByTestId('row-insert').click();
  await page.getByTestId('field-customer_id').focus();
  await expect(page.getByTestId('fk-display-customer_id')).toHaveValue('name');
});

test('find and replace text in a column, after seeing how many rows change', async ({ page }) => {
  const db = `alice_replace_${Date.now()}`;
  await login(page);
  await runSQL(page, `CREATE DATABASE ${db}; CREATE TABLE ${db}.t (id INT PRIMARY KEY, v VARCHAR(20)); INSERT INTO ${db}.t VALUES (1, 'old-a'), (2, 'old-b'), (3, 'new')`);
  try {
    await page.goto(`/db/${db}/table/t`);
    await page.getByTestId('rows-replace').click();
    await page.getByTestId('replace-column').selectOption('v');
    await page.getByTestId('replace-find').fill('missing');
    await page.getByTestId('replace-form-submit').click();
    await expect(page.getByTestId('replace-form-error')).toContainText('No row');
    await page.getByTestId('replace-find').fill('old-');
    await page.getByTestId('replace-with').fill('was-');
    await page.getByTestId('replace-form-submit').click();
    await expect(page.getByRole('dialog', { name: 'Change 2 rows?' })).toBeVisible();
    await expect(page.getByTestId('dialog-sql')).toContainText("REPLACE(`v`, 'old-', 'was-')");
    await page.getByTestId('dialog-confirm').click();
    await expect(page.getByTestId('rows-grid')).toContainText('was-a');
    await expect(page.getByTestId('rows-grid')).toContainText('was-b');
  } finally {
    await runSQL(page, `DROP DATABASE ${db}`);
  }
});

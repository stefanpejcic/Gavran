// SPDX-License-Identifier: GPL-3.0-or-later

import { readFile } from 'node:fs/promises';
import { gunzipSync } from 'node:zlib';
import { expect, test } from '@playwright/test';
import { login, runSQL } from './helpers';

test('export a database and import it into another', async ({ page }) => {
  const db = `alice_imp_${Date.now()}`;
  await login(page);
  await runSQL(page, `CREATE DATABASE ${db}`);
  try {
    await page.goto('/db/shop');
    await page.getByTestId('db-tab-export').click();
    await page.getByTestId('export-gzip').check();
    const [download] = await Promise.all([page.waitForEvent('download'), page.getByTestId('export-form-submit').click()]);
    expect(download.suggestedFilename()).toMatch(/^shop-\d{8}-\d{6}\.sql\.gz$/);
    const gz = await readFile(await download.path());
    const text = gunzipSync(gz).toString();
    expect(text).toContain('CREATE TABLE `customers`');
    expect(text).toContain('-- Dump completed');

    await page.goto(`/db/${db}`);
    await page.getByTestId('db-tab-import').click();
    await page.getByTestId('import-file').setInputFiles({ name: 'shop.sql.gz', mimeType: 'application/gzip', buffer: gz });
    await page.getByTestId('import-form-submit').click();
    await expect(page.getByTestId('notice')).toContainText('Import finished');
    await expect(page.getByTestId('tables-table')).toContainText('order_totals');
    await page.getByTestId('nav-tables').getByRole('link', { name: 'customers' }).click();
    await expect(page.getByTestId('rows-range')).toHaveText('1–5 of 5');
  } finally {
    await runSQL(page, `DROP DATABASE ${db}`);
  }
});

test('a failing import says where it stopped', async ({ page }) => {
  const db = `alice_impf_${Date.now()}`;
  await login(page);
  await runSQL(page, `CREATE DATABASE ${db}`);
  try {
    await page.goto(`/db/${db}`);
    await page.getByTestId('db-tab-import').click();
    await page.getByTestId('import-file').setInputFiles({
      name: 'bad.sql',
      mimeType: 'application/sql',
      buffer: Buffer.from('CREATE TABLE a (id INT);\n\nINSERT INTO missing VALUES (1);\n'),
    });
    await page.getByTestId('import-form-submit').click();
    await expect(page.getByTestId('import-failure')).toContainText('statement 2, line 3');
    await expect(page.getByTestId('import-failure')).toContainText('#1146');
  } finally {
    await runSQL(page, `DROP DATABASE ${db}`);
  }
});

test('export one table as CSV and import it back', async ({ page }) => {
  const db = `alice_csv_${Date.now()}`;
  await login(page);
  await runSQL(page, `CREATE DATABASE ${db}; CREATE TABLE ${db}.customers LIKE shop.customers`);
  try {
    await page.goto('/db/shop/table/customers');
    await page.getByTestId('table-tab-export').click();
    await page.getByTestId('export-csv').check();
    const [download] = await Promise.all([page.waitForEvent('download'), page.getByTestId('export-form-submit').click()]);
    expect(download.suggestedFilename()).toMatch(/^shop-customers-.*\.csv$/);
    const csv = await readFile(await download.path());
    expect(csv.toString()).toMatch(/^id,email,name,city,created_at\n/);

    await page.goto(`/db/${db}/table/customers`);
    await page.getByTestId('table-tab-import').click();
    await page.getByTestId('import-file').setInputFiles({ name: 'customers.csv', mimeType: 'text/csv', buffer: csv });
    await page.getByTestId('import-form-submit').click();
    await expect(page.getByTestId('notice')).toContainText('5 statements');
    await page.getByTestId('table-tab-browse').click();
    await expect(page.getByTestId('rows-range')).toHaveText('1–5 of 5');
  } finally {
    await runSQL(page, `DROP DATABASE ${db}`);
  }
});

test('copy a database, then rename the copy', async ({ page }) => {
  const src = `alice_copy_${Date.now()}`;
  await login(page);
  await runSQL(page, `CREATE DATABASE ${src}; CREATE TABLE ${src}.t (id INT PRIMARY KEY); INSERT INTO ${src}.t VALUES (1), (2)`);
  try {
    await page.goto(`/db/${src}`);
    await page.getByTestId('db-tab-operations').click();
    await page.getByTestId('db-copy').click();
    await page.getByTestId('db-copy-name').fill(`${src}_b`);
    await page.getByTestId('db-copy-form-submit').click();
    await expect(page.getByTestId('dialog-sql')).toContainText('CREATE DATABASE `' + src + '_b`');
    await page.getByTestId('dialog-confirm').click();
    await expect(page).toHaveURL(new RegExp(`/db/${src}_b$`));
    await expect(page.getByTestId('tables-table')).toContainText('t');

    await page.getByTestId('db-tab-operations').click();
    await page.getByTestId('db-rename').click();
    await page.getByTestId('db-copy-name').fill(`${src}_c`);
    await page.getByTestId('db-copy-form-submit').click();
    await expect(page.getByTestId('dialog-sql')).toContainText('DROP DATABASE `' + src + '_b`');
    await page.getByTestId('dialog-confirm').click();
    await expect(page).toHaveURL(new RegExp(`/db/${src}_c$`));
    await page.goto(`/db/${src}_c/table/t`);
    await expect(page.getByTestId('rows-grid').locator('tbody tr')).toHaveCount(2);
    await page.goto('/');
    await expect(page.getByTestId('nav-databases')).toContainText(`${src}_c`);
    await expect(page.getByTestId('nav-databases')).not.toContainText(`${src}_b`);
  } finally {
    await runSQL(page, `DROP DATABASE IF EXISTS ${src}; DROP DATABASE IF EXISTS ${src}_b; DROP DATABASE IF EXISTS ${src}_c`);
  }
});

test('export a table as JSON, Markdown and Excel, and selected rows as JSON', async ({ page }) => {
  await login(page);
  await page.goto('/db/shop/table/customers');
  for (const [f, check] of [
    ['json', (b: Buffer) => expect(JSON.parse(b.toString())[0].email).toBe('ana@example.com')],
    ['md', (b: Buffer) => expect(b.toString()).toMatch(/^\| id \| email \|/)],
    ['xlsx', (b: Buffer) => expect(b.subarray(0, 2).toString()).toBe('PK')],
  ] as const) {
    await page.getByTestId('table-tab-export').click();
    await page.getByTestId(`export-${f}`).check();
    const [download] = await Promise.all([page.waitForEvent('download'), page.getByTestId('export-form-submit').click()]);
    expect(download.suggestedFilename()).toMatch(new RegExp(`^shop-customers-.*\\.${f}$`));
    check(await readFile(await download.path()));
  }
  await page.getByTestId('table-tab-browse').click();
  await page.getByTestId('rows-grid').locator('tbody tr').first().locator('input[type=checkbox]').check();
  const [download] = await Promise.all([page.waitForEvent('download'), page.getByTestId('rows-export-as').selectOption('json')]);
  expect(JSON.parse((await readFile(await download.path())).toString())).toHaveLength(1);
});

test('the all tables box in the export form ticks and unticks every table', async ({ page }) => {
  await login(page);
  await page.goto('/db/shop/export');
  const form = page.getByTestId('export-form');
  const boxes = form.getByTestId(/^export-table-/);
  await expect(boxes).toHaveCount(6);
  for (const b of await boxes.all()) await expect(b).toBeChecked();
  await expect(form.getByTestId('export-all')).toBeChecked();

  await form.getByTestId('export-all').uncheck();
  for (const b of await boxes.all()) await expect(b).not.toBeChecked();
  await expect(form.getByTestId('export-form-submit')).toBeDisabled();

  await form.getByTestId('export-table-orders').check();
  await expect(form.getByTestId('export-all')).not.toBeChecked();
  await expect(form.getByTestId('export-csv')).toBeEnabled();
  await form.getByTestId('export-all').check();
  for (const b of await boxes.all()) await expect(b).toBeChecked();
});

test('import rows into a table from JSON and from an Excel workbook', async ({ page }) => {
  const db = `alice_imp_${Date.now()}`;
  await login(page);
  await runSQL(page, `CREATE DATABASE ${db}; CREATE TABLE ${db}.customers LIKE shop.customers`);
  try {
    const xlsx = await (await page.request.get(`/api/databases/shop/export?format=xlsx&tables=${encodeURIComponent('["customers"]')}`)).body();
    const json = JSON.stringify([
      { id: 10, email: 'a@example.com', name: 'From JSON', city: null, created_at: '2025-05-01 10:00:00' },
      { id: 11, email: 'b@example.com', name: "it's here" },
    ]);
    await page.goto(`/db/${db}/table/customers/import`);
    await page.getByTestId('import-file').setInputFiles({ name: 'people.json', mimeType: 'application/json', buffer: Buffer.from(json) });
    await expect(page.getByTestId('import-form')).toContainText('JSON');
    await page.getByTestId('import-form-submit').click();
    await expect(page.getByTestId('notice')).toContainText('2');
    await expect(page.getByTestId('rows-grid').locator('tbody tr')).toHaveCount(2);

    await page.goto(`/db/${db}/import`);
    await page.getByTestId('import-file').setInputFiles({ name: 'customers.xlsx', mimeType: 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet', buffer: xlsx });
    await page.getByTestId('import-table').selectOption('customers');
    await page.getByTestId('import-form-submit').click();
    await expect(page.getByTestId('notice')).toContainText('5');
    await page.goto(`/db/${db}/table/customers`);
    await expect(page.getByTestId('rows-range')).toHaveText('1–7 of 7');
    await expect(page.getByTestId('rows-grid')).toContainText('Ana Petrović');
  } finally {
    await runSQL(page, `DROP DATABASE ${db}`);
  }
});

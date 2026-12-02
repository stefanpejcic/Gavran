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
    await page.getByTestId('db-export').click();
    await page.getByTestId('export-gzip').check();
    const [download] = await Promise.all([page.waitForEvent('download'), page.getByTestId('export-form-submit').click()]);
    expect(download.suggestedFilename()).toMatch(/^shop-\d{8}-\d{6}\.sql\.gz$/);
    const gz = await readFile(await download.path());
    const text = gunzipSync(gz).toString();
    expect(text).toContain('CREATE TABLE `customers`');
    expect(text).toContain('-- Dump completed');

    await page.goto(`/db/${db}`);
    await page.getByTestId('db-import').click();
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
    await page.getByTestId('db-import').click();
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
    await page.getByTestId('tab-structure').click();
    await page.getByTestId('table-export').click();
    await page.getByTestId('export-csv').check();
    const [download] = await Promise.all([page.waitForEvent('download'), page.getByTestId('export-form-submit').click()]);
    expect(download.suggestedFilename()).toMatch(/^shop-customers-.*\.csv$/);
    const csv = await readFile(await download.path());
    expect(csv.toString()).toMatch(/^id,email,name,city,created_at\n/);

    await page.goto(`/db/${db}/table/customers`);
    await page.getByTestId('tab-structure').click();
    await page.getByTestId('table-import').click();
    await page.getByTestId('import-file').setInputFiles({ name: 'customers.csv', mimeType: 'text/csv', buffer: csv });
    await page.getByTestId('import-form-submit').click();
    await expect(page.getByTestId('notice')).toContainText('5 statements');
    await page.getByTestId('tab-browse').click();
    await expect(page.getByTestId('rows-range')).toHaveText('1–5 of 5');
  } finally {
    await runSQL(page, `DROP DATABASE ${db}`);
  }
});

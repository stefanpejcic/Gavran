// SPDX-License-Identifier: GPL-3.0-or-later

import { expect, test, type Page } from '@playwright/test';
import { login, runSQL } from './helpers';

async function confirm(page: Page, sqlPart: string) {
  await expect(page.getByTestId('dialog-sql')).toContainText(sqlPart);
  await page.getByTestId('dialog-confirm').click();
}

test('edit columns, indexes, keys and options, with the SQL shown first', async ({ page }) => {
  const db = `alice_struct_${Date.now()}`;
  await login(page);
  await runSQL(
    page,
    `CREATE DATABASE ${db}; CREATE TABLE ${db}.parent (id INT PRIMARY KEY); CREATE TABLE ${db}.items (id INT AUTO_INCREMENT PRIMARY KEY, title VARCHAR(50) NOT NULL, parent_id INT NULL)`,
  );
  try {
    await page.goto(`/db/${db}/table/items`);
    await page.getByTestId('table-tab-structure').click();
    const cols = page.getByTestId('structure-column');
    await expect(cols).toHaveCount(3);

    await page.getByTestId('column-add').click();
    await page.getByTestId('column-name').fill('price');
    await page.getByTestId('column-type').fill('decimal(10,2)');
    await page.getByTestId('column-default-kind').selectOption('value');
    await page.getByTestId('column-default-value').fill('0');
    await page.getByTestId('column-position').selectOption('title');
    await page.getByTestId('column-form-submit').click();
    await confirm(page, "ADD COLUMN `price` decimal(10,2) NULL DEFAULT '0' AFTER `title`");
    await expect(cols).toHaveCount(4);
    await expect(cols.nth(2)).toContainText('price');

    await page.getByTestId('column-add').click();
    await page.getByTestId('column-name').fill('bad');
    await page.getByTestId('column-type').fill('int; DROP TABLE parent');
    await page.getByTestId('column-form-submit').click();
    await expect(page.getByTestId('column-form-error')).toBeVisible();
    await page.getByTestId('column-form').getByRole('button', { name: 'Cancel' }).click();

    await cols.nth(1).getByTestId('column-edit').click();
    await page.getByTestId('column-name').fill('name');
    await page.getByTestId('column-form-submit').click();
    await confirm(page, 'CHANGE COLUMN `title` `name` varchar(50)');
    await expect(cols.nth(1)).toContainText('name');

    await cols.nth(2).getByTestId('column-down').click();
    await confirm(page, 'AFTER `parent_id`');
    await expect(cols.nth(3)).toContainText('price');

    await page.getByTestId('index-add').click();
    await page.getByTestId('index-kind').selectOption('unique');
    await page.getByTestId('index-name').fill('uq_name');
    await page.getByTestId('index-column-0').selectOption('name');
    await page.getByTestId('index-form-submit').click();
    await confirm(page, 'ADD UNIQUE KEY `uq_name` (`name`)');
    await expect(page.getByTestId('structure-index')).toHaveCount(2);

    await page.getByTestId('fk-add').click();
    await page.getByTestId('fk-name').fill('fk_parent');
    await page.getByTestId('fk-ref-table').selectOption('parent');
    await page.getByTestId('fk-column-0').selectOption('parent_id');
    await page.getByTestId('fk-on-delete').selectOption('SET NULL');
    await page.getByTestId('fk-form-submit').click();
    await confirm(page, 'REFERENCES');
    await expect(page.getByTestId('structure-fk')).toContainText('parent');
    await page.getByTestId('fk-drop').click();
    await confirm(page, 'DROP FOREIGN KEY `fk_parent`');
    await expect(page.getByTestId('structure-fk')).toHaveCount(0);

    await page.getByTestId('table-tab-operations').click();
    await page.getByTestId('table-options').click();
    await page.getByTestId('options-comment').fill('my items');
    await page.getByTestId('options-form-submit').click();
    await confirm(page, "COMMENT='my items'");
    await expect(page.getByTestId('structure-view')).toContainText('my items');

    await page.getByTestId('table-tab-structure').click();
    await cols.nth(3).getByTestId('column-drop').click();
    await confirm(page, 'DROP COLUMN `price`');
    await expect(cols).toHaveCount(3);
  } finally {
    await runSQL(page, `DROP DATABASE ${db}`);
  }
});

test('copy, rename, truncate and drop a table', async ({ page }) => {
  const db = `alice_tbl_${Date.now()}`;
  await login(page);
  await runSQL(page, `CREATE DATABASE ${db}; CREATE TABLE ${db}.t (id INT PRIMARY KEY); INSERT INTO ${db}.t VALUES (1), (2)`);
  try {
    await page.goto(`/db/${db}/table/t`);
    await page.getByTestId('table-tab-operations').click();
    await page.getByTestId('table-copy').click();
    await page.getByTestId('move-name').fill('t2');
    await page.getByTestId('move-form-submit').click();
    await confirm(page, 'INSERT INTO');
    await expect(page).toHaveURL(new RegExp(`/db/${db}/table/t2$`));
    await expect(page.getByTestId('rows-range')).toHaveText('1–2 of 2');

    await page.getByTestId('table-tab-operations').click();
    await page.getByTestId('table-truncate').click();
    await confirm(page, 'TRUNCATE TABLE');
    await page.getByTestId('table-rename').click();
    await page.getByTestId('move-name').fill('t3');
    await page.getByTestId('move-form-submit').click();
    await confirm(page, 'RENAME TABLE');
    await expect(page).toHaveURL(new RegExp(`/db/${db}/table/t3$`));
    await expect(page.getByText('No rows.')).toBeVisible();

    await page.getByTestId('table-tab-operations').click();
    await page.getByTestId('table-drop').click();
    await confirm(page, 'DROP TABLE');
    await expect(page).toHaveURL(new RegExp(`/db/${db}$`));
    await expect(page.getByTestId('tables-table')).not.toContainText('t3');
  } finally {
    await runSQL(page, `DROP DATABASE ${db}`);
  }
});

test('create a table with columns and a primary key', async ({ page }) => {
  const db = `alice_create_${Date.now()}`;
  await login(page);
  await runSQL(page, `CREATE DATABASE ${db}`);
  try {
    await page.goto(`/db/${db}`);
    await page.getByTestId('table-create').click();
    await page.getByTestId('create-table-name').fill('notes');
    await page.getByTestId('create-table-add-column').click();
    await page.getByTestId('column-name').fill('body');
    await page.getByTestId('column-type').fill('text');
    await page.getByTestId('column-form-submit').click();
    await expect(page.getByTestId('create-table-column')).toHaveCount(2);
    await page.getByTestId('create-table-submit').click();
    await confirm(page, 'PRIMARY KEY (`id`)');
    await expect(page).toHaveURL(new RegExp(`/db/${db}/table/notes$`));
    await page.getByTestId('row-insert').click();
    await page.getByTestId('field-body').fill('hello');
    await page.getByTestId('row-form-save').click();
    await expect(page.getByTestId('rows-grid')).toContainText('hello');
  } finally {
    await runSQL(page, `DROP DATABASE ${db}`);
  }
});

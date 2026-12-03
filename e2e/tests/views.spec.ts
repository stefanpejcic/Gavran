// SPDX-License-Identifier: GPL-3.0-or-later

import { expect, test, type Page } from '@playwright/test';
import { login, runSQL } from './helpers';

async function confirm(page: Page, sqlPart: string) {
  await expect(page.getByTestId('dialog-sql')).toContainText(sqlPart);
  await page.getByTestId('dialog-confirm').click();
}

async function typeIn(page: Page, scope: string, sql: string) {
  await page.getByTestId(scope).getByTestId('sql-editor').click();
  await page.keyboard.press('ControlOrMeta+A');
  await page.keyboard.press('Delete');
  await page.keyboard.insertText(sql);
}

test('create a view, edit it and make one from the SQL editor', async ({ page }) => {
  const db = `alice_views_${Date.now()}`;
  await login(page);
  await runSQL(page, `CREATE DATABASE ${db}; CREATE TABLE ${db}.t (id INT PRIMARY KEY, n INT); INSERT INTO ${db}.t VALUES (1, 5), (2, 50)`);
  try {
    await page.goto(`/db/${db}`);
    await page.getByTestId('view-create').click();
    await page.getByTestId('view-name').fill('big');
    await typeIn(page, 'view-definition', 'SELECT id, n FROM t WHERE n > 10;');
    await page.getByTestId('view-check').selectOption('CASCADED');
    await page.getByTestId('view-form-submit').click();
    await confirm(page, 'CREATE VIEW `' + db + '`.`big` AS SELECT id, n FROM t WHERE n > 10 WITH CASCADED CHECK OPTION');
    await expect(page).toHaveURL(new RegExp(`/db/${db}/table/big`));
    await expect(page.getByTestId('rows-grid').locator('tbody tr')).toHaveCount(1);

    await page.getByTestId('table-tab-structure').click();
    await page.getByTestId('view-edit').click();
    await expect(page.getByTestId('view-definition')).toContainText('10');
    await expect(page.getByTestId('view-check')).toHaveValue('CASCADED');
    await typeIn(page, 'view-definition', 'SELECT id, n FROM t');
    await page.getByTestId('view-check').selectOption('');
    await page.getByTestId('view-form-submit').click();
    await confirm(page, 'CREATE OR REPLACE VIEW');
    await expect(page.getByTestId('view-form')).toBeHidden();

    await page.goto(`/sql?db=${db}`);
    await typeIn(page, 'sql-view', 'SELECT COUNT(*) AS c FROM t');
    await page.getByTestId('sql-create-view').click();
    await expect(page.getByTestId('view-definition')).toContainText('COUNT(*)');
    await page.getByTestId('view-name').fill('counted');
    await page.getByTestId('view-form-submit').click();
    await confirm(page, 'VIEW `' + db + '`.`counted`');
    await expect(page).toHaveURL(new RegExp(`/db/${db}/table/counted`));
  } finally {
    await runSQL(page, `DROP DATABASE ${db}`);
  }
});

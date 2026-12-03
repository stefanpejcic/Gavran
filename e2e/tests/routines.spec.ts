// SPDX-License-Identifier: GPL-3.0-or-later

import { expect, test, type Page } from '@playwright/test';
import { login, runSQL } from './helpers';

async function confirm(page: Page, sqlPart: string) {
  await expect(page.getByTestId('dialog-sql')).toContainText(sqlPart);
  await page.getByTestId('dialog-confirm').click();
}

async function typeBody(page: Page, sql: string) {
  await page.getByTestId('routine-body').getByTestId('sql-editor').click();
  await page.keyboard.press('ControlOrMeta+A');
  await page.keyboard.press('Delete');
  await page.keyboard.insertText(sql);
}

test('create, run, edit and drop a procedure and a function', async ({ page }) => {
  const db = `alice_routines_${Date.now()}`;
  await login(page);
  await runSQL(page, `CREATE DATABASE ${db}`);
  try {
    await page.goto(`/db/${db}`);
    await page.getByTestId('db-tab-routines').click();
    await expect(page.getByTestId('routines-empty')).toBeVisible();

    await page.getByTestId('routine-create').click();
    await page.getByTestId('routine-name').fill('bump');
    await page.getByTestId('routine-param-add').click();
    await page.getByTestId('routine-param-name-0').fill('a');
    await page.getByTestId('routine-param-add').click();
    await page.getByTestId('routine-param-mode-1').selectOption('OUT');
    await page.getByTestId('routine-param-name-1').fill('b');
    await page.getByTestId('routine-param-type-1').fill('varchar(20)');
    await typeBody(page, "BEGIN\n  SET b = CONCAT(a + 1, '!');\nEND");
    await page.getByTestId('routine-comment').fill('adds one');
    await page.getByTestId('routine-form-submit').click();
    await confirm(page, 'CREATE PROCEDURE `' + db + '`.`bump`(IN `a` int, OUT `b` varchar(20))');
    await expect(page.getByTestId('routine-row')).toHaveCount(1);

    await page.getByTestId('routine-create').click();
    await page.getByTestId('routine-type').selectOption('FUNCTION');
    await page.getByTestId('routine-name').fill('twice');
    await page.getByTestId('routine-param-add').click();
    await page.getByTestId('routine-param-name-0').fill('x');
    await page.getByTestId('routine-returns').fill('int');
    await typeBody(page, 'RETURN x * 2;');
    await page.getByTestId('routine-deterministic').check();
    await page.getByTestId('routine-form-submit').click();
    await confirm(page, 'RETURNS int\nDETERMINISTIC\nRETURN x * 2');
    await expect(page.getByTestId('routine-row')).toHaveCount(2);

    // a body the server refuses keeps the old procedure and shows the error in the form
    await page.getByTestId('routine-row').filter({ hasText: 'bump' }).getByTestId('routine-edit').click();
    await expect(page.getByTestId('routine-body')).toContainText('CONCAT');
    await expect(page.getByTestId('routine-param-mode-1')).toHaveValue('OUT');
    await typeBody(page, 'BEGIN SET b = ; END');
    await page.getByTestId('routine-form-submit').click();
    await confirm(page, 'DROP PROCEDURE');
    await expect(page.getByTestId('routine-form-error')).toContainText('1064');
    await typeBody(page, "BEGIN SET b = CONCAT(a + 10, '!'); END");
    await page.getByTestId('routine-form-submit').click();
    await confirm(page, 'DROP PROCEDURE');
    await expect(page.getByTestId('routine-form')).toBeHidden();

    await page.getByTestId('routine-row').filter({ hasText: 'bump' }).getByTestId('routine-execute').click();
    await expect(page).toHaveURL(/\/sql/);
    await expect(page.getByTestId('sql-view').getByTestId('sql-editor')).toContainText('CALL `' + db + '`.`bump`(NULL /* a int */, @b);');
    await page.getByTestId('sql-view').getByTestId('sql-editor').click();
    await page.keyboard.press('ControlOrMeta+A');
    await page.keyboard.insertText(`CALL bump(5, @b);\nSELECT @b AS b, twice(21) AS t`);
    await page.getByTestId('sql-run').click();
    await expect(page.getByTestId('sql-result').nth(1)).toContainText('15!');
    await expect(page.getByTestId('sql-result').nth(1)).toContainText('42');

    await page.goto(`/db/${db}/routines`);
    await page.getByTestId('routine-row').filter({ hasText: 'twice' }).getByTestId('routine-drop').click();
    await confirm(page, 'DROP FUNCTION `' + db + '`.`twice`');
    await expect(page.getByTestId('routine-row')).toHaveCount(1);
  } finally {
    await runSQL(page, `DROP DATABASE ${db}`);
  }
});

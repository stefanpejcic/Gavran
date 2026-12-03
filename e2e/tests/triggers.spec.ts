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

test('triggers are made and changed from the structure tab, events from the database', async ({ page }) => {
  const db = `alice_trg_${Date.now()}`;
  await login(page);
  await runSQL(page, `CREATE DATABASE ${db}; CREATE TABLE ${db}.t (id INT PRIMARY KEY, n INT)`);
  try {
    await page.goto(`/db/${db}/table/t`);
    await page.getByTestId('table-tab-triggers').click();
    await page.getByTestId('trigger-create').click();
    await page.getByTestId('trigger-name').fill('t_bi');
    await page.getByTestId('trigger-timing').selectOption('BEFORE');
    await page.getByTestId('trigger-event').selectOption('INSERT');
    await typeIn(page, 'trigger-body', 'SET NEW.n = COALESCE(NEW.n, 0) + 1');
    await page.getByTestId('trigger-form-submit').click();
    await confirm(page, 'CREATE TRIGGER `' + db + '`.`t_bi` BEFORE INSERT ON `' + db + '`.`t` FOR EACH ROW');
    await expect(page.getByTestId('trigger-row')).toHaveCount(1);

    await page.getByTestId('trigger-edit').click();
    await expect(page.getByTestId('trigger-body')).toContainText('COALESCE');
    await typeIn(page, 'trigger-body', 'SET NEW.n = ');
    await page.getByTestId('trigger-form-submit').click();
    await confirm(page, 'DROP TRIGGER');
    await expect(page.getByTestId('trigger-form-error')).toContainText('1064');
    await typeIn(page, 'trigger-body', 'SET NEW.n = 7');
    await page.getByTestId('trigger-form-submit').click();
    await confirm(page, 'DROP TRIGGER');
    await expect(page.getByTestId('trigger-form')).toBeHidden();
    await expect(page.getByTestId('trigger-row')).toContainText('SET NEW.n = 7');

    await page.goto(`/db/${db}`);
    await page.getByTestId('db-tab-triggers').click();
    await expect(page.getByTestId('triggers').getByTestId('trigger-row')).toContainText('t_bi');
    await page.getByTestId('db-tab-events').click();
    await page.getByTestId('event-create').click();
    await page.getByTestId('event-name').fill('cleanup');
    await page.getByTestId('event-every').fill('2');
    await page.getByTestId('event-unit').selectOption('HOUR');
    await typeIn(page, 'event-body', 'DELETE FROM t WHERE n > 100');
    await page.getByTestId('event-form-submit').click();
    await confirm(page, 'CREATE EVENT `' + db + '`.`cleanup` ON SCHEDULE EVERY 2 HOUR ON COMPLETION PRESERVE ENABLE');
    await expect(page.getByTestId('event-row')).toContainText('every 2 hour');

    await page.getByTestId('event-edit').click();
    await page.getByTestId('event-once').check();
    await page.getByTestId('event-at').fill('2031-05-06T07:08');
    await page.getByTestId('event-enabled').uncheck();
    await page.getByTestId('event-form-submit').click();
    await confirm(page, "ALTER EVENT `" + db + "`.`cleanup` ON SCHEDULE AT '2031-05-06 07:08:00'");
    await expect(page.getByTestId('event-row')).toContainText('2031-05-06 07:08');
    await expect(page.getByTestId('event-row')).toContainText('disabled');

    await page.getByTestId('event-drop').click();
    await confirm(page, 'DROP EVENT');
    await expect(page.getByTestId('events-empty')).toBeVisible();
  } finally {
    await runSQL(page, `DROP DATABASE ${db}`);
  }
});

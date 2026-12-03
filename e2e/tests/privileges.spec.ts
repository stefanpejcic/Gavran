// SPDX-License-Identifier: GPL-3.0-or-later

import { expect, test } from '@playwright/test';
import { login, runSQL } from './helpers';

test('the privileges tabs list who may use a database or a table, and open their privileges', async ({ page }) => {
  const user = `gvt_tab_${Date.now()}`;
  await login(page, 'carol');
  await runSQL(page, `CREATE USER '${user}'@'%' IDENTIFIED BY 'x-pass-1'; GRANT SELECT ON shop.* TO '${user}'@'%'; GRANT UPDATE (city) ON shop.customers TO '${user}'@'%'`);
  try {
    await page.goto('/db/shop');
    await page.getByTestId('db-tab-privileges').click();
    await expect(page).toHaveURL(/\/db\/shop\/privileges$/);
    const rows = page.getByTestId('holder-row').filter({ hasText: user });
    await expect(rows).toHaveCount(1);
    await expect(rows).toContainText('Database-specific');
    await expect(rows).toContainText('SELECT');
    // the server admin holds global privileges, which reach every database
    await expect(page.getByTestId('holder-row').filter({ hasText: 'carol' }).first()).toContainText('Global');

    await page.goto('/db/shop/table/customers');
    await page.getByTestId('table-tab-privileges').click();
    await expect(page).toHaveURL(/\/table\/customers\/privileges$/);
    await expect(rows).toHaveCount(2);
    await expect(rows.filter({ hasText: 'Column-specific' })).toContainText('UPDATE (`city`)');

    await rows.first().getByTestId('holder-edit').click();
    await expect(page.getByTestId('privileges')).toContainText(user);
    await expect(page.getByTestId('grant-line').filter({ hasText: 'SELECT' }).first()).toBeVisible();
  } finally {
    await runSQL(page, `DROP USER '${user}'@'%'`);
  }
});

test('an account that may not read the account list is told so on the privileges tab', async ({ page }) => {
  await login(page);
  await page.goto('/db/shop/privileges');
  await expect(page.getByTestId('holders-error')).toBeVisible();
});

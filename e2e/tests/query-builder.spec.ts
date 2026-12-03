// SPDX-License-Identifier: GPL-3.0-or-later

import { expect, test } from '@playwright/test';
import { login } from './helpers';

const field = (table: string, column: string) => JSON.stringify([table, column]);

test('the query tab builds a join from foreign keys and runs it in the SQL editor', async ({ page }) => {
  await login(page);
  await page.goto('/db/shop');
  await page.getByTestId('db-tab-query').click();
  await expect(page).toHaveURL(/\/db\/shop\/query$/);
  await page.getByTestId('qbe-reset').click();

  await page.getByTestId('qbe-field-0').selectOption(field('customers', 'name'));
  await page.getByTestId('qbe-sort-0').selectOption('ASC');
  await page.getByTestId('qbe-field-1').selectOption(field('orders', 'status'));
  await page.getByTestId('qbe-op-1').selectOption('=');
  await page.getByTestId('qbe-value-1').fill('paid');
  await page.getByTestId('qbe-add').click();
  await page.getByTestId('qbe-field-3').selectOption(field('customers', 'city'));
  await page.getByTestId('qbe-show-3').uncheck();
  await page.getByTestId('qbe-op-3').selectOption('IS NOT NULL');
  await expect(page.getByTestId('qbe-value-3')).toBeDisabled();

  const sql = page.getByTestId('qbe-sql');
  await expect(sql).toContainText('LEFT JOIN `orders` ON `orders`.`customer_id` = `customers`.`id`');
  await expect(sql).toContainText("WHERE `orders`.`status` = 'paid'");
  await expect(sql).toContainText('AND `customers`.`city` IS NOT NULL');
  await expect(sql).toContainText('ORDER BY `customers`.`name` ASC');

  // the form is kept in this browser
  await page.reload();
  await expect(page.getByTestId('qbe-value-1')).toHaveValue('paid');

  await page.getByTestId('qbe-run').click();
  await expect(page).toHaveURL(/\/sql\?db=shop/);
  await expect(page.getByTestId('sql-view').getByTestId('sql-editor')).toContainText("WHERE `orders`.`status` = 'paid'");
  await page.getByTestId('sql-run').click();
  await expect(page.getByTestId('sql-result').first()).toBeVisible();
  await expect(page.getByTestId('sql-result').first()).not.toContainText('Error');
});

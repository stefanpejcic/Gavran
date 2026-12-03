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

test('the visual builder places tables, picks columns and joins them by dragging', async ({ page }) => {
  await login(page);
  await page.goto('/db/shop/query');
  await page.getByTestId('qbe-reset').click();
  const canvas = page.getByTestId('qbe-canvas');
  const sql = page.getByTestId('qbe-sql');

  await page.getByTestId('qbe-visual-add-orders').click();
  await page.getByTestId('qbe-visual-add-customers').click();
  await expect(canvas.getByTestId('qbe-visual-table')).toHaveCount(2);
  await expect(sql).toContainText('SELECT *\nFROM `orders`\nLEFT JOIN `customers` ON `orders`.`customer_id` = `customers`.`id`');

  await canvas.locator('[data-col="customers.name"]').click();
  await expect(sql).toContainText('SELECT `customers`.`name`');
  await expect(page.getByTestId('qbe-field-0')).toHaveValue(JSON.stringify(['customers', 'name']));

  // drag from a column's handle to a column of the other table
  const from = await canvas.locator('[data-handle="orders.note"]').boundingBox();
  const to = await canvas.locator('[data-col="customers.email"]').boundingBox();
  await page.mouse.move(from!.x + from!.width / 2, from!.y + from!.height / 2);
  await page.mouse.down();
  await page.mouse.move(to!.x + to!.width / 2, to!.y + to!.height / 2, { steps: 8 });
  await page.mouse.up();
  await expect(page.getByTestId('qbe-join')).toHaveCount(1);
  await expect(sql).toContainText('INNER JOIN `customers` ON `orders`.`note` = `customers`.`email`');
  await page.getByTestId('qbe-join-kind-0').selectOption('LEFT');
  await expect(sql).toContainText('LEFT JOIN `customers` ON `orders`.`note` = `customers`.`email`');
  await page.getByTestId('qbe-join-remove-0').click();
  await expect(sql).toContainText('ON `orders`.`customer_id` = `customers`.`id`');

  // a table moves by its header, and the canvas is kept in this browser
  const box = canvas.getByTestId('qbe-visual-table').first();
  const before = await box.getAttribute('transform');
  const head = await box.getByTestId('qbe-visual-head').boundingBox();
  await page.mouse.move(head!.x + 20, head!.y + 10);
  await page.mouse.down();
  await page.mouse.move(head!.x + 20, head!.y + 200, { steps: 5 });
  await page.mouse.up();
  await expect(box).not.toHaveAttribute('transform', before!);
  await page.reload();
  await expect(canvas.getByTestId('qbe-visual-table')).toHaveCount(2);

  await page.getByTestId('qbe-visual-remove-orders').click();
  await expect(sql).toHaveText('SELECT `customers`.`name`\nFROM `customers`');
});

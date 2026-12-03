// SPDX-License-Identifier: GPL-3.0-or-later

import { expect, test, type Page } from '@playwright/test';
import { failOnDialog, login, runSQL } from './helpers';

async function type(page: Page, sql: string) {
  const ed = page.getByTestId('sql-editor');
  await ed.click();
  await page.keyboard.press('ControlOrMeta+A');
  await page.keyboard.press('Delete');
  await page.keyboard.insertText(sql);
}

test('run several statements with one result each', async ({ page }) => {
  failOnDialog(page);
  await login(page);
  await page.goto('/sql?db=shop');
  await type(page, "SELECT id, name FROM customers ORDER BY id;\nSET @a = 1;\nSELECT '<script>alert(1)</script>' AS x, NULL AS n");
  await page.getByTestId('sql-run').click();
  const results = page.getByTestId('sql-result');
  await expect(results).toHaveCount(3);
  await expect(results.nth(0)).toContainText('5 rows');
  await expect(results.nth(1)).toContainText('0 rows affected');
  await expect(results.nth(2)).toContainText('<script>alert(1)</script>');
  await expect(results.nth(2)).toContainText('NULL');
});

test('keyboard runs the statement under the cursor; errors stop the rest', async ({ page }) => {
  await login(page);
  await page.goto('/sql?db=shop');
  await type(page, 'SELECT 1 AS one;\nSELECT 2 AS two');
  await page.keyboard.press('ControlOrMeta+Shift+Enter');
  await expect(page.getByTestId('sql-result')).toHaveCount(1);
  await expect(page.getByTestId('sql-result')).toContainText('two');

  await type(page, 'SELECT 1; SELECT * FROM missing_table; SELECT 3');
  await page.keyboard.press('ControlOrMeta+Enter');
  await expect(page.getByTestId('sql-result')).toHaveCount(2);
  await expect(page.getByTestId('sql-result-error')).toContainText('#1146');
  await expect(page.getByTestId('sql-stopped')).toBeVisible();
});

test('explain the current statement', async ({ page }) => {
  await login(page);
  await page.goto('/sql?db=shop');
  await type(page, 'SELECT * FROM orders WHERE customer_id = 1');
  await page.getByTestId('sql-explain').click();
  await expect(page.getByTestId('sql-result')).toContainText('EXPLAIN SELECT');
  await expect(page.getByTestId('sql-result')).toContainText('orders');
});

test('destructive statements ask first and show the SQL', async ({ page }) => {
  const db = `alice_sql_${Date.now()}`;
  await login(page);
  await runSQL(page, `CREATE DATABASE ${db}; CREATE TABLE ${db}.t (a INT); INSERT INTO ${db}.t VALUES (1), (2)`);
  try {
    await page.goto(`/sql?db=${db}`);
    await type(page, 'DELETE FROM t');
    await page.getByTestId('sql-run').click();
    await expect(page.getByTestId('dialog-sql')).toHaveText('DELETE FROM t');
    await page.getByTestId('dialog-cancel').click();
    await expect(page.getByTestId('sql-result')).toHaveCount(0);
    await page.getByTestId('sql-run').click();
    await page.getByTestId('dialog-confirm').click();
    await expect(page.getByTestId('sql-result')).toContainText('2 rows affected');
  } finally {
    await runSQL(page, `DROP DATABASE ${db}`);
  }
});

test('cancel a running query', async ({ page }) => {
  await login(page);
  await page.goto('/sql');
  await type(page, 'SELECT SLEEP(30) AS s');
  await page.getByTestId('sql-run').click();
  await expect(page.getByTestId('sql-cancel')).toBeVisible();
  await page.waitForTimeout(500);
  await page.getByTestId('sql-cancel').click();
  await expect(page.getByTestId('sql-result')).toBeVisible({ timeout: 5000 });
  await expect(page.getByTestId('sql-cancel')).toHaveCount(0);
});

test('autocomplete offers tables and the draft survives a reload', async ({ page }) => {
  await login(page);
  await page.goto('/sql?db=shop');
  await type(page, 'SELECT * FROM cust');
  await page.keyboard.press('Control+Space');
  await expect(page.locator('.cm-tooltip-autocomplete')).toContainText('customers');
  await page.keyboard.press('Escape');
  await page.waitForTimeout(600);
  await page.reload();
  await expect(page.getByTestId('sql-editor')).toContainText('SELECT * FROM cust');
});

test('the editor is styled under the strict CSP', async ({ page }) => {
  const violations: string[] = [];
  page.on('console', (m) => {
    if (/Content Security Policy/i.test(m.text())) violations.push(m.text());
  });
  await login(page);
  await page.goto('/sql?db=shop');
  await expect(page.locator('.cm-gutters')).toHaveCSS('display', 'flex');
  expect(violations).toEqual([]);
});

test('the sidebar opens the editor for the current database', async ({ page }) => {
  await login(page);
  await page.goto('/db/shop');
  await page.getByTestId('nav-sql').click();
  await expect(page).toHaveURL(/\/sql\?db=shop$/);
  await expect(page.getByTestId('sql-database')).toHaveValue('shop');
});

test('runs are kept in history and queries can be saved, both in the browser', async ({ page }) => {
  await login(page);
  await page.goto('/sql?db=shop');
  await type(page, 'SELECT COUNT(*) AS n FROM customers');
  await page.getByTestId('sql-run').click();
  await expect(page.getByTestId('sql-result')).toHaveCount(1);
  await type(page, 'SELECT nope');
  await page.getByTestId('sql-run').click();
  await expect(page.getByTestId('sql-result')).toContainText('1054');

  await page.getByTestId('sql-history').click();
  const entries = page.getByTestId('history-entry');
  await expect(entries.first()).toContainText('SELECT nope');
  await expect(entries.nth(1)).toContainText('SELECT COUNT(*) AS n FROM customers');
  await entries.nth(1).getByRole('button').click();
  await expect(page.getByTestId('sql-editor')).toHaveText('SELECT COUNT(*) AS n FROM customers');

  await page.getByTestId('sql-save').click();
  await page.getByTestId('save-query-name').fill('customer count');
  await page.getByTestId('save-query-submit').click();
  await page.getByTestId('sql-saved').click();
  await expect(page.getByTestId('saved-entry')).toContainText('customer count');

  // the saved query opens on its own database from the editor of another
  await page.goto('/sql');
  await page.getByTestId('sql-saved').click();
  await page.getByTestId('saved-entry').filter({ hasText: 'customer count' }).getByRole('button').first().click();
  await expect(page).toHaveURL(/\/sql\?db=shop/);
  await expect(page.getByTestId('sql-editor')).toHaveText('SELECT COUNT(*) AS n FROM customers');
  await page.reload();
  await page.getByTestId('sql-saved').click();
  await page.getByTestId('saved-entry').getByTestId('saved-delete').click();
  await expect(page.getByTestId('saved-entry')).toHaveCount(0);
});

test('a result with numbers can be drawn as a chart and exported', async ({ page }) => {
  failOnDialog(page);
  await login(page);
  await page.goto('/sql?db=shop');
  await type(page, "SELECT c.city, COUNT(*) AS orders, SUM(o.id) AS ids FROM orders o JOIN customers c ON c.id = o.customer_id GROUP BY c.city ORDER BY c.city; SELECT 'text only' AS t");
  await page.getByTestId('sql-run').click();
  const results = page.getByTestId('sql-result');
  await expect(results).toHaveCount(2);
  await expect(results.nth(1).getByTestId('sql-chart-toggle')).toHaveCount(0);
  await results.first().getByTestId('sql-chart-toggle').click();
  const chart = results.first().getByTestId('chart-panel');
  const bars = await chart.getByTestId('chart-bar').count();
  expect(bars).toBeGreaterThan(1);
  await expect(chart.getByTestId('chart-legend')).toContainText('orders');

  await chart.getByTestId('chart-y-ids').uncheck();
  await expect(chart.getByTestId('chart-legend')).toHaveCount(0);
  expect(await chart.getByTestId('chart-bar').count()).toBe(bars / 2);

  await chart.getByTestId('chart-kind').selectOption('line');
  await expect(chart.getByTestId('chart-line')).toHaveCount(1);
  const svg = chart.getByTestId('chart-svg');
  const box = (await svg.boundingBox())!;
  await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2);
  await expect(chart.getByTestId('chart-tooltip')).toContainText('orders');

  const download = page.waitForEvent('download');
  await chart.getByTestId('chart-export').click();
  expect((await download).suggestedFilename()).toBe('chart.svg');
});

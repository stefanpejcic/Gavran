// SPDX-License-Identifier: GPL-3.0-or-later
// Takes the website's screenshots from the demo: MySQL pictures keep their plain names, PostgreSQL ones start with pg-.
// Build and serve the demo first, then: node screenshots/site.mjs [demo URL] [name ...]

import { chromium } from '@playwright/test';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const url = process.argv[2] ?? 'http://localhost:4794';
const only = process.argv.slice(3);
const out = join(dirname(fileURLToPath(import.meta.url)), '../../site/screens');
const browser = await chromium.launch();

async function open(server, { theme = 'light', phone = false } = {}) {
  const context = await browser.newContext({ viewport: phone ? { width: 390, height: 844 } : { width: 1440, height: 900 }, colorScheme: theme, locale: 'en-US' });
  const page = await context.newPage();
  await page.goto(url);
  await page.getByTestId(`login-server-${server}`).check({ force: true });
  await page.getByTestId('login-submit').click();
  await page.getByTestId('login-form').waitFor({ state: 'detached', timeout: 60_000 });
  return {
    page,
    async shot(name, path, act) {
      if (only.length && !only.includes(name)) return;
      await page.goto(url + path);
      // the demo's own banner is not part of the product
      await page.addStyleTag({ content: '[data-testid=demo-banner] { display: none !important; }' });
      await page.waitForLoadState('networkidle');
      await act?.(page);
      await page.waitForTimeout(500);
      await page.screenshot({ path: join(out, `${name}.jpg`), type: 'jpeg', quality: 82 });
      console.log(name);
    },
    close: () => context.close(),
  };
}

const run = (sql) => async (page) => {
  await page.getByTestId('sql-editor').click();
  await page.keyboard.press('ControlOrMeta+A');
  await page.keyboard.insertText(sql);
  await page.getByTestId('sql-run').click();
  await page.getByTestId('sql-result').first().waitFor();
};

const mysqlQuery = `SELECT c.name, COUNT(*) AS orders, SUM(i.quantity * i.unit_price) AS total
FROM customers c
JOIN orders o ON o.customer_id = c.id
JOIN order_items i ON i.order_id = o.id
GROUP BY c.id
ORDER BY total DESC;`;
const postgresQuery = `SELECT title, price, tags, details->>'color' AS color
FROM products
WHERE tags && '{gift,light}'
ORDER BY price DESC;

UPDATE products SET stock = stock - 1
WHERE sku = 'RAV-05'
RETURNING sku, stock;`;

const my = await open('MySQL');
await my.shot('table-light', '/db/shop/table/orders');
await my.shot('sql', '/sql?db=shop', run(mysqlQuery));
await my.shot('edit-row', '/db/shop/table/orders', (p) => p.getByTestId('rows-grid').locator('tbody tr').nth(1).getByRole('button').first().click());
await my.shot('structure', '/db/shop/table/customers/structure', (p) => p.getByTestId('column-add').click());
await my.shot('designer', '/db/shop/designer');
await my.shot('query', '/db/shop/query', async (p) => {
  for (const t of ['orders', 'customers']) await p.getByTestId(`qbe-visual-add-${t}`).click();
  for (const c of ['customers.name', 'orders.status', 'orders.placed_at']) await p.getByTestId('qbe-canvas').locator(`[data-col="${c}"]`).click();
});
await my.shot('export', '/db/shop/export');
await my.close();

const dark = await open('MySQL', { theme: 'dark' });
await dark.shot('table-dark', '/db/shop/table/orders');
await dark.close();

const pg = await open('PostgreSQL');
await pg.shot('pg-table', '/db/shop/table/products?schema=public');
await pg.shot('pg-tables', '/db/shop');
await pg.shot('pg-sql', '/sql?db=shop', run(postgresQuery));
await pg.shot('pg-structure', '/db/shop/table/order_items/structure?schema=public');
await pg.shot('pg-roles', '/server/users');
await pg.close();

const phone = await open('MySQL', { phone: true });
await phone.shot('phone', '/db/shop/table/orders');
await phone.shot('phone-sql', '/sql?db=shop', run('SELECT status, COUNT(*) AS orders\nFROM orders\nGROUP BY status;'));
await phone.close();
await browser.close();

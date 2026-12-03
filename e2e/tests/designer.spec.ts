// SPDX-License-Identifier: GPL-3.0-or-later

import { readFile } from 'node:fs/promises';
import { expect, test } from '@playwright/test';
import { failOnDialog, login } from './helpers';

test('the designer draws tables and keys, keeps moved boxes and exports SVG', async ({ page }) => {
  failOnDialog(page);
  await login(page);
  await page.goto('/db/shop');
  await page.getByTestId('db-tab-designer').click();
  await expect(page).toHaveURL(/\/db\/shop\/designer$/);
  const canvas = page.getByTestId('designer-canvas');
  await expect(canvas.getByTestId('designer-table')).toHaveCount(6);
  await expect(canvas.getByTestId('designer-link')).toHaveCount(3);

  const orders = canvas.locator('[data-table="orders"]');
  const before = await orders.boundingBox();
  const head = orders.getByTestId('designer-table-head');
  const hb = (await head.boundingBox())!;
  await page.mouse.move(hb.x + 20, hb.y + 10);
  await page.mouse.down();
  await page.mouse.move(hb.x + 140, hb.y + 90, { steps: 5 });
  await page.mouse.up();
  const after = (await orders.boundingBox())!;
  expect(Math.round(after.x - before!.x)).toBe(120);

  await page.reload();
  const kept = (await canvas.locator('[data-table="orders"]').boundingBox())!;
  expect(Math.round(kept.x)).toBe(Math.round(after.x));

  const download = page.waitForEvent('download');
  await page.getByTestId('designer-export').click();
  const file = await download;
  expect(file.suggestedFilename()).toBe('shop.svg');
  const svg = await readFile((await file.path())!, 'utf8');
  expect(svg).toContain('<svg xmlns="http://www.w3.org/2000/svg"');
  expect(svg).toContain('>order_items<');

  await page.getByTestId('designer-reset').click();
  const reset = (await canvas.locator('[data-table="orders"]').boundingBox())!;
  expect(Math.round(reset.x)).toBe(Math.round(before!.x));

  await canvas.locator('[data-table="customers"]').getByTestId('designer-table-open').click();
  await expect(page).toHaveURL(/\/db\/shop\/table\/customers$/);
});

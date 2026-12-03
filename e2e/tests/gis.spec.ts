// SPDX-License-Identifier: GPL-3.0-or-later

import { expect, test } from '@playwright/test';
import { failOnDialog, login } from './helpers';

test('spatial columns are drawn from browse and from SQL results', async ({ page }) => {
  failOnDialog(page);
  await login(page);
  await page.goto('/db/edge_cases/table/geo');
  await page.getByTestId('rows-gis-toggle').click();
  const gis = page.getByTestId('gis');
  await expect(gis.getByTestId('gis-svg')).toBeVisible();
  await expect(gis.getByTestId('gis-point')).toHaveCount(1);
  await gis.getByTestId('gis-column').selectOption('area');
  await expect(gis.getByTestId('gis-path')).toHaveCount(1);
  await expect(gis.getByTestId('gis-point')).toHaveCount(0);
  await gis.getByTestId('gis-path').hover();
  await expect(gis.getByTestId('gis-tooltip')).toContainText('1');
  const [download] = await Promise.all([page.waitForEvent('download'), gis.getByTestId('gis-export').click()]);
  expect(download.suggestedFilename()).toMatch(/\.svg$/);

  // tables without geometry offer no map
  await page.goto('/db/shop/table/customers');
  await expect(page.getByTestId('rows-grid')).toBeVisible();
  await expect(page.getByTestId('rows-gis-toggle')).toHaveCount(0);

  await page.goto('/sql?db=edge_cases');
  await page.getByTestId('sql-view').getByTestId('sql-editor').click();
  await page.keyboard.press('ControlOrMeta+A');
  await page.keyboard.insertText("SELECT id, ST_AsText(location) AS here FROM geo UNION ALL SELECT 2, 'LINESTRING(20 44, 21 45)'");
  await page.getByTestId('sql-run').click();
  await page.getByTestId('sql-gis-toggle').first().click();
  await expect(page.getByTestId('gis').getByTestId('gis-point')).toHaveCount(1);
  await expect(page.getByTestId('gis').getByTestId('gis-path')).toHaveCount(1);
});

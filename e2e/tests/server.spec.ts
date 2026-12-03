// SPDX-License-Identifier: GPL-3.0-or-later

import { expect, test } from '@playwright/test';
import { login } from './helpers';

test('server pages show status, variables and processes, and stop a running statement', async ({ page, context }) => {
  await login(page);
  await page.getByTestId('nav-server').click();
  await expect(page).toHaveURL(/\/server$/);
  await expect(page.getByTestId('overview-uptime')).not.toBeEmpty();
  await expect(page.getByTestId('overview-connections')).toContainText('/');

  await page.getByTestId('top-tab-variables').click();
  await page.getByTestId('listing-variables-filter').fill('max_connections');
  await expect(page.getByTestId('listing-variables-row').first()).toContainText('max_connections');

  await page.getByTestId('top-tab-replication').click();
  await expect(page.getByTestId('server-error-binlogs')).toContainText('1227');

  // a slow statement from another tab shows up and can be stopped from here; its alias is unique,
  // since the SQL editor test runs its own SLEEP as the same user at the same time
  const tag = `slept_${Date.now()}`;
  const other = await context.newPage();
  await other.goto('/sql?db=shop');
  await other.getByTestId('sql-editor').click();
  await other.keyboard.press('ControlOrMeta+A');
  await other.keyboard.insertText(`SELECT SLEEP(30) AS ${tag}`);
  await other.getByTestId('sql-run').click();

  await page.getByTestId('top-tab-status').click();
  await page.getByTestId('status-tab-processes').click();
  const row = page.getByTestId('processes-row').filter({ hasText: tag });
  await expect(async () => {
    await page.getByTestId('processes-refresh').click();
    await expect(row).toHaveCount(1, { timeout: 1000 });
  }).toPass({ timeout: 10_000 });
  await row.getByTestId('process-kill-query').click();
  await expect(page.getByTestId('dialog-sql')).toContainText('KILL QUERY');
  await page.getByTestId('dialog-confirm').click();
  await expect(other.getByTestId('sql-result')).toBeVisible({ timeout: 10_000 });
  await expect(other.getByTestId('sql-cancel')).toHaveCount(0);
});

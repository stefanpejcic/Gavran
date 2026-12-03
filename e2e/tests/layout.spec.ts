// SPDX-License-Identifier: GPL-3.0-or-later

import { expect, test } from '@playwright/test';
import { login } from './helpers';

const SERVER_TABS = ['databases', 'sql', 'status', 'users', 'export', 'import', 'settings', 'replication', 'variables', 'charsets', 'engines', 'plugins'];

test('the home page has settings and server panels, and the server tabs in the familiar order', async ({ page }) => {
  await login(page);
  await expect(page.getByTestId('home-view')).toBeVisible();
  await expect(page.getByTestId('breadcrumb')).toContainText('MySQL 8.4');
  const tabs = page.getByTestId('top-tabs').getByRole('link');
  await expect(tabs).toHaveCount(SERVER_TABS.length);
  for (const [i, id] of SERVER_TABS.entries()) await expect(tabs.nth(i)).toHaveAttribute('data-testid', `top-tab-${id}`);

  await expect(page.getByTestId('home-general')).toBeVisible();
  await page.getByTestId('home-appearance').locator('[data-value="dark"]').click();
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark');
  await expect(page.getByTestId('server-info').getByTestId('info-version')).toContainText('MySQL 8.4');

  await page.getByTestId('top-tab-databases').click();
  await expect(page).toHaveURL(/\/server\/databases$/);
  await expect(page.getByTestId('top-tab-databases')).toHaveAttribute('aria-current', 'page');
  await expect(page.getByTestId('db-table')).toContainText('shop');

  await page.getByTestId('top-tab-status').click();
  await expect(page).toHaveURL(/\/server$/);
  await expect(page.getByTestId('overview-uptime')).not.toBeEmpty();
  await page.getByTestId('status-tab-processes').click();
  await expect(page.getByTestId('top-tab-status')).toHaveAttribute('aria-current', 'page');

  await page.getByTestId('top-tab-charsets').click();
  await expect(page.getByTestId('listing-charsets-row').first()).toBeVisible();
  await expect(page.getByTestId('listing-collations-row').first()).toBeVisible();

  await page.getByTestId('top-tab-sql').click();
  await expect(page).toHaveURL(/\/sql$/);
  await expect(page.getByTestId('top-tab-sql')).toHaveAttribute('aria-current', 'page');

  await page.getByTestId('top-tab-export').click();
  await page.getByTestId('server-transfer-db').selectOption('shop');
  await page.getByTestId('server-transfer-open').click();
  await expect(page.getByTestId('export-form')).toBeVisible();
});

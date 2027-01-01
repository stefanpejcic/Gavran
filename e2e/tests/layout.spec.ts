// SPDX-License-Identifier: GPL-3.0-or-later

import { expect, test } from '@playwright/test';
import { login } from './helpers';

const SERVER_TABS = ['databases', 'sql', 'status', 'users', 'export', 'import', 'settings', 'replication', 'variables', 'charsets', 'engines', 'plugins'];

test('the home page has settings and server panels, and the server tabs in the familiar order', async ({ page }) => {
  await login(page);
  await expect(page.getByTestId('home-view')).toBeVisible();
  await expect(page.getByRole('banner').getByTestId('breadcrumb')).toHaveText('Server: MySQL 8.4');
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

test('database and table tabs follow phpMyAdmin, and Search and Insert open their forms', async ({ page }) => {
  await login(page);
  await page.goto('/db/shop');
  const dbTabs = ['structure', 'sql', 'search', 'query', 'export', 'import', 'operations', 'privileges', 'routines', 'events', 'triggers', 'designer'];
  const tabs = page.getByTestId('top-tabs').getByRole('link');
  for (const [i, id] of dbTabs.entries()) await expect(tabs.nth(i)).toHaveAttribute('data-testid', `db-tab-${id}`);
  await expect(page.getByTestId('breadcrumb')).toContainText('Database: shop');

  await page.goto('/db/shop/table/customers');
  const tableTabs = ['browse', 'structure', 'sql', 'search', 'insert', 'export', 'import', 'privileges', 'operations', 'triggers'];
  for (const [i, id] of tableTabs.entries()) await expect(tabs.nth(i)).toHaveAttribute('data-testid', `table-tab-${id}`);
  await expect(page.getByTestId('table-tab-browse')).toHaveAttribute('aria-current', 'page');

  await page.getByTestId('table-tab-search').click();
  await expect(page.getByTestId('filter-city')).toBeVisible();

  await page.getByTestId('table-tab-insert').click();
  await expect(page.getByTestId('row-form')).toBeVisible();
  await page.getByTestId('row-form').getByRole('button', { name: 'Cancel' }).click();
  await expect(page).toHaveURL(/\/db\/shop\/table\/customers$/);
  await expect(page.getByTestId('table-tab-browse')).toHaveAttribute('aria-current', 'page');
});

test('opening a database keeps the sidebar links in place, with all databases at the bottom', async ({ page }) => {
  await login(page);
  await page.goto('/server/databases');
  const before = await page.getByTestId('nav-filter').boundingBox();
  await expect(page.getByTestId('nav-back')).toHaveCount(0);
  await page.goto('/db/shop');
  await expect(page.getByTestId('nav-tables')).toContainText('customers');
  expect((await page.getByTestId('nav-filter').boundingBox())?.y).toBe(before?.y);
  const nav = await page.getByRole('navigation', { name: /databases/i }).boundingBox();
  const back = await page.getByTestId('nav-back').boundingBox();
  expect(Math.abs((back!.y + back!.height) - (nav!.y + nav!.height))).toBeLessThan(24);
  await page.getByTestId('nav-back').click();
  await expect(page.getByTestId('nav-databases')).toContainText('shop');
});

test('Ctrl+K goes to the sidebar filter', async ({ page }) => {
  await login(page);
  await expect(page.getByTestId('home-hero')).toContainText('MySQL');
  await page.keyboard.press('Control+k');
  await expect(page.getByTestId('nav-filter')).toBeFocused();
});

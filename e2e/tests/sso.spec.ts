// SPDX-License-Identifier: GPL-3.0-or-later

import { expect, test } from '@playwright/test';
import { SSO_URL, ssoLink } from './helpers';

test('SSO opens only the databases in the token', async ({ page }) => {
  await page.goto(ssoLink(['shop', 'sso_a_b'], 'sr-Latn', 'dark'));
  await expect(page.getByTestId('session-user')).toContainText('gv_');
  await expect(page.locator('html')).toHaveAttribute('lang', 'sr-Latn');
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark');
  await page.getByTestId('top-tab-databases').click();
  const dbs = page.getByTestId('db-table');
  await expect(dbs).toContainText('shop');
  await expect(dbs).toContainText('sso_a_b');
  await expect(dbs).not.toContainText('sso_axb');
  await expect(dbs).not.toContainText('edge_cases');
  await page.getByTestId('logout').click();
  await expect(page.getByTestId('login-form')).toBeVisible();
});

test('a used or forged SSO link shows an error', async ({ page }) => {
  const link = ssoLink(['shop']);
  await page.goto(link);
  await expect(page.getByTestId('session-user')).toBeVisible();
  await page.context().clearCookies();
  await page.goto(link);
  await expect(page.getByTestId('login-error')).toContainText('invalid or has expired');
  await page.goto(`${SSO_URL}/sso?token=forged.token`);
  await expect(page.getByTestId('login-error')).toBeVisible();
});

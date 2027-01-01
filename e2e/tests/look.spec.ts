// SPDX-License-Identifier: GPL-3.0-or-later

import { expect, test } from '@playwright/test';
import { login } from './helpers';

test.describe('dark system theme', () => {
  test.use({ colorScheme: 'dark' });
  test('follows the system before and after login', async ({ page }) => {
    await page.goto('/');
    const bg = () => page.evaluate(() => getComputedStyle(document.body).backgroundColor);
    expect(await bg()).toBe('rgb(22, 22, 22)');
    await login(page);
    await page.getByRole('banner').getByTestId('theme-select').locator('[data-value="light"]').click();
    expect(await bg()).toBe('rgb(247, 247, 245)');
    await page.reload();
    await expect(page.locator('html')).toHaveAttribute('data-theme', 'light');
  });
});

test.describe('Serbian browser', () => {
  test.use({ locale: 'sr-RS' });
  test('starts in Serbian Latin and switches to English', async ({ page }) => {
    await page.goto('/');
    await expect(page.getByTestId('login-submit')).toHaveText('Prijava');
    await page.getByTestId('language-select').selectOption('en');
    await expect(page.getByTestId('login-submit')).toHaveText('Sign in');
  });
});

test.describe('phone', () => {
  test.use({ viewport: { width: 390, height: 800 } });
  test('the menu shows the sidebar', async ({ page }) => {
    await login(page);
    await expect(page.getByTestId('nav-databases')).toBeHidden();
    await page.getByTestId('dock-menu').click();
    await expect(page.getByTestId('nav-databases')).toBeVisible();
    await page.getByTestId('nav-databases').getByRole('link', { name: 'shop' }).click();
    await expect(page.getByTestId('database-view')).toBeVisible();
  });
});

test('the admin\'s brand replaces the name, logo and colours before and after login', async ({ page }) => {
  let logoDark = true;
  await page.route('**/api/brand', (r) => r.fulfill({ json: { name: 'Example DB', accent: '#14213d', logo: true, logoDark } }));
  await page.route(/\/brand\/logo(-dark)?$/, (r) =>
    r.fulfill({ contentType: 'image/svg+xml', body: '<svg xmlns="http://www.w3.org/2000/svg" width="64" height="16"/>' }),
  );
  await page.goto('/');
  await expect(page).toHaveTitle('Example DB');
  await expect(page.locator('img[src$="/brand/logo"]')).toBeVisible();
  await expect(page.locator('img[src$="/brand/logo-dark"]')).toBeHidden();
  await expect(page.getByTestId('login-submit')).toHaveCSS('background-color', 'rgb(20, 33, 61)');

  await login(page);
  const top = page.getByRole('banner');
  await expect(top.locator('img[src$="/brand/logo-dark"]')).toBeVisible();
  await expect(top.locator('img[src$="/brand/logo"]')).toBeHidden();

  logoDark = false;
  await page.reload();
  await expect(top.locator('img[src$="/brand/logo"]')).toHaveCSS('background-color', 'rgb(255, 255, 255)');
});

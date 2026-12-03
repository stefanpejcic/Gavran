// SPDX-License-Identifier: GPL-3.0-or-later

import { expect, test } from '@playwright/test';
import { login } from './helpers';

test.describe('dark system theme', () => {
  test.use({ colorScheme: 'dark' });
  test('follows the system before and after login', async ({ page }) => {
    await page.goto('/');
    const bg = () => page.evaluate(() => getComputedStyle(document.body).backgroundColor);
    expect(await bg()).toBe('rgb(21, 20, 27)');
    await login(page);
    await page.getByRole('banner').getByTestId('theme-select').locator('[data-value="light"]').click();
    expect(await bg()).toBe('rgb(255, 255, 255)');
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
    await page.getByRole('button', { name: 'Menu' }).click();
    await expect(page.getByTestId('nav-databases')).toBeVisible();
    await page.getByTestId('nav-databases').getByRole('link', { name: 'shop' }).click();
    await expect(page.getByTestId('database-view')).toBeVisible();
  });
});

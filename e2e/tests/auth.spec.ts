// SPDX-License-Identifier: GPL-3.0-or-later

import { expect, test } from '@playwright/test';
import { login, PASSWORD, SERVERS } from './helpers';

for (const server of SERVERS) {
  test(`login and logout on ${server}`, async ({ page }) => {
    await login(page, 'alice', server);
    await expect(page.getByTestId('server-version')).toContainText(server.split(' ')[0]);
    await page.getByTestId('logout').click();
    await expect(page.getByTestId('login-form')).toBeVisible();
    await page.reload();
    await expect(page.getByTestId('login-form')).toBeVisible();
  });
}

test('wrong password is refused without echoing the server', async ({ page }) => {
  await page.goto('/');
  await page.getByTestId('login-user').fill('alice');
  await page.getByTestId('login-password').fill('wrong');
  await page.getByTestId('login-submit').click();
  await expect(page.getByTestId('login-error')).toHaveText('Wrong user name or password.');
});

test('the form remembers server and user, never the password', async ({ page }) => {
  await login(page, 'bob', SERVERS[2]);
  await page.getByTestId('logout').click();
  await expect(page.getByTestId('login-server')).toHaveValue(SERVERS[2]);
  await expect(page.getByTestId('login-user')).toHaveValue('bob');
  await expect(page.getByTestId('login-password')).toHaveValue('');
  const stored = await page.evaluate(() => localStorage.getItem('gavran.login'));
  expect(stored).not.toContain(PASSWORD);
});

test('session survives a reload', async ({ page }) => {
  await login(page);
  await page.reload();
  await expect(page.getByTestId('session-user')).toContainText('alice');
});

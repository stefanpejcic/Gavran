// SPDX-License-Identifier: GPL-3.0-or-later

import { expect, test } from '@playwright/test';
import { PASSWORD } from './helpers';

test('over HTTPS the session cookie is Secure and HSTS is sent', async ({ page, context }) => {
  const res = await page.goto('/');
  expect(res?.headers()['strict-transport-security']).toContain('max-age=');
  await page.getByTestId('login-user').fill('alice');
  await page.getByTestId('login-password').fill(PASSWORD);
  await page.getByTestId('login-submit').click();
  await expect(page.getByTestId('session-user')).toContainText('alice');
  const session = (await context.cookies()).find((c) => c.name === 'gavran_session');
  expect(session?.secure).toBe(true);
  expect(session?.httpOnly).toBe(true);
  expect(session?.sameSite).toBe('Lax');
  await page.goto('/db/shop/table/customers');
  await expect(page.getByTestId('rows-grid').locator('tbody tr')).toHaveCount(5);
});

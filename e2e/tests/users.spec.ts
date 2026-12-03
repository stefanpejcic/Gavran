// SPDX-License-Identifier: GPL-3.0-or-later

import { expect, test, type Page } from '@playwright/test';
import { login, SERVERS } from './helpers';

async function confirm(page: Page, sqlPart: string) {
  await expect(page.getByTestId('dialog-sql')).toContainText(sqlPart);
  await page.getByTestId('dialog-confirm').click();
}

test('an admin adds an account, grants and revokes privileges, locks and drops it', async ({ page }) => {
  const user = `gvt_e2e_${Date.now()}`;
  await login(page, 'carol');
  await page.goto('/server/users');
  await page.getByTestId('users-create').click();
  await page.getByTestId('account-user').fill(user);
  await page.getByTestId('account-password').fill('first-pass');
  await page.getByTestId('account-form-submit').click();
  await confirm(page, `CREATE USER '${user}'@'%' IDENTIFIED BY '********'`);
  const row = page.getByTestId('users-row').filter({ hasText: user });
  await expect(row).toHaveCount(1);

  await row.getByTestId('users-privileges').click();
  await page.getByTestId('grant-database').selectOption('shop');
  await page.getByTestId('grant-priv-SELECT').check();
  await page.getByTestId('grant-priv-INSERT').check();
  await page.getByTestId('privileges-submit').click();
  await confirm(page, `GRANT SELECT, INSERT ON \`shop\`.* TO '${user}'@'%'`);
  const line = page.getByTestId('grant-line').filter({ hasText: 'SELECT, INSERT' });
  await expect(line).toHaveCount(1);
  await line.getByTestId('grant-revoke').click();
  await confirm(page, 'REVOKE SELECT, INSERT ON `shop`.*');
  await expect(line).toHaveCount(0);
  await page.getByTestId('users-lock').click();
  await confirm(page, 'ACCOUNT LOCK');
  await expect(page.getByTestId('users-lock')).toHaveText('Unlock');
  await page.getByTestId('privileges').getByRole('button', { name: 'Cancel' }).click();
  await expect(row).toContainText('locked');
  await expect(row).toContainText('USAGE');

  await row.getByTestId('users-select').check();
  await page.getByTestId('users-drop-selected').click();
  await confirm(page, `DROP USER '${user}'@'%'`);
  await expect(row).toHaveCount(0);
});

test('an account without access to the system database is told why', async ({ page }) => {
  await login(page);
  await page.goto('/server/users');
  await expect(page.getByTestId('users-error')).toContainText('1142');
});

test('users change their own password and stay signed in', async ({ page, browser }) => {
  const user = `gvt_self_${Date.now()}`;
  const admin = await browser.newPage();
  await login(admin, 'carol');
  await admin.goto('/server/users');
  await admin.getByTestId('users-create').click();
  await admin.getByTestId('account-user').fill(user);
  await admin.getByTestId('account-password').fill('first-pass');
  await admin.getByTestId('account-form-submit').click();
  await admin.getByTestId('dialog-confirm').click();
  await expect(admin.getByTestId('users-row').filter({ hasText: user })).toHaveCount(1);
  try {
    await login(page, user, SERVERS[1], 'first-pass');
    await page.getByTestId('own-password-open').click();
    await page.getByTestId('own-password-new').fill('second-pass');
    await page.getByTestId('own-password-again').fill('second-pass!');
    await page.getByTestId('own-password-submit').click();
    await expect(page.getByTestId('own-password-error')).toBeVisible();
    await page.getByTestId('own-password-again').fill('second-pass');
    await page.getByTestId('own-password-submit').click();
    await page.getByTestId('dialog-confirm').click();
    await expect(page.getByTestId('own-password')).toBeHidden();
    await page.reload();
    await expect(page.getByTestId('session-user')).toContainText(user);
    await page.getByTestId('logout').click();
    await login(page, user, SERVERS[1], 'second-pass');
  } finally {
    await admin.getByTestId('users-row').filter({ hasText: user }).getByTestId('users-select').check();
    await admin.getByTestId('users-drop-selected').click();
    await admin.getByTestId('dialog-confirm').click();
  }
});

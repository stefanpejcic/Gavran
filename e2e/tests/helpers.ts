// SPDX-License-Identifier: GPL-3.0-or-later

import { createHmac, randomBytes } from 'node:crypto';
import { expect, type Page } from '@playwright/test';

export const PASSWORD = process.env.E2E_PASSWORD ?? 'user-e2e-only';
export const SSO_URL = process.env.GAVRAN_SSO_URL ?? 'http://localhost:8081';
const SSO_SECRET = process.env.GAVRAN_SSO_SECRET ?? 'e2e-only-sso-secret-at-least-32-characters';
export const SERVERS = ['MySQL 8.0', 'MySQL 8.4', 'MariaDB 10.11', 'MariaDB 11.4'];

export async function login(page: Page, user = 'alice', server = SERVERS[1], password = PASSWORD) {
  await page.goto('/');
  await page.getByTestId('login-server').selectOption(server);
  await page.getByTestId('login-user').fill(user);
  await page.getByTestId('login-password').fill(password);
  await page.getByTestId('login-submit').click();
  await expect(page.getByTestId('session-user')).toContainText(user);
}

// failOnDialog makes any alert, confirm or prompt fail the test, which is how a script injection would show itself.
export function failOnDialog(page: Page) {
  page.on('dialog', async (d) => {
    await d.dismiss();
    throw new Error(`unexpected browser dialog: ${d.message()}`);
  });
}

function b64url(s: string | Buffer): string {
  return Buffer.from(s).toString('base64url');
}

export function ssoLink(databases: string[], lang = '', theme = ''): string {
  const exp = Math.floor(Date.now() / 1000) + 60;
  const payload = ['e2e-panel-user', databases.join(','), exp, randomBytes(16).toString('hex'), lang, theme].join('|');
  const sig = createHmac('sha256', SSO_SECRET).update(payload).digest();
  return `${SSO_URL}/sso?token=${b64url(payload)}.${b64url(sig)}`;
}

// runSQL runs statements as the logged-in user through the API, for test setup.
export async function runSQL(page: Page, sql: string) {
  const s = await (await page.request.get('/api/session')).json();
  const res = await page.request.post('/api/query', {
    headers: { 'X-CSRF-Token': s.csrf },
    data: { sql, confirmed: true },
  });
  expect(res.status()).toBe(200);
  const body = await res.json();
  for (const r of body.results) if (r.error) throw new Error(r.error.message);
}

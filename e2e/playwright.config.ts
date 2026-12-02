// SPDX-License-Identifier: GPL-3.0-or-later

import { defineConfig, devices } from '@playwright/test';

export default defineConfig({
  testDir: './tests',
  fullyParallel: false,
  // tests create and drop databases on shared servers, so run them one at a time
  workers: 1,
  retries: process.env.CI ? 1 : 0,
  reporter: process.env.CI ? [['github'], ['html', { open: 'never' }]] : 'list',
  use: {
    baseURL: process.env.GAVRAN_URL ?? 'http://localhost:8080',
    trace: 'retain-on-failure',
  },
  projects: [
    { name: 'chromium', use: { ...devices['Desktop Chrome'] }, testIgnore: /https\.spec\.ts/ },
    {
      name: 'https',
      testMatch: /https\.spec\.ts/,
      use: { ...devices['Desktop Chrome'], baseURL: process.env.GAVRAN_TLS_URL ?? 'https://localhost:8443', ignoreHTTPSErrors: true },
    },
  ],
});

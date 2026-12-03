// SPDX-License-Identifier: GPL-3.0-or-later

import { expect, test, type Page } from '@playwright/test';
import { login, runSQL } from './helpers';

async function confirm(page: Page, sqlPart: string) {
  await expect(page.getByTestId('dialog-sql')).toContainText(sqlPart);
  await page.getByTestId('dialog-confirm').click();
}

test('partition a table by hash, check and truncate a partition, then remove partitioning', async ({ page }) => {
  const db = `alice_parts_${Date.now()}`;
  await login(page);
  await runSQL(page, `CREATE DATABASE ${db}; CREATE TABLE ${db}.t (id INT PRIMARY KEY, v INT); INSERT INTO ${db}.t VALUES (1,1),(2,2),(3,3),(4,4)`);
  try {
    await page.goto(`/db/${db}/table/t/structure`);
    const section = page.getByTestId('partitions');
    await expect(section).toContainText('not partitioned');

    await section.getByTestId('partition-method').selectOption('HASH');
    await section.getByTestId('partition-column-id').check();
    await section.getByTestId('partition-count').fill('3');
    await section.getByTestId('partition-submit').click();
    await confirm(page, `ALTER TABLE \`${db}\`.\`t\` PARTITION BY HASH (\`id\`) PARTITIONS 3`);
    await expect(section.getByTestId('partition-row')).toHaveCount(3);
    await expect(section).toContainText('HASH');

    await section.getByTestId('partition-pick-p0').check();
    await section.getByTestId('partition-op-check').click();
    await expect(section.getByTestId('partition-report')).toContainText('CHECK PARTITION `p0`');

    await section.getByTestId('partition-pick-p0').uncheck();
    await section.getByTestId('partition-pick-p1').check();
    await section.getByTestId('partition-op-truncate').click();
    await confirm(page, 'TRUNCATE PARTITION `p1`');

    await section.getByTestId('partition-remove').click();
    await confirm(page, 'REMOVE PARTITIONING');
    await expect(section).toContainText('not partitioned');

    // range and list need values typed by hand, so they open in the SQL editor
    await section.getByTestId('partition-range').click();
    await expect(page).toHaveURL(/\/sql\?db=/);
    await expect(page.getByTestId('sql-view').getByTestId('sql-editor')).toContainText('PARTITION BY RANGE (`id`)');
  } finally {
    await runSQL(page, `DROP DATABASE ${db}`);
  }
});

// SPDX-License-Identifier: GPL-3.0-or-later

import { quoteIdent } from './sql';

// Partitioning as the server reports it; an empty method means the table is not partitioned.
export interface PartitionInfo {
  method: string;
  expression: string;
  subMethod: string;
  subExpression: string;
  partitions: { name: string; description: string; rows: number; dataLength: number; indexLength: number; comment: string }[];
}

export const BY_COLUMNS = ['HASH', 'KEY', 'LINEAR HASH', 'LINEAR KEY'];
// operations that report a row per partition, and those that change data and need a confirm
export const REPORTING_OPS = ['analyze', 'check', 'optimize', 'repair'];
export const CHANGING_OPS = ['rebuild', 'truncate', 'drop'];

// partitionTemplate is an example RANGE or LIST statement for the SQL editor, where the values get typed by hand.
export function partitionTemplate(db: string, table: string, kind: 'RANGE' | 'LIST', column: string): string {
  const head = `ALTER TABLE ${quoteIdent(db)}.${quoteIdent(table)}\nPARTITION BY ${kind} (${quoteIdent(column)}) (\n`;
  const body =
    kind === 'RANGE'
      ? '  PARTITION p0 VALUES LESS THAN (1000),\n  PARTITION p1 VALUES LESS THAN (2000),\n  PARTITION p2 VALUES LESS THAN MAXVALUE'
      : '  PARTITION p0 VALUES IN (1, 2),\n  PARTITION p1 VALUES IN (3, 4)';
  return `${head}${body}\n);`;
}

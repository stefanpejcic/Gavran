// SPDX-License-Identifier: GPL-3.0-or-later

import { describe, expect, it } from 'vitest';
import { partitionTemplate } from './partition';

describe('partition templates', () => {
  it('writes a range and a list example to finish by hand', () => {
    expect(partitionTemplate('d', 't`x', 'RANGE', 'id')).toBe(
      'ALTER TABLE `d`.`t``x`\nPARTITION BY RANGE (`id`) (\n  PARTITION p0 VALUES LESS THAN (1000),\n  PARTITION p1 VALUES LESS THAN (2000),\n  PARTITION p2 VALUES LESS THAN MAXVALUE\n);',
    );
    expect(partitionTemplate('d', 't', 'LIST', 'region')).toBe('ALTER TABLE `d`.`t`\nPARTITION BY LIST (`region`) (\n  PARTITION p0 VALUES IN (1, 2),\n  PARTITION p1 VALUES IN (3, 4)\n);');
  });
});

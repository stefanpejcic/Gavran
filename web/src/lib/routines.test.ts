// SPDX-License-Identifier: GPL-3.0-or-later

import { describe, expect, it } from 'vitest';
import { callTemplate } from './routines';

describe('callTemplate', () => {
  it('calls a procedure and reads back what it returns', () => {
    expect(
      callTemplate('shop', {
        type: 'PROCEDURE',
        name: 'bump',
        params: [
          { mode: 'IN', name: 'a', type: 'int' },
          { mode: 'OUT', name: 'b c', type: 'varchar(20)' },
          { mode: 'INOUT', name: 'n', type: 'int' },
        ],
      }),
    ).toBe('SET @n = NULL; -- n int\nCALL `shop`.`bump`(NULL /* a int */, @b_c, @n);\nSELECT @b_c AS `b c`, @n AS `n`;');
  });

  it('selects a function', () => {
    expect(callTemplate('d', { type: 'FUNCTION', name: 'tw`ice', params: [{ mode: '', name: 'x', type: 'int' }] })).toBe(
      'SELECT `d`.`tw``ice`(NULL /* x int */) AS `tw``ice`;',
    );
    expect(callTemplate('d', { type: 'PROCEDURE', name: 'p', params: [] })).toBe('CALL `d`.`p`();');
  });
});

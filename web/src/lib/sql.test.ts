// SPDX-License-Identifier: GPL-3.0-or-later

import { describe, expect, it } from 'vitest';
import { dropDatabaseSQL, quoteIdent } from './sql';

describe('quoteIdent', () => {
  it('doubles backticks like the server does', () => {
    expect(quoteIdent('orders')).toBe('`orders`');
    expect(quoteIdent('back`tick')).toBe('`back``tick`');
    expect(quoteIdent('x`; DROP TABLE y--')).toBe('`x``; DROP TABLE y--`');
  });
  it('builds the drop statement', () => {
    expect(dropDatabaseSQL('a`b')).toBe('DROP DATABASE `a``b`');
  });
});

// SPDX-License-Identifier: GPL-3.0-or-later

import { describe, expect, it } from 'vitest';
import { deleteRowSQL, dropDatabaseSQL, quoteIdent } from './sql';

describe('quoteIdent', () => {
  it('doubles backticks like the server does', () => {
    expect(quoteIdent('orders')).toBe('`orders`');
    expect(quoteIdent('back`tick')).toBe('`back``tick`');
    expect(quoteIdent('x`; DROP TABLE y--')).toBe('`x``; DROP TABLE y--`');
  });
  it('builds the drop statement', () => {
    expect(dropDatabaseSQL('a`b')).toBe('DROP DATABASE `a``b`');
    expect(dropDatabaseSQL('a"b', { major: 17 })).toBe('DROP DATABASE "a""b" WITH (FORCE)');
    expect(dropDatabaseSQL('x', { major: 12 })).toBe('DROP DATABASE "x"');
  });
});

describe('delete statements shown before they run', () => {
  it('match the server in both dialects', () => {
    const key = [{ column: 'id', value: '1' }, { column: 'na`me"', value: "it's \\ x" }];
    expect(deleteRowSQL({ db: 'shop', table: 't' }, key)).toBe("DELETE FROM `shop`.`t` WHERE `id` = '1' AND `na``me\"` = 'it\\'s \\\\ x' LIMIT 1");
    expect(deleteRowSQL({ db: 'shop', table: 't', schema: 'public', postgres: true }, key)).toBe(
      `DELETE FROM "public"."t" WHERE "id" = '1' AND "na\`me""" = 'it''s \\ x'`,
    );
    expect(deleteRowSQL({ db: 'd', table: 't', postgres: true }, [{ column: 'b', value: { hex: '00ff', size: 2 } }, { column: 'n', value: null }])).toBe(
      `DELETE FROM "public"."t" WHERE "b" = '\\x00ff'::bytea AND "n" = NULL`,
    );
  });
});

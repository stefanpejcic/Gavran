// SPDX-License-Identifier: GPL-3.0-or-later

import { describe, expect, it } from 'vitest';
import { parseRoute, routePath } from './route';

describe('routes', () => {
  it('round-trips odd names', () => {
    for (const r of [{}, { db: 'shop' }, { db: 'shop', table: 'orders' }, { db: 'a/b c', table: "<script>'x'</script>" }, { db: '100%', table: 'ћирилица' }]) {
      expect(parseRoute(routePath(r))).toEqual(r);
    }
  });
  it('ignores unknown or broken paths', () => {
    expect(parseRoute('/')).toEqual({});
    expect(parseRoute('/settings')).toEqual({});
    expect(parseRoute('/db/%E0%A4%A')).toEqual({});
    expect(parseRoute('/db/shop/table/%ZZ')).toEqual({ db: 'shop' });
  });
});

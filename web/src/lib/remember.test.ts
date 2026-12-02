// SPDX-License-Identifier: GPL-3.0-or-later

import { describe, expect, it } from 'vitest';
import { loadRemembered, saveRemembered } from './remember';

function memory() {
  const m = new Map<string, string>();
  return { getItem: (k: string) => m.get(k) ?? null, setItem: (k: string, v: string) => void m.set(k, v), m };
}

describe('remembered login', () => {
  it('round-trips without the password', () => {
    const s = memory();
    saveRemembered({ server: 'Main', user: 'alice', password: 'secret' } as never, s);
    expect(s.m.get('gavran.login')).not.toContain('secret');
    expect(loadRemembered(s)).toEqual({ server: 'Main', user: 'alice' });
  });
  it('ignores junk', () => {
    const s = memory();
    s.setItem('gavran.login', '{bad');
    expect(loadRemembered(s)).toEqual({});
    s.setItem('gavran.login', '{"user": 5, "port": "x"}');
    expect(loadRemembered(s)).toEqual({});
  });
});

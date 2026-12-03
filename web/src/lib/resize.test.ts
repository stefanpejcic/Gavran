// SPDX-License-Identifier: GPL-3.0-or-later

import { beforeEach, describe, expect, it } from 'vitest';
import { clampSidebar, loadSidebar, saveSidebar } from './resize';

// tests run in Node, which has no localStorage
const store = new Map<string, string>();
globalThis.localStorage = {
  getItem: (k: string) => store.get(k) ?? null,
  setItem: (k: string, v: string) => void store.set(k, v),
  removeItem: (k: string) => void store.delete(k),
  clear: () => store.clear(),
  key: () => null,
  length: 0,
} as Storage;

describe('sidebar width', () => {
  beforeEach(() => localStorage.clear());

  it('stays within limits', () => {
    expect(clampSidebar(10)).toBe(180);
    expect(clampSidebar(300.4)).toBe(300);
    expect(clampSidebar(5000)).toBe(560);
  });

  it('is remembered and forgotten', () => {
    expect(loadSidebar()).toBeNull();
    saveSidebar(320);
    expect(loadSidebar()).toBe(320);
    localStorage.setItem('gavran.sidebar', '9999');
    expect(loadSidebar()).toBe(560);
    localStorage.setItem('gavran.sidebar', 'junk');
    expect(loadSidebar()).toBeNull();
    saveSidebar(null);
    expect(loadSidebar()).toBeNull();
  });
});

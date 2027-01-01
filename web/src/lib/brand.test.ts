// SPDX-License-Identifier: GPL-3.0-or-later
import { describe, expect, it } from 'vitest';
import { contrast, readable, textOn } from './brand.svelte';

describe('textOn', () => {
  it('uses white on dark accents and black on light ones', () => {
    expect(textOn('#2563eb')).toBe('#ffffff');
    expect(textOn('#000000')).toBe('#ffffff');
    expect(textOn('#ffcc00')).toBe('#0d0d0d');
    expect(textOn('#ffffff')).toBe('#0d0d0d');
  });
});

describe('readable', () => {
  it('keeps a colour that already stands out', () => {
    expect(readable('#2563eb', '#f7f7f5', 4.5)).toBe('#2563eb');
    expect(readable('#2563eb', '#161616', 3)).toBe('#2563eb');
  });
  it('moves any other colour until it does, on light and dark', () => {
    for (const bg of ['#f7f7f5', '#161616'])
      for (const c of ['#000000', '#14213d', '#ffcc00', '#ffffff', '#808080']) expect(contrast(readable(c, bg, 4.5), bg)).toBeGreaterThanOrEqual(4.5);
  });
});

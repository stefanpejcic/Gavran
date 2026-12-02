// SPDX-License-Identifier: GPL-3.0-or-later

import { describe, expect, it } from 'vitest';
import { readCookie, parseTheme } from './prefs';

describe('readCookie', () => {
  it('finds a value among others', () => {
    expect(readCookie('a=1; gavran_theme=dark; b=2', 'gavran_theme')).toBe('dark');
  });
  it('decodes values', () => {
    expect(readCookie('gavran_lang=sr-Latn', 'gavran_lang')).toBe('sr-Latn');
  });
  it('returns undefined when missing or prefix only', () => {
    expect(readCookie('xgavran_theme=dark', 'gavran_theme')).toBeUndefined();
    expect(readCookie('', 'gavran_theme')).toBeUndefined();
  });
});

describe('parseTheme', () => {
  it('accepts known values', () => {
    expect(parseTheme('dark')).toBe('dark');
    expect(parseTheme('light')).toBe('light');
  });
  it('defaults to system', () => {
    expect(parseTheme('blue')).toBe('system');
    expect(parseTheme(undefined)).toBe('system');
  });
});

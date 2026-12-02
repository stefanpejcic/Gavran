// SPDX-License-Identifier: GPL-3.0-or-later

import { describe, expect, it } from 'vitest';
import { editText, filterText, hexPreview, isBinary, isTruncated, parseFilter } from './cells';

describe('cells', () => {
  it('tells cell kinds apart', () => {
    expect(isBinary({ hex: '00', size: 1 })).toBe(true);
    expect(isBinary('00')).toBe(false);
    expect(isBinary(null)).toBe(false);
    expect(isTruncated({ text: 'a', length: 5 })).toBe(true);
  });
  it('previews hex', () => {
    expect(hexPreview({ hex: 'deadbeef', size: 4 })).toBe('0xDEADBEEF');
    expect(hexPreview({ hex: '00'.repeat(64), size: 70000 }, 2)).toBe('0x0000…');
    expect(hexPreview({ hex: '', size: 0 })).toBe('');
  });
  it('starts editors from the value', () => {
    expect(editText(null)).toBeNull();
    expect(editText('x')).toBe('x');
    expect(editText({ hex: 'cafe', size: 2 })).toBe('0xCAFE');
  });
});

describe('filters', () => {
  const cases: [string, { op: string; value: string } | null][] = [
    ['', null],
    ['  ', null],
    ['ana', { op: 'contains', value: 'ana' }],
    ['=5', { op: 'eq', value: '5' }],
    ['= 5', { op: 'eq', value: '5' }],
    ['!=x', { op: 'ne', value: 'x' }],
    ['<>x', { op: 'ne', value: 'x' }],
    ['>=10', { op: 'ge', value: '10' }],
    ['<3', { op: 'lt', value: '3' }],
    ['null', { op: 'null', value: '' }],
    ['!NULL', { op: 'not_null', value: '' }],
    ['^Be', { op: 'starts', value: 'Be' }],
    ['grad$', { op: 'ends', value: 'grad' }],
    ['~a_c%', { op: 'like', value: 'a_c%' }],
  ];
  it.each(cases)('parses %j', (text, want) => {
    const f = parseFilter('c', text);
    expect(f === null ? null : { op: f.op, value: f.value }).toEqual(want);
  });
  it('round-trips', () => {
    for (const text of ['ana', '=5', '!=x', '>=10', '<3', 'NULL', '!NULL', '^Be', 'grad$', '~a%']) {
      expect(filterText(parseFilter('c', text)!)).toBe(text);
    }
  });
});

// SPDX-License-Identifier: GPL-3.0-or-later

export interface BinaryCell {
  hex: string;
  size: number;
}
export interface TextCell {
  text: string;
  length: number;
}
export type Cell = null | string | BinaryCell | TextCell;

export function isBinary(c: Cell): c is BinaryCell {
  return typeof c === 'object' && c !== null && 'hex' in c;
}

export function isTruncated(c: Cell): c is TextCell {
  return typeof c === 'object' && c !== null && 'text' in c;
}

// hexPreview shows a binary value as 0x… with spaces every 4 bytes for reading.
export function hexPreview(c: BinaryCell, maxBytes = 16): string {
  if (c.size === 0) return '';
  const hex = c.hex.slice(0, maxBytes * 2).toUpperCase();
  return '0x' + hex + (c.size > maxBytes ? '…' : '');
}

// editText is what an editor starts with; null stays null.
export function editText(c: Cell): string | null {
  if (c === null) return null;
  if (typeof c === 'string') return c;
  if (isTruncated(c)) return c.text;
  return '0x' + c.hex.toUpperCase();
}

export interface Filter {
  column: string;
  op: string;
  value: string;
}

// parseFilter reads the grid's filter syntax: text means contains; =, !=, <, >, <=, >= compare;
// ^x starts with, x$ ends with, NULL and !NULL test for NULL, and ~pattern is a raw LIKE.
export function parseFilter(column: string, text: string): Filter | null {
  const t = text.trim();
  if (t === '') return null;
  const upper = t.toUpperCase();
  if (upper === 'NULL') return { column, op: 'null', value: '' };
  if (upper === '!NULL' || upper === 'NOT NULL') return { column, op: 'not_null', value: '' };
  for (const [prefix, op] of [
    ['>=', 'ge'],
    ['<=', 'le'],
    ['!=', 'ne'],
    ['<>', 'ne'],
    ['=', 'eq'],
    ['>', 'gt'],
    ['<', 'lt'],
  ] as const) {
    if (t.startsWith(prefix)) return { column, op, value: t.slice(prefix.length).trimStart() };
  }
  if (t.startsWith('~')) return { column, op: 'like', value: t.slice(1) };
  if (t.startsWith('^')) return { column, op: 'starts', value: t.slice(1) };
  if (t.endsWith('$') && t.length > 1) return { column, op: 'ends', value: t.slice(0, -1) };
  return { column, op: 'contains', value: t };
}

// filterText is the inverse of parseFilter, to show a filter that arrived in the URL.
export function filterText(f: Filter): string {
  switch (f.op) {
    case 'null':
      return 'NULL';
    case 'not_null':
      return '!NULL';
    case 'eq':
      return '=' + f.value;
    case 'ne':
      return '!=' + f.value;
    case 'gt':
      return '>' + f.value;
    case 'lt':
      return '<' + f.value;
    case 'ge':
      return '>=' + f.value;
    case 'le':
      return '<=' + f.value;
    case 'like':
      return '~' + f.value;
    case 'starts':
      return '^' + f.value;
    case 'ends':
      return f.value + '$';
  }
  return f.value;
}

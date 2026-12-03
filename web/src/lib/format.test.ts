// SPDX-License-Identifier: GPL-3.0-or-later

import { describe, expect, it } from 'vitest';
import { formatBytes, formatCount, formatUptime } from './format';

describe('formatBytes', () => {
  it('steps by 1024', () => {
    expect(formatBytes(0, 'en')).toBe('0 byte');
    expect(formatBytes(1536, 'en')).toBe('1.5 kB');
    expect(formatBytes(16 * 1024 * 1024, 'en')).toBe('16 MB');
    expect(formatBytes(150 * 1024 ** 3, 'en')).toBe('150 GB');
  });
  it('follows the locale', () => {
    expect(formatBytes(1536, 'sr-Latn')).toContain('1,5');
  });
});

describe('formatCount', () => {
  it('groups digits', () => {
    expect(formatCount(1234567, 'en')).toBe('1,234,567');
  });
});

describe('formatUptime', () => {
  it('shows the two largest units', () => {
    expect(formatUptime(3 * 86400 + 4 * 3600 + 59, 'en')).toBe('3 days 4 hours');
    expect(formatUptime(3600 + 120 + 5, 'en')).toBe('1 hour 2 minutes');
    expect(formatUptime(86400 + 30, 'en')).toBe('1 day');
    expect(formatUptime(0, 'en')).toBe('0 seconds');
  });
});

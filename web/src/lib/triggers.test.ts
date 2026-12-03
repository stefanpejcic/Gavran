// SPDX-License-Identifier: GPL-3.0-or-later

import { describe, expect, it } from 'vitest';
import { fromLocalInput, toLocalInput } from './triggers';

describe('event times', () => {
  it('round-trips between the server and a datetime-local input', () => {
    expect(toLocalInput('2030-01-02 03:04:05')).toBe('2030-01-02T03:04');
    expect(toLocalInput('')).toBe('');
    expect(fromLocalInput('2030-01-02T03:04')).toBe('2030-01-02 03:04:00');
    expect(fromLocalInput('2030-01-02T03:04:05.000')).toBe('2030-01-02 03:04:05');
    expect(fromLocalInput('')).toBe('');
  });
});

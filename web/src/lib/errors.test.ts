// SPDX-License-Identifier: GPL-3.0-or-later

import { describe, expect, it } from 'vitest';
import { ApiError } from './api';
import { errorMessage } from './errors';
import { createTranslator } from './i18n';

const t = createTranslator('en', {
  en: {
    'errors.auth.invalid_credentials': 'Wrong user name or password.',
    'errors.db.error': 'MySQL error {number}: {message}',
    'errors.unknown': 'Something went wrong.',
  },
});

describe('errorMessage', () => {
  it('translates known codes', () => {
    expect(errorMessage(t, new ApiError('auth.invalid_credentials', 401))).toBe('Wrong user name or password.');
  });
  it('shows MySQL errors verbatim, number without grouping', () => {
    expect(errorMessage(t, new ApiError('db.error', 502, 1040, 'Too many connections'))).toBe(
      'MySQL error 1040: Too many connections',
    );
  });
  it('falls back for unknown codes and other errors', () => {
    expect(errorMessage(t, new ApiError('nope', 500))).toBe('Something went wrong.');
    expect(errorMessage(t, new Error('x'))).toBe('Something went wrong.');
  });
});

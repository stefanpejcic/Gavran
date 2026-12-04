// SPDX-License-Identifier: GPL-3.0-or-later

import { ApiError } from './api';
import type { Translate } from './i18n';

// errorMessage turns any thrown value into text; server errors show their number or SQLSTATE and message as the server sent them.
export function errorMessage(t: Translate, e: unknown): string {
  if (e instanceof ApiError) {
    if (e.code === 'db.error' && e.number !== undefined) {
      return t('errors.db.error', { number: String(e.number), message: e.serverMessage ?? '' });
    }
    // PostgreSQL names its errors with a SQLSTATE instead of a number
    if (e.code === 'db.error' && typeof e.data?.sqlstate === 'string') {
      return t('errors.db.error_pg', { code: e.data.sqlstate, message: e.serverMessage ?? '' });
    }
    const key = `errors.${e.code}`;
    const msg = t(key);
    if (msg !== key) return msg;
  }
  return t('errors.unknown');
}

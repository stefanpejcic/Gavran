// SPDX-License-Identifier: GPL-3.0-or-later

import { api } from './api';

// loadSchemas lists the schemas of a PostgreSQL database the user may use; known adds ones already seen, such as the current one.
export async function loadSchemas(db: string, known: string[] = []): Promise<string[]> {
  let list: string[] = [];
  try {
    list = await api<string[]>('GET', `/api/databases/${encodeURIComponent(db)}/schemas`);
  } catch {
    // the forms still offer the schemas they already know
  }
  return [...new Set([...list, ...known, 'public'])].sort();
}

// SPDX-License-Identifier: GPL-3.0-or-later

// The display column picked for a foreign key lives in this browser only.
const KEY = 'gavran.fk.display';

function all(): Record<string, string> {
  try {
    const v = JSON.parse(localStorage.getItem(KEY) ?? '{}');
    return v && typeof v === 'object' && !Array.isArray(v) ? v : {};
  } catch {
    return {};
  }
}

const id = (db: string, table: string, column: string) => JSON.stringify([db, table, column]);

export function loadDisplay(db: string, table: string, column: string): string {
  const v = all()[id(db, table, column)];
  return typeof v === 'string' ? v : '';
}

export function saveDisplay(db: string, table: string, column: string, display: string) {
  const v = all();
  if (display) v[id(db, table, column)] = display;
  else delete v[id(db, table, column)];
  try {
    localStorage.setItem(KEY, JSON.stringify(v));
  } catch {
    // storage blocked: the choice lasts for this page only
  }
}

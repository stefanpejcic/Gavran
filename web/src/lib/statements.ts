// SPDX-License-Identifier: GPL-3.0-or-later

export interface Range {
  from: number;
  to: number;
}

// statementRanges finds statements split by ; outside quotes and comments. It is only for picking
// the statement under the cursor; the server splits again with DELIMITER support before running.
export function statementRanges(sql: string): Range[] {
  const out: Range[] = [];
  let start = 0;
  let quote = '';
  for (let i = 0; i < sql.length; i++) {
    const c = sql[i];
    if (quote) {
      if (c === '\\' && quote !== '`') i++;
      else if (c === quote) {
        if (sql[i + 1] === quote) i++;
        else quote = '';
      }
      continue;
    }
    if (c === "'" || c === '"' || c === '`') quote = c;
    else if (c === '#' || (c === '-' && sql[i + 1] === '-' && /\s/.test(sql[i + 2] ?? ''))) {
      const nl = sql.indexOf('\n', i);
      i = nl < 0 ? sql.length : nl;
    } else if (c === '/' && sql[i + 1] === '*') {
      const end = sql.indexOf('*/', i + 2);
      i = end < 0 ? sql.length : end + 1;
    } else if (c === ';') {
      push(out, sql, start, i);
      start = i + 1;
    }
  }
  push(out, sql, start, sql.length);
  return out;
}

function push(out: Range[], sql: string, from: number, to: number) {
  while (from < to && /\s/.test(sql[from])) from++;
  while (to > from && /\s/.test(sql[to - 1])) to--;
  if (to > from) out.push({ from, to });
}

// statementAt returns the statement the cursor is in or just after.
export function statementAt(sql: string, pos: number): Range | null {
  const ranges = statementRanges(sql);
  let best: Range | null = null;
  for (const r of ranges) {
    if (r.from <= pos) best = r;
    if (pos <= r.to) break;
  }
  return best ?? ranges[0] ?? null;
}

// explainable statements; EXPLAIN on anything else is an error from the server anyway
export function canExplain(stmt: string): boolean {
  return /^\s*(\(|select|with|insert|update|delete|replace|table)\b/i.test(stmt.replace(/^\s*(\/\*.*?\*\/|--[^\n]*\n|#[^\n]*\n)\s*/s, ''));
}

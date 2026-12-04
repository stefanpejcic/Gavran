// SPDX-License-Identifier: GPL-3.0-or-later

// quoteIdent matches the server's dialect.QuoteIdent, so confirm dialogs show the exact statement that will run.
export function quoteIdent(name: string): string {
  return '`' + name.replaceAll('`', '``') + '`';
}

// dropDatabaseSQL is what dropping a database runs; PostgreSQL 13 and later first end other sessions in it.
export function dropDatabaseSQL(name: string, pg?: { major: number }): string {
  if (pg) return `DROP DATABASE ${quoteIdentPG(name)}${pg.major >= 13 ? ' WITH (FORCE)' : ''}`;
  return `DROP DATABASE ${quoteIdent(name)}`;
}

export function quoteIdentPG(name: string): string {
  return '"' + name.replaceAll('"', '""') + '"';
}

type KeyValue = { column: string; value: string | null | { hex: string; size: number } | { text: string; length: number } };

// deleteRowSQL is the statement the server runs to delete one row by its key, shown before it runs.
export function deleteRowSQL(t: { db: string; table: string; schema?: string; postgres?: boolean }, key: KeyValue[]): string {
  const q = t.postgres ? quoteIdentPG : quoteIdent;
  const literal = (v: KeyValue['value']): string => {
    if (v === null) return 'NULL';
    if (typeof v === 'object' && 'hex' in v) return t.postgres ? `'\\x${v.hex}'::bytea` : '0x' + v.hex.toUpperCase();
    const s = typeof v === 'object' ? v.text : v;
    return t.postgres ? "'" + s.replaceAll("'", "''") + "'" : "'" + s.replace(/[\\']/g, (m) => '\\' + m) + "'";
  };
  const from = t.postgres ? `${q(t.schema ?? 'public')}.${q(t.table)}` : `${q(t.db)}.${q(t.table)}`;
  const where = key.map((k) => `${q(k.column)} = ${literal(k.value)}`).join(' AND ');
  return `DELETE FROM ${from} WHERE ${where}${t.postgres ? '' : ' LIMIT 1'}`;
}

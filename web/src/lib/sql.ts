// SPDX-License-Identifier: GPL-3.0-or-later

// quoteIdent matches the server's dialect.QuoteIdent, so confirm dialogs show the exact statement that will run.
export function quoteIdent(name: string): string {
  return '`' + name.replaceAll('`', '``') + '`';
}

export function dropDatabaseSQL(name: string): string {
  return `DROP DATABASE ${quoteIdent(name)}`;
}

// SPDX-License-Identifier: GPL-3.0-or-later

export interface AccountInfo {
  user: string;
  host: string;
  locked: boolean;
  expired: boolean;
  plugin: string;
  role: boolean;
  password: boolean;
  global: string;
  grant: boolean;
}

// PrivilegeHolder is an account whose privileges reach a database or table, and the level they were granted at.
export interface PrivilegeHolder {
  user: string;
  host: string;
  level: 'global' | 'database' | 'table' | 'column';
  on: string;
  privileges: string;
  grant: boolean;
}

export interface GrantLine {
  text: string;
  privileges: string;
  on: string;
  roles: boolean;
  grantOption: boolean;
  revocable: boolean;
}

export interface GrantsInfo {
  grants: GrantLine[];
  // PostgreSQL adds schemas, and its global level holds role attributes
  privileges: { global: string[]; database: string[]; table: string[]; schema?: string[] };
}

// the privileges a column can carry on its own
export const COLUMN_PRIVILEGES = ['SELECT', 'INSERT', 'UPDATE', 'REFERENCES'];

// accountLabel shows an account the way the server writes it; a MariaDB role has no host
export function accountLabel(a: Pick<AccountInfo, 'user' | 'host'>): string {
  return a.host === '' ? a.user : `${a.user}@${a.host}`;
}

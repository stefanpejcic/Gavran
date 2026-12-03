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
  privileges: { global: string[]; database: string[]; table: string[] };
}

// the privileges a column can carry on its own
export const COLUMN_PRIVILEGES = ['SELECT', 'INSERT', 'UPDATE', 'REFERENCES'];

// accountLabel shows an account the way the server writes it; a MariaDB role has no host
export function accountLabel(a: Pick<AccountInfo, 'user' | 'host'>): string {
  return a.host === '' ? a.user : `${a.user}@${a.host}`;
}

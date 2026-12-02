// SPDX-License-Identifier: GPL-3.0-or-later

// The login form remembers where and as whom, never the password.
export interface Remembered {
  server?: string;
  host?: string;
  port?: number;
  user?: string;
}

const KEY = 'gavran.login';

export function loadRemembered(storage: Pick<Storage, 'getItem'> = localStorage): Remembered {
  try {
    const v = JSON.parse(storage.getItem(KEY) ?? '{}');
    if (!v || typeof v !== 'object') return {};
    const out: Remembered = {};
    if (typeof v.server === 'string') out.server = v.server;
    if (typeof v.host === 'string') out.host = v.host;
    if (typeof v.port === 'number') out.port = v.port;
    if (typeof v.user === 'string') out.user = v.user;
    return out;
  } catch {
    return {};
  }
}

export function saveRemembered(r: Remembered, storage: Pick<Storage, 'setItem'> = localStorage): void {
  const { server, host, port, user } = r;
  storage.setItem(KEY, JSON.stringify({ server, host, port, user }));
}

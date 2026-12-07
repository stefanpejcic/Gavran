// SPDX-License-Identifier: GPL-3.0-or-later

import { api, ApiError, setCSRF, setUnauthorizedHandler } from './api';
import { withBase } from './route';

export interface ServerConfig {
  mode: 'fixed' | 'list' | 'any' | 'socket';
  servers: string[];
  sso: boolean;
}

export interface SessionInfo {
  user: string;
  server: string;
  csrf: string;
  temp?: boolean;
  // a panel hands the login over on every request; leaving goes back to exit
  embedded?: boolean;
  exit?: string;
}

export interface LoginForm {
  server?: string;
  host?: string;
  port?: number;
  user: string;
  password: string;
}

type Status = 'loading' | 'anonymous' | 'authenticated';

const state = $state<{ status: Status; info: SessionInfo | null; config: ServerConfig | null }>({
  status: 'loading',
  info: null,
  config: null,
});

function adopt(info: SessionInfo) {
  setCSRF(info.csrf);
  state.info = info;
  state.status = 'authenticated';
}

function forget() {
  setCSRF('');
  state.info = null;
  state.status = 'anonymous';
}

setUnauthorizedHandler(() => forget());

export const session = {
  get status() {
    return state.status;
  },
  get info() {
    return state.info;
  },
  get config() {
    return state.config;
  },
  async load() {
    const [cfg, info] = await Promise.allSettled([
      api<ServerConfig>('GET', '/api/config'),
      api<SessionInfo>('GET', '/api/session'),
    ]);
    if (cfg.status === 'fulfilled') state.config = cfg.value;
    if (info.status === 'fulfilled') {
      adopt(info.value);
      return;
    }
    if (!(info.reason instanceof ApiError) || info.reason.status !== 401) console.error(info.reason);
    forget();
  },
  async login(form: LoginForm) {
    adopt(await api<SessionInfo>('POST', '/api/login', form));
  },
  async logout() {
    await api('POST', '/api/logout').catch(() => undefined);
    if (state.info?.embedded) {
      if (state.info.exit) location.assign(state.info.exit);
      return;
    }
    forget();
    history.replaceState(null, '', withBase('/'));
  },
  expire() {
    forget();
  },
};

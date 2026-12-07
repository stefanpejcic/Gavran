// SPDX-License-Identifier: GPL-3.0-or-later

import { apiURL } from './route';

export class ApiError extends Error {
  constructor(
    readonly code: string,
    readonly status: number,
    // MySQL errors pass through with their number and server text
    readonly number?: number,
    readonly serverMessage?: string,
    // the whole error body, for errors that carry more, such as the statements to confirm
    readonly data?: Record<string, unknown>,
  ) {
    super(code);
  }
}

let csrf = '';
let onUnauthorized: () => void = () => {};

// setUnauthorizedHandler is called when the server says the session is gone, so the app can show the login.
export function setUnauthorizedHandler(fn: () => void): void {
  onUnauthorized = fn;
}

// setCSRF stores the session token sent with every change.
export function setCSRF(token: string): void {
  csrf = token;
}

// csrfToken is for requests that cannot go through api(), such as file uploads.
export function csrfToken(): string {
  return csrf;
}

export async function api<T = unknown>(method: string, path: string, body?: unknown): Promise<T> {
  const init: RequestInit & { headers: Record<string, string> } = {
    method,
    credentials: 'same-origin',
    headers: { Accept: 'application/json' },
  };
  if (method !== 'GET' && csrf) init.headers['X-CSRF-Token'] = csrf;
  if (body !== undefined) {
    init.headers['Content-Type'] = 'application/json';
    init.body = JSON.stringify(body);
  }
  let res: Response;
  try {
    res = await fetch(apiURL(path), init);
  } catch {
    throw new ApiError('network', 0);
  }
  if (res.status === 204) return undefined as T;
  const data = await res.json().catch(() => undefined);
  if (!res.ok) {
    const code = data && typeof data.error === 'string' ? data.error : 'server.error';
    if (res.status === 401 && code === 'auth.required') onUnauthorized();
    throw new ApiError(code, res.status, data?.number, data?.message, data);
  }
  return data as T;
}

// SPDX-License-Identifier: GPL-3.0-or-later

import { afterEach, describe, expect, it, vi } from 'vitest';
import { api, ApiError, setCSRF } from './api';

function mockFetch(status: number, body?: unknown) {
  const fn = vi.fn(async () => new Response(body === undefined ? null : JSON.stringify(body), { status }));
  vi.stubGlobal('fetch', fn);
  return fn;
}

async function failure(p: Promise<unknown>): Promise<ApiError> {
  try {
    await p;
  } catch (e) {
    return e as ApiError;
  }
  throw new Error('expected a failure');
}

afterEach(() => {
  vi.unstubAllGlobals();
  setCSRF('');
});

describe('api', () => {
  it('sends JSON and the CSRF token on changes only', async () => {
    const fn = mockFetch(200, { ok: true });
    setCSRF('tok');
    await api('POST', '/api/x', { a: 1 });
    await api('GET', '/api/y');
    const [, post] = fn.mock.calls[0] as unknown as [string, RequestInit];
    const [, get] = fn.mock.calls[1] as unknown as [string, RequestInit];
    expect((post.headers as Record<string, string>)['X-CSRF-Token']).toBe('tok');
    expect((post.headers as Record<string, string>)['Content-Type']).toBe('application/json');
    expect(post.body).toBe('{"a":1}');
    expect((get.headers as Record<string, string>)['X-CSRF-Token']).toBeUndefined();
  });

  it('keeps MySQL error details', async () => {
    mockFetch(502, { error: 'db.error', number: 1040, message: 'Too many connections' });
    const err = await failure(api('POST', '/api/login'));
    expect(err).toBeInstanceOf(ApiError);
    expect(err.code).toBe('db.error');
    expect(err.number).toBe(1040);
    expect(err.serverMessage).toBe('Too many connections');
  });

  it('maps a network failure and a non-JSON error', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => Promise.reject(new TypeError('offline'))));
    expect((await failure(api('GET', '/x'))).code).toBe('network');
    mockFetch(500);
    expect((await failure(api('GET', '/x'))).code).toBe('server.error');
  });

  it('returns nothing for 204', async () => {
    mockFetch(204);
    expect(await api('POST', '/api/logout')).toBeUndefined();
  });
});

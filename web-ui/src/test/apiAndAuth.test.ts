import { afterEach, describe, expect, it, vi } from 'vitest';
import {
  api,
  ApiError,
  clearSession,
  getStoredToken,
  onUnauthorized,
} from '../lib/api';

describe('API client and authentication handling', () => {
  afterEach(() => {
    clearSession();
    vi.restoreAllMocks();
  });

  it('stores token on login and attaches Bearer header on subsequent calls', async () => {
    const fetchMock = vi
      .fn()
      .mockResolvedValueOnce({
        ok: true,
        status: 200,
        json: async () => ({
          token: 'tok.sig',
          expires_at: 9999999999,
          user: {
            id: 1,
            company_id: 1,
            username: 'admin',
            full_name: 'Admin',
            role: 'admin',
            is_active: true,
            created_at: '',
            updated_at: '',
          },
        }),
      })
      .mockResolvedValueOnce({
        ok: true,
        status: 200,
        json: async () => ({ id: 1, name: 'Test Co' }),
      });

    vi.stubGlobal('fetch', fetchMock);

    await api.login({ username: 'admin', password: 'secret' });
    expect(getStoredToken()).toBe('tok.sig');

    await api.getCompany();
    const secondCallInit = fetchMock.mock.calls[1][1] as RequestInit;
    const headers = secondCallInit.headers as Headers;
    expect(headers.get('Authorization')).toBe('Bearer tok.sig');
  });

  it('clears session and notifies listeners on 401 Unauthorized', async () => {
    sessionStorage.setItem('goledgerly_auth_token', 'expired.tok');
    const listener = vi.fn();
    const unsub = onUnauthorized(listener);

    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue({
        ok: false,
        status: 401,
        json: async () => ({ error: { code: 'unauthorized', message: 'token expired' } }),
      }),
    );

    await expect(api.getCompany()).rejects.toBeInstanceOf(ApiError);
    expect(getStoredToken()).toBeNull();
    expect(listener).toHaveBeenCalledTimes(1);
    unsub();
  });

  it('maps network failures to ApiError with isNetworkError=true', async () => {
    vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new TypeError('Failed to fetch')));
    try {
      await api.health();
      expect.fail('expected error');
    } catch (err) {
      expect(err).toBeInstanceOf(ApiError);
      expect((err as ApiError).isNetworkError).toBe(true);
    }
  });
});

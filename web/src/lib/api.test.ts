import { afterEach, describe, expect, it, vi } from 'vitest';
import { ApiError, api, fileURL } from './api';

type Call = { url: string; init: RequestInit };

function stubFetch(...responses: Response[]): Call[] {
  const calls: Call[] = [];
  vi.stubGlobal(
    'fetch',
    vi.fn(async (url: string, init: RequestInit) => {
      calls.push({ url, init });
      const r = responses.shift();
      if (!r) throw new Error('unexpected fetch ' + url);
      return r;
    }),
  );
  return calls;
}

const json = (status: number, body: unknown) =>
  new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });

afterEach(() => vi.unstubAllGlobals());

describe('fileURL', () => {
  it('escapes each segment and adds the query', () => {
    expect(fileURL('/a b/c?.md')).toBe('/files/a%20b/c%3F.md');
    expect(fileURL('/x', { if: 'abc' })).toBe('/files/x?if=abc');
    expect(fileURL('/x', { new: '' })).toBe('/files/x?new=');
  });
});

describe('api', () => {
  it('sends the browser header and cookie, never caches', async () => {
    const calls = stubFetch(json(200, { key: 'k', name: 'admin', roles: ['admin'], via: 'browser' }));
    const me = await api.whoami();
    expect(me.name).toBe('admin');
    const [c] = calls;
    expect(c?.url).toBe('/api/whoami');
    expect(c?.init.credentials).toBe('same-origin');
    expect(c?.init.cache).toBe('no-store');
    expect((c?.init.headers as Record<string, string>)['X-Site-Browser']).toBe('1');
  });

  it('throws the server error message', async () => {
    stubFetch(json(412, { error: 'changed since you listed it' }));
    await expect(api.files.remove('/a', 'abc')).rejects.toEqual(
      expect.objectContaining({ name: 'ApiError', status: 412, message: 'changed since you listed it' }),
    );
  });

  it('falls back to the status when the error is not JSON', async () => {
    stubFetch(new Response('nope', { status: 502, statusText: 'Bad Gateway' }));
    const err = await api.whoami().catch((e: unknown) => e);
    expect(err).toBeInstanceOf(ApiError);
    expect((err as ApiError).message).toBe('502 Bad Gateway');
  });

  it('puts with the version condition and content type', async () => {
    const meta = { path: '/a.txt', type: 'text/plain', size: 2, sha256: 'f'.repeat(64), uploaded: '' };
    const calls = stubFetch(json(201, meta), json(200, meta));
    await api.files.put('/a.txt', new Blob(['hi'], { type: 'text/plain' }), 'new');
    await api.files.put('/a.txt', new Blob(['hi']), { sha: 'abc' });
    expect(calls[0]?.url).toBe('/api/files/a.txt?new=');
    expect((calls[0]?.init.headers as Record<string, string>)['Content-Type']).toBe('text/plain');
    expect(calls[1]?.url).toBe('/api/files/a.txt?if=abc');
    expect((calls[1]?.init.headers as Record<string, string>)['Content-Type']).toBeUndefined();
  });

  it('moves with a JSON body', async () => {
    const calls = stubFetch(json(200, {}));
    await api.files.move('/a', '/b', 'abc');
    expect(calls[0]?.init.method).toBe('PATCH');
    expect(calls[0]?.init.body).toBe('{"path":"/b"}');
  });

  it('lists an empty overlay as []', async () => {
    stubFetch(json(200, { files: null }));
    expect(await api.files.list()).toEqual([]);
  });

  it('polls a login: pending, ok, expired', async () => {
    stubFetch(json(202, { status: 'pending' }), json(200, { status: 'ok' }), json(404, { error: 'login expired' }));
    expect(await api.login.poll('i', 'p')).toBe('pending');
    expect(await api.login.poll('i', 'p')).toBe('ok');
    expect(await api.login.poll('i', 'p')).toBe('expired');
  });

  it('purges one path or all', async () => {
    const calls = stubFetch(json(200, { purged: 2 }), json(200, { purged: 9 }));
    expect(await api.cache.purge('/style.css')).toBe(2);
    expect(await api.cache.purge()).toBe(9);
    expect(calls[0]?.url).toBe('/api/cache/purge?path=%2Fstyle.css');
    expect(calls[1]?.url).toBe('/api/cache/purge');
  });
});

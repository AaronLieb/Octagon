import type { Mock } from 'vitest';
import { ApiError, api, errorCode, post } from './api';

const originalFetch = global.fetch;
const mockFetch = (impl: () => Promise<any>) => {
  global.fetch = vi.fn(impl) as any;
};

afterEach(() => {
  global.fetch = originalFetch;
  localStorage.clear();
});

test('returns the decoded response and sends saved credentials', async () => {
  localStorage.setItem('auth', 'abc');
  mockFetch(async () => ({ ok: true, json: async () => ({ x: 1 }) }));

  await expect(post('/api/thing', { a: 2 })).resolves.toEqual({ x: 1 });
  const [url, init] = (global.fetch as Mock).mock.calls[0];
  expect(url).toMatch(/\/api\/thing$/);
  expect(init).toMatchObject({ method: 'POST', body: '{"a":2}', headers: { Authorization: 'Basic abc' } });
});

test.each([
  ['the server explanation', async () => ({ ok: false, status: 500, json: async () => ({ error: 'no phases' }) }), 'no phases'],
  ['the status if the body is not JSON', async () => ({ ok: false, status: 401, json: async () => { throw new Error(); } }), 'Request failed (401)'],
  ['a network failure', async () => { throw new TypeError('Failed to fetch'); }, "Can't reach the server"],
])('reports %s', async (_, impl, message) => {
  mockFetch(impl);
  await expect(api('/api/thing')).rejects.toThrow(message);
});

test('keeps the code of the error the server answered', async () => {
  mockFetch(async () => ({ ok: false, status: 409, json: async () => ({ error: 'already reported', code: 'already_reported' }) }));
  const err = await api('/api/thing').catch((e: unknown) => e);
  expect(err).toBeInstanceOf(ApiError);
  expect(errorCode(err)).toBe('already_reported');
  expect((err as ApiError).status).toBe(409);
});

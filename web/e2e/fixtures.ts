import { test as base, expect } from '@playwright/test';
import { mkdirSync } from 'node:fs';
import path from 'node:path';
import { Servers, apiEnv, cacheRatings, makeHome, servers, start, stop, waitFor } from './servers';

export interface FakeSet {
  id: number | string;
  round: string;
  players: [string, string];
  state: number;
  winner?: string;
  score?: string;
  stream?: number;
  games: number;
}

export interface FakeCall {
  op: string;
  vars: Record<string, unknown>;
  status: number;
}

/** Controls the fake start.gg: what it holds, what it was asked, and failures to inject. */
export class Fake {
  constructor(private readonly url: string) {}

  private async post(path: string) {
    const res = await fetch(`${this.url}${path}`, { method: 'POST' });
    if (!res.ok) throw new Error(`${path}: ${res.status} ${await res.text()}`);
  }

  reset = () => this.post('/_fake/reset');
  /** Fail an operation ("*" for all) with an HTTP status, `times` times or `forMs` long. */
  fail = (op: string, { status = 429, times, forMs }: { status?: number; times?: number; forMs?: number }) =>
    this.post(`/_fake/fail?${new URLSearchParams({ op, status: String(status), ...(times && { times: String(times) }), ...(forMs && { for: `${forMs}ms` }) })}`);
  delay = (op: string, ms: number, times: number) =>
    this.post(`/_fake/delay?${new URLSearchParams({ op, ms: String(ms), times: String(times) })}`);
  recover = () => this.post('/_fake/recover');

  async calls(op?: string): Promise<FakeCall[]> {
    const res = await fetch(`${this.url}/_fake/calls?${new URLSearchParams(op ? { op } : {})}`);
    return res.json();
  }

  async sets(tournament: string, event = 'ultimate-singles'): Promise<FakeSet[]> {
    const res = await fetch(`${this.url}/_fake/sets?${new URLSearchParams({ tournament, event })}`);
    if (!res.ok) throw new Error(`sets: ${res.status}`);
    return res.json();
  }

  /** An event's players in seed order. */
  async seeds(tournament: string, event: string): Promise<string[]> {
    const res = await fetch(`${this.url}/_fake/sets?${new URLSearchParams({ tournament, event, seeds: '' })}`);
    return res.json();
  }

  async set(tournament: string, a: string, b: string, event = 'ultimate-singles'): Promise<FakeSet> {
    const found = (await this.sets(tournament, event)).find(s => s.players.includes(a) && s.players.includes(b));
    if (!found) throw new Error(`no set of ${a} and ${b}`);
    return found;
  }
}

let runs = 0;

export const test = base.extend<{ fake: Fake; api: string }, { servers: Servers }>({
  servers: [async ({}, use) => use(servers()), { scope: 'worker' }],
  baseURL: async ({ servers }, use) => use(servers.web),
  fake: async ({ servers }, use) => use(new Fake(servers.fake)),
  // Nothing outside this machine is reached, like the Stream page's Twitch chat.
  context: async ({ context }, use) => {
    await context.route(url => !['127.0.0.1', 'localhost'].includes(url.hostname), route => route.abort());
    await use(context);
  },
  // Each test gets the fixtures as they are on disk and an API with nothing in memory or in its config directory.
  api: [async ({ servers, fake }, use) => {
    await fake.reset();
    const dir = path.join(servers.tmp, `run-${++runs}`);
    const work = path.join(dir, 'work');
    mkdirSync(work, { recursive: true });
    const home = makeHome(path.join(dir, 'home'));
    const cache = path.join(dir, 'cache');
    cacheRatings(servers, cache);
    const api = start(`api-${runs}`, servers.tmp, servers.apiBinary, [], { cwd: work, env: apiEnv(servers, home, cache) });
    try {
      await waitFor(`${servers.api}/api/health`, api, 'the API');
      await use(servers.api);
    } finally {
      await stop(api);
    }
  }, { auto: true }],
});

export { expect };

/** Opens a page of the app on a tournament: "octagon" is #200. */
export async function openOn(page: import('@playwright/test').Page, path: string, tournament = 'octagon') {
  await page.addInitScript(t => {
    if (!sessionStorage.getItem('e2e-started')) {
      sessionStorage.setItem('e2e-started', '1');
      localStorage.setItem('tournament', t);
    }
  }, tournament);
  await page.goto(path);
}

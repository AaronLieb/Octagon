import { ChildProcess, execFileSync, spawn } from 'node:child_process';
import { appendFileSync, closeSync, mkdirSync, mkdtempSync, openSync, writeFileSync } from 'node:fs';
import { createServer } from 'node:net';
import { tmpdir } from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

export const WEB = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
export const REPO = path.resolve(WEB, '..');

/** What the tests need to reach the servers, passed from the global setup through the environment. */
export interface Servers {
  tmp: string;
  fake: string;
  api: string;
  apiPort: number;
  web: string;
  apiBinary: string;
  fakeBinary: string;
  fixtures: string;
}

export const FAKE_KEY = 'fake-startgg-key';
const FAKE_COOKIE = 'fake-startgg-session';

export function servers(): Servers {
  const raw = process.env.E2E_SERVERS;
  if (!raw) throw new Error('E2E_SERVERS is unset: run the tests through playwright.config.ts');
  return JSON.parse(raw);
}

export function freePort(): Promise<number> {
  return new Promise((resolve, reject) => {
    const srv = createServer();
    srv.unref();
    srv.on('error', reject);
    srv.listen(0, '127.0.0.1', () => {
      const address = srv.address();
      srv.close(() => (address && typeof address === 'object' ? resolve(address.port) : reject(new Error('no port'))));
    });
  });
}

export function tempRoot(): string {
  const root = process.env.E2E_TMP || mkdtempSync(path.join(tmpdir(), 'octagon-e2e-'));
  mkdirSync(root, { recursive: true });
  return root;
}

/** Starts a process with only the environment given, so nothing of the user's own (start.gg keys, ~/.config) reaches it. */
export function start(name: string, tmp: string, command: string, args: string[], options: { cwd: string; env: Record<string, string> }): ChildProcess {
  const log = openSync(path.join(tmp, `${name}.log`), 'a');
  const child = spawn(command, args, { cwd: options.cwd, env: options.env, stdio: ['ignore', log, log], detached: false });
  closeSync(log);
  if (child.pid) appendFileSync(path.join(tmp, 'pids'), `${child.pid}\n`);
  return child;
}

export function stop(child: ChildProcess | undefined): Promise<void> {
  return new Promise(resolve => {
    if (!child || child.exitCode !== null || child.signalCode !== null) return resolve();
    const timer = setTimeout(() => child.kill('SIGKILL'), 3_000);
    child.once('exit', () => {
      clearTimeout(timer);
      resolve();
    });
    child.kill('SIGTERM');
  });
}

export async function waitFor(url: string, child: ChildProcess, what: string, timeoutMs = 30_000): Promise<void> {
  const deadline = Date.now() + timeoutMs;
  for (;;) {
    if (child.exitCode !== null) throw new Error(`${what} exited with ${child.exitCode}: see its log`);
    try {
      const res = await fetch(url);
      if (res.status < 500) return;
    } catch {
      // not listening yet
    }
    if (Date.now() > deadline) throw new Error(`${what} didn't answer ${url} within ${timeoutMs / 1000} s`);
    await new Promise(r => setTimeout(r, 100));
  }
}

export function goBuild(pkg: string, out: string): void {
  execFileSync('go', ['build', '-o', out, pkg], { cwd: REPO, stdio: 'inherit' });
}

/**
 * The environment of the API under test: every start.gg address is the fake's, and HOME is its own.
 * Firebase has no address: the ratings are in the cache (cacheRatings), and asking it would stop the API.
 */
export function apiEnv(s: Servers, home: string, cache: string): Record<string, string> {
  return {
    PATH: process.env.PATH ?? '/usr/bin:/bin',
    HOME: home,
    TMPDIR: s.tmp,
    PORT: String(s.apiPort),
    GIN_MODE: 'release',
    STARTGG_API_KEY: FAKE_KEY,
    STARTGG_API_URL: `${s.fake}/gql/alpha`,
    STARTGG_SITE_URL: s.fake,
    OCTAGON_CACHE: cache,
  };
}

/** A fresh config directory with a start.gg login the fake accepts. */
export function makeHome(dir: string): string {
  const config = path.join(dir, '.config', 'octagon');
  mkdirSync(config, { recursive: true });
  writeFileSync(path.join(config, 'startgg-session.json'),
    JSON.stringify({ cookie: FAKE_COOKIE, userAgent: 'octagon-e2e', user: 'Fake TO', savedAt: new Date().toISOString() }),
    { mode: 0o600 });
  return dir;
}

export function cacheRatings(s: Servers, cache: string): void {
  execFileSync(s.fakeBinary, ['-fixtures', s.fixtures, '-ratings', cache], { env: { PATH: process.env.PATH ?? '', HOME: s.tmp }, stdio: 'ignore' });
}

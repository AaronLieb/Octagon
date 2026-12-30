import { ChildProcess, execFileSync } from 'node:child_process';
import { mkdirSync, rmSync } from 'node:fs';
import path from 'node:path';
import { REPO, Servers, WEB, freePort, goBuild, start, stop, tempRoot, waitFor } from './servers';

/** Builds the API, the fake start.gg and the web app, and starts the fake and the web app; each test starts its own API. */
export default async function globalSetup() {
  const tmp = tempRoot();
  const [fakePort, apiPort, webPort] = [await freePort(), await freePort(), await freePort()];
  const s: Servers = {
    tmp,
    fake: `http://127.0.0.1:${fakePort}`,
    api: `http://127.0.0.1:${apiPort}`,
    apiPort,
    web: `http://127.0.0.1:${webPort}`,
    apiBinary: path.join(tmp, 'bin', 'api'),
    fakeBinary: path.join(tmp, 'bin', 'fakeserver'),
    fixtures: path.join(REPO, 'startgg', 'startggtest', 'fakeserver', 'testdata'),
  };
  mkdirSync(path.join(tmp, 'bin'), { recursive: true });
  goBuild('./api', s.apiBinary);
  goBuild('./startgg/startggtest/fakeserver', s.fakeBinary);

  const webEnv = {
    PATH: process.env.PATH ?? '',
    HOME: tmp,
    E2E_WEB_PORT: String(webPort),
    E2E_API_PORT: String(apiPort),
    REACT_APP_API_URL: s.web,
  };
  const outDir = path.join(tmp, 'web');
  execFileSync('npx', ['vite', 'build', '--config', 'e2e/vite.config.ts', '--outDir', outDir, '--emptyOutDir', '--logLevel', 'warn'],
    { cwd: WEB, env: webEnv, stdio: 'inherit' });

  const children: ChildProcess[] = [];
  const teardown = async () => {
    await Promise.all(children.map(stop));
    if (!process.env.E2E_TMP && !process.env.E2E_KEEP) rmSync(tmp, { recursive: true, force: true });
  };
  try {
    const fake = start('fake', tmp, s.fakeBinary, ['-addr', `127.0.0.1:${fakePort}`, '-fixtures', s.fixtures],
      { cwd: tmp, env: { PATH: process.env.PATH ?? '', HOME: tmp } });
    children.push(fake);
    await waitFor(`${s.fake}/_fake/calls`, fake, 'the fake start.gg');
    const web = start('web', tmp, 'npx', ['vite', 'preview', '--config', 'e2e/vite.config.ts', '--outDir', outDir],
      { cwd: WEB, env: webEnv });
    children.push(web);
    await waitFor(s.web, web, 'the web app');
  } catch (err) {
    await teardown();
    throw err;
  }
  process.env.E2E_SERVERS = JSON.stringify(s);
  return teardown;
}

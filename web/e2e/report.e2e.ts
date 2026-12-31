import { Page } from '@playwright/test';
import { expect, openOn, test } from './fixtures';

const ready = (page: Page) => page.locator('section[aria-labelledby="ready-heading"]');
const playing = (page: Page) => page.locator('section[aria-labelledby="playing-heading"]');
const bracketSets = (page: Page) => page.locator('.bracket-view .bk-set');

const READY = ['test7 vs test11', 'test4 vs test16', 'test3 vs test10', 'test5 vs test8', 'test2 vs test18'];

test('the report page shows #200\'s sets and its whole bracket', async ({ page }) => {
  await openOn(page, '/report');
  await expect(page.locator('#ready-heading .count')).toHaveText('5');
  for (const players of READY) await expect(ready(page).getByRole('button', { name: `Call ${players}` })).toBeVisible();
  await expect(playing(page).getByRole('button', { name: /Report olieb vs test13/ })).toBeVisible();

  await expect(page.locator('.bracket-view .bk-pool-label')).toHaveText(['Pool 1', 'Pool 2', 'Pool 1', 'Pool 2']);
  await expect(bracketSets(page)).toHaveCount(38);
  await expect(page.getByRole('button', { name: 'Report alieb vs test14, WR2' })).toBeVisible();
  await expect(page.getByText('Ultimate Singles Top 16', { exact: false })).toBeVisible();
});

test('calling every ready set at once calls each once and moves them to in progress', async ({ page, fake }) => {
  await openOn(page, '/report');
  await expect(page.locator('#ready-heading .count')).toHaveText('5');
  await fake.delay('StartSet', 1_500, READY.length);

  const first = ready(page).getByRole('button', { name: `Call ${READY[0]}` });
  await first.dblclick();
  for (const players of READY.slice(1)) await ready(page).getByRole('button', { name: `Call ${players}` }).click();
  for (const players of READY) {
    await expect(page.getByRole('button', { name: `Call ${players}` }).first()).toContainText('Calling…');
  }

  await expect(page.locator('#playing-heading .count')).toHaveText('6');
  await expect(page.locator('#ready-heading .count')).toHaveText('0');
  const called = (await fake.calls('StartSet')).map(c => c.vars.setId);
  expect(called).toHaveLength(READY.length);
  expect(new Set(called).size).toBe(READY.length);
  for (const players of READY) {
    const [a, b] = players.split(' vs ');
    expect((await fake.set('octagon-200', a, b)).state).toBe(2);
  }
});

test('while start.gg refuses requests the bracket stays, a notice says so, and calls go through after', async ({ page, fake }) => {
  test.setTimeout(90_000);
  await openOn(page, '/report');
  await expect(bracketSets(page)).toHaveCount(38);

  await fake.fail('*', { status: 429, forMs: 12_000 });
  await expect(page.locator('.toast', { hasText: 'start.gg is limiting' })).toBeVisible({ timeout: 20_000 });
  await expect(bracketSets(page)).toHaveCount(38);
  await expect(page.getByRole('button', { name: 'Report alieb vs test14, WR2' })).toBeVisible();

  const call = ready(page).getByRole('button', { name: 'Call test2 vs test18' });
  await call.click();
  await expect(call).toContainText(/Queued|Calling…/);
  await expect(bracketSets(page)).toHaveCount(38);

  await expect(playing(page).getByRole('button', { name: /Report test2 vs test18/ })).toBeVisible({ timeout: 45_000 });
  await expect(bracketSets(page)).toHaveCount(38);
  expect((await fake.set('octagon-200', 'test2', 'test18')).state).toBe(2);
  const sent = (await fake.calls('StartSet')).filter(c => c.status === 200);
  expect(sent).toHaveLength(1);
});

test('reporting a set sends its games and completes it', async ({ page, fake }) => {
  await openOn(page, '/report');
  await ready(page).getByRole('button', { name: 'Report test2 vs test18' }).click();
  await expect(page.getByRole('button', { name: 'Submit Set' })).toBeDisabled();
  for (const key of ['a', 'd', 'a', 'a']) await page.keyboard.press(key);
  await expect(page.locator('.players-header .score')).toHaveText('3 - 1');
  await page.getByRole('button', { name: 'Submit Set' }).click();

  await expect(page.locator('.toast', { hasText: /reported/i })).toBeVisible();
  await expect(ready(page).getByRole('button', { name: 'Call test2 vs test18' })).toBeHidden();
  const set = await fake.set('octagon-200', 'test2', 'test18');
  expect(set).toMatchObject({ state: 3, winner: 'test2', score: 'test2 3 - test18 1', games: 4 });
  await expect(page.locator(`.bk-set[data-set="${set.id}"] .bk-score`)).toHaveText(['3', '1']);
});

test('resetting a set whose next set has started asks twice, then resets both', async ({ page, fake }) => {
  await openOn(page, '/report');
  await ready(page).getByRole('button', { name: 'Call test2 vs test18' }).click();
  await expect(playing(page).getByRole('button', { name: /Report test2 vs test18/ })).toBeVisible();

  await page.getByRole('button', { name: 'Report test11 vs test18, WR1' }).click();
  await page.getByRole('button', { name: 'More for test11 vs test18' }).click();
  await page.getByRole('menuitem', { name: 'Reset set' }).click();
  await page.getByRole('alertdialog').getByRole('button', { name: 'Reset set' }).click();
  await expect(page.getByRole('alertdialog')).toContainText('also resets a later set that has started');
  expect((await fake.set('octagon-200', 'test11', 'test18')).state).toBe(3);
  await page.getByRole('button', { name: 'Reset this and later sets' }).click();

  await expect(page.locator('.toast', { hasText: 'Reset test11 vs test18' })).toBeVisible();
  expect((await fake.set('octagon-200', 'test11', 'test18')).state).toBe(1);
  await expect(playing(page).getByRole('button', { name: /Report test2 vs test18/ })).toBeHidden();
  await expect(ready(page).getByRole('button', { name: 'Call test7 vs test11' })).toBeHidden();
  expect((await fake.calls('ResetSet')).map(c => c.vars.resetDependentSets)).toEqual([false, true]);
});

test('starting redemption starts it on start.gg without publishing it, and its sets show', async ({ page, fake }) => {
  await openOn(page, '/report');
  await page.locator('.bracket-row', { hasText: 'Redemption Bracket' }).getByRole('button', { name: 'Start bracket' }).click();
  await page.getByRole('button', { name: 'Start now' }).click();

  await expect(ready(page).locator('.tag.redemption').first()).toBeVisible();
  const starts = await fake.calls('REST phase_group/start');
  expect(starts.map(c => c.status)).toEqual([200]);
  const sets = await fake.sets('octagon-200', 'redemption-bracket');
  expect(sets.every(s => typeof s.id === 'number')).toBe(true);
});

test('a page opened again shows what it last loaded at once', async ({ page }) => {
  await openOn(page, '/report');
  await expect(ready(page).getByRole('button', { name: 'Call test2 vs test18' })).toBeVisible();
  await page.getByRole('link', { name: 'Players' }).click();
  await expect(page.getByRole('cell', { name: 'alieb' }).first()).toBeVisible();

  let release = () => {};
  const held = new Promise<void>(resolve => { release = resolve; });
  await page.route('**/api/sets?*', async route => {
    await held;
    await route.continue();
  });
  await page.getByRole('link', { name: 'Run' }).click();
  await expect(ready(page).getByRole('button', { name: 'Call test2 vs test18' })).toBeVisible({ timeout: 1_000 });
  await expect(bracketSets(page)).toHaveCount(38, { timeout: 1_000 });
  release();
});

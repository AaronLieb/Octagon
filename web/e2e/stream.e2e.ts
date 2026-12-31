import { expect, openOn, test } from './fixtures';

test('the Stream page shows the set on stream, and what the watcher sees of it', async ({ page }) => {
  await openOn(page, '/stream');
  const onStream = page.getByRole('region', { name: 'On stream' });
  await expect(onStream.locator('.side.left .side-name')).toHaveText('olieb');
  await expect(onStream.locator('.side.right .side-name')).toHaveText('test13');
  await expect(page.locator('.watcher-pill.off')).toBeVisible();

  const stream = await (await page.request.get('/api/stream?tournament=octagon')).json();
  const status = {
    streamId: stream.streamId, setId: stream.current.id, swapped: false, playing: true,
    stocks: [3, 2], characters: ['Mario', 'Fox'], percents: [45, 120], games: [], lengths: [], clips: [],
  };
  const answer = await page.request.post('/api/stream/watchers', { data: status });
  expect(answer.ok()).toBe(true);

  await expect(onStream.getByRole('img', { name: 'olieb: 3 stocks of Mario' })).toBeVisible();
  await expect(onStream.getByRole('img', { name: 'test13: 2 stocks of Fox' })).toBeVisible();
  await expect(onStream.getByLabel('olieb: 45%')).toBeVisible();
  await expect(onStream.getByLabel('test13: 120%')).toBeVisible();
  await expect(onStream.getByText('Game 1 in play')).toBeVisible();
});

test('a set still waiting on a player can be queued on stream, and taken off', async ({ page }) => {
  await openOn(page, '/stream');
  const stream = await (await page.request.get('/api/stream?tournament=octagon')).json();
  const future = stream.future.find((s: { stream?: unknown; slots: { player?: unknown }[] }) => !s.stream && s.slots.some(slot => slot.player));
  expect(future).toBeTruthy();
  const known = future.slots.find((slot: { player?: { name: string } }) => slot.player).player.name;

  const add = page.getByRole('region', { name: 'Add to queue' });
  await add.getByRole('searchbox').fill(`${known} ${future.round}`);
  const row = add.getByRole('listitem').filter({ hasText: 'Waiting on players' }).first();
  await row.getByRole('button', { name: 'Queue' }).click();

  const later = page.getByRole('list', { name: 'Waiting on players' });
  await expect(later.getByRole('listitem')).toHaveCount(1);
  await expect(later).toContainText(known);
  await later.getByRole('button', { name: /^More for / }).click();
  await page.getByRole('menuitem', { name: 'Take off stream' }).click();
  await expect(later).toHaveCount(0);
});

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

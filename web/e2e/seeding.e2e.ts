import { expect, openOn, test } from './fixtures';

test('the seeding page generates redemption\'s seeds and publishes them to start.gg', async ({ page, fake }) => {
  await openOn(page, '/seeds');
  await page.getByRole('group', { name: 'Event' }).getByRole('button', { name: 'Redemption Bracket' }).click();
  await page.getByRole('button', { name: 'Generate seeds' }).click();
  const seeds = page.getByRole('button', { name: /^Move .*, seed \d+$/ });
  await expect(seeds).toHaveCount(7);
  const order = await seeds.evaluateAll(els => els.map(el => el.getAttribute('aria-label')!.replace(/^Move (.*), seed \d+$/, '$1')));

  await page.getByRole('button', { name: 'Publish to start.gg' }).click();
  await expect(page.getByRole('button', { name: '✓ Published' })).toBeVisible();
  await expect(page.locator('.toast', { hasText: 'Published 7 seeds' })).toBeVisible();

  expect((await fake.calls('UpdateSeeding')).filter(c => c.status === 200)).toHaveLength(1);
  expect(order[0]).toBe('test10');
  expect(await fake.seeds('octagon-200', 'redemption-bracket')).toEqual(order);
});

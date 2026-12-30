import { expect, openOn, test } from './fixtures';

test('the attendees page lists everyone, moves a player to redemption and removes one', async ({ page, fake }) => {
  await openOn(page, '/attendees');
  await expect(page.locator('tbody tr')).toHaveCount(21);

  const alieb = page.getByRole('switch', { name: 'alieb in Redemption Bracket' });
  await expect(alieb).toHaveAttribute('aria-checked', 'false');
  await alieb.click();
  await expect(alieb).toHaveAttribute('aria-checked', 'true');
  await expect(page.locator('.toast', { hasText: 'Added alieb to redemption' })).toBeVisible();
  expect((await fake.calls('UpdateParticipantEvents')).length).toBe(1);

  await page.getByRole('button', { name: 'More for test19' }).click();
  await page.getByRole('menuitem', { name: 'Remove from tournament…' }).click();
  await page.getByRole('group', { name: 'Remove test19 from the tournament?' }).getByRole('button', { name: 'Remove' }).click();
  await expect(page.locator('.toast', { hasText: 'Removed test19 from the tournament' })).toBeVisible();
  await expect(page.getByRole('cell', { name: 'test19', exact: true })).toBeHidden();
  await expect(page.locator('tbody tr')).toHaveCount(20);
  expect((await fake.calls('DeleteParticipant')).length).toBe(1);

  await page.reload();
  await expect(page.getByRole('switch', { name: 'alieb in Redemption Bracket' })).toHaveAttribute('aria-checked', 'true');
  await expect(page.locator('tbody tr')).toHaveCount(20);
});

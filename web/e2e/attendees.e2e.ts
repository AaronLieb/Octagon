import { expect, openOn, test } from './fixtures';
import type { ReportSetRequest, SetsResponse } from '../src/types';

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

test('offers redemption to players knocked out of singles, until they are in', async ({ page }) => {
  // Knock out test4, and test11, who is in redemption already.
  const { sets } = await (await page.request.get('/api/sets?tournament=octagon')).json() as SetsResponse;
  for (const tag of ['test4', 'test11']) {
    const set = sets.find(s => s.round === 'LR1' && (s.player1.name === tag || s.player2.name === tag))!;
    const report = await page.request.post('/api/sets/report', {
      data: { setId: set.id, entrant1: set.entrant1, entrant2: set.entrant2, dq: set.player1.name === tag ? 1 : 2, games: [] } satisfies ReportSetRequest,
    });
    expect(report.ok()).toBe(true);
  }

  await openOn(page, '/attendees');
  await page.getByRole('button', { name: /Offer redemption 1/ }).click();
  await expect(page.getByText('placed below the top 8 (20 entrants)')).toBeVisible();
  await expect(page.locator('tbody tr')).toHaveText([/test4.*17th/]);

  await page.getByRole('switch', { name: 'test4 in Redemption Bracket' }).click();
  await expect(page.locator('.toast', { hasText: 'Added test4 to redemption' })).toBeVisible();
  await expect(page.getByRole('button', { name: /Offer redemption 0/ })).toBeVisible();
  await expect(page.getByRole('switch', { name: 'test4 in Redemption Bracket' })).toHaveAttribute('aria-checked', 'true');
  await page.reload();
  await page.getByRole('button', { name: /Offer redemption 0/ }).click();
  await expect(page.locator('tbody tr')).toHaveCount(0);
  await expect(page.getByText('No one right now.')).toBeVisible();
});

test('players who brought a setup are kept, and the free drink wheel picks one of them', async ({ page }) => {
  await openOn(page, '/attendees');
  for (const tag of ['alieb', 'test2', 'test7']) {
    const setup = page.getByRole('checkbox', { name: `${tag} brought a setup` });
    await setup.check();
    await expect(setup).toBeEnabled();
  }
  await page.reload();
  await expect(page.getByRole('checkbox', { name: 'test2 brought a setup' })).toBeChecked();
  await expect(page.getByRole('checkbox', { name: 'test3 brought a setup' })).not.toBeChecked();
  const panel = page.getByRole('region', { name: 'Free drink' });
  await expect(panel).toContainText('3 players brought a setup.');

  const popupOpened = page.waitForEvent('popup');
  await panel.getByRole('button', { name: 'Open the free drink wheel' }).click();
  const wheel = await popupOpened;
  await wheel.emulateMedia({ reducedMotion: 'reduce' });
  await expect(wheel).toHaveTitle('Free drink wheel');
  await expect(wheel.getByRole('navigation')).toBeHidden();
  await expect(wheel.getByRole('img', { name: 'Wheel of alieb, test2, test7' })).toBeVisible();
  await wheel.getByRole('button', { name: 'Spin' }).click();
  await expect(wheel.getByRole('status', { name: /^(alieb|test2|test7) wins a free drink$/ })).toBeVisible();
});

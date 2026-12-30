import { expect, openOn, test } from './fixtures';

test('a failed call pops up in its tab, and another tab lists it without popping it up', async ({ page, context, fake }) => {
  await openOn(page, '/report');
  await fake.fail('StartSet', { status: 500, times: 1 });
  await page.locator('section[aria-labelledby="ready-heading"]').getByRole('button', { name: 'Call test2 vs test18' }).click();
  const toast = page.locator('.toast', { hasText: 'test2 vs test18 not called' });
  await expect(toast).toBeVisible();
  await expect(toast).toHaveAttribute('role', 'alert');

  const other = await context.newPage();
  await other.goto('/attendees');
  await expect(other.getByRole('cell', { name: 'alieb' }).first()).toBeVisible();
  await expect(other.locator('.toast')).toHaveCount(0);
  await other.getByRole('button', { name: /^Notifications/ }).click();
  await expect(other.getByRole('region', { name: 'Notifications' })).toContainText('test2 vs test18 not called');
});

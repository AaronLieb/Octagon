import { readFileSync } from 'node:fs';
import { expect, openOn, test } from './fixtures';

test('a finished Octagon\'s top 8 graphic downloads as a 1920×1080 PNG', async ({ page }, testInfo) => {
  await openOn(page, '/results', 'octagon-188');
  await page.getByRole('button', { name: 'Top 8 graphic' }).click();
  const dialog = page.getByRole('dialog', { name: 'Top 8 graphic' });
  const button = dialog.getByRole('button', { name: 'Download PNG' });
  await expect(button).toBeEnabled();
  await expect(dialog.locator('canvas')).toHaveScreenshot('octagon-188-top8.png');

  const [download] = await Promise.all([page.waitForEvent('download'), button.click()]);
  expect(download.suggestedFilename()).toBe('octagon-188-top8.png');
  const file = testInfo.outputPath('octagon-188-top8.png');
  await download.saveAs(file);
  const png = readFileSync(file);
  expect(png.subarray(1, 4).toString()).toBe('PNG');
  expect([png.readUInt32BE(16), png.readUInt32BE(20)]).toEqual([1920, 1080]);
});

test('a player’s costume is chosen on the graphic and drawn again the next time', async ({ page }) => {
  await openOn(page, '/results', 'octagon-188');
  await page.getByRole('button', { name: 'Top 8 graphic' }).click();
  const dialog = page.getByRole('dialog', { name: 'Top 8 graphic' });
  await expect(dialog.getByRole('button', { name: 'Download PNG' })).toBeEnabled();
  const targets = dialog.getByRole('button', { name: /: costume \d\. Choose the costume$/ });
  const first = targets.first();
  const name = (await first.getAttribute('aria-label'))!;
  expect(name).toMatch(/: costume 1\. /);
  const before = await dialog.locator('canvas').evaluate(c => (c as HTMLCanvasElement).toDataURL());

  await first.click();
  const picker = dialog.getByRole('group', { name: `Costume for ${name.split(':')[0]}` });
  await expect(picker.getByRole('button', { name: 'Costume 1' })).toHaveAttribute('aria-pressed', 'true');
  await picker.getByRole('button', { name: 'Costume 5' }).click();
  await expect(picker).toBeHidden();
  const chosen = dialog.getByRole('button', { name: name.replace('costume 1.', 'costume 5.') });
  await expect(chosen).toBeFocused();
  await expect.poll(() => dialog.locator('canvas').evaluate(c => (c as HTMLCanvasElement).toDataURL())).not.toBe(before);

  await page.reload();
  await page.getByRole('button', { name: 'Top 8 graphic' }).click();
  await expect(dialog.getByRole('button', { name: 'Download PNG' })).toBeEnabled();
  await expect(chosen).toBeVisible();
});

test('the top 8 graphic waits for the bracket to finish', async ({ page }) => {
  await openOn(page, '/results', 'octagon-193');
  await expect(page.getByLabel('Summary')).toContainText('still in');
  await expect(page.getByRole('button', { name: 'Top 8 graphic' })).toBeDisabled();
});

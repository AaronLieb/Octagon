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

test('the top 8 graphic waits for the bracket to finish', async ({ page }) => {
  await openOn(page, '/results', 'octagon-193');
  await expect(page.getByLabel('Summary')).toContainText('still in');
  await expect(page.getByRole('button', { name: 'Top 8 graphic' })).toBeDisabled();
});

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

test('Tweet copies the graphic and opens X’s composer with the placements', async ({ page, context }) => {
  await context.grantPermissions(['clipboard-read', 'clipboard-write']);
  await context.route('https://x.com/**', route => route.fulfill({ contentType: 'text/html', body: '<p>composer</p>' }));
  await openOn(page, '/results', 'octagon-188');
  await page.getByRole('button', { name: 'Top 8 graphic' }).click();
  const dialog = page.getByRole('dialog', { name: 'Top 8 graphic' });
  await expect(dialog.getByRole('button', { name: 'Download PNG' })).toBeEnabled();

  const [composer] = await Promise.all([context.waitForEvent('page'), dialog.getByRole('button', { name: 'Tweet' }).click()]);
  const text = new URL(composer.url()).searchParams.get('text')!;
  expect(composer.url()).toMatch(/^https:\/\/x\.com\/intent\/post\?/);
  expect(text).toMatch(/^Congratulations to the top 8 of The Octagon #188!\n\n1st \S.*\n2nd /);
  expect(text.split('\n').filter(line => /^\d+(st|nd|rd|th) /.test(line))).toHaveLength(8);
  expect(text).toMatch(/\n\nRedemption winner: \S/);

  const size = await page.evaluate(async () => {
    const [item] = await navigator.clipboard.read();
    const bitmap = await createImageBitmap(await item.getType('image/png'));
    return [bitmap.width, bitmap.height];
  });
  expect(size).toEqual([1920, 1080]);
});

import { Locator, Page } from '@playwright/test';
import { expect, openOn, test } from './fixtures';

interface Box { x: number; y: number; width: number; height: number }

const overlap = (a: Box, b: Box) =>
  a.x < b.x + b.width - 0.5 && b.x < a.x + a.width - 0.5 && a.y < b.y + b.height - 0.5 && b.y < a.y + a.height - 0.5;

async function boxes(locator: Locator): Promise<Box[]> {
  return locator.evaluateAll(els => els.map(el => {
    const r = el.getBoundingClientRect();
    return { x: r.x, y: r.y, width: r.width, height: r.height };
  }));
}

/** No two sets of the bracket overlap, and no round's column is narrower than a set. */
async function expectLaidOut(page: Page) {
  const sets = await boxes(page.locator('.bracket-view .bk-set'));
  for (let i = 0; i < sets.length; i++) {
    for (let j = i + 1; j < sets.length; j++) {
      expect(overlap(sets[i], sets[j]), `sets ${i} and ${j} overlap`).toBe(false);
    }
  }
  for (const section of await page.locator('.bracket-section').all()) {
    const rounds = (await boxes(section.locator('.bk-round'))).map(r => r.x).sort((a, b) => a - b);
    for (let i = 1; i < rounds.length; i++) expect(rounds[i] - rounds[i - 1]).toBeGreaterThanOrEqual(sets[0].width);
  }
}

async function openBracket(page: Page, tournament: string, sets: number) {
  // A minute after the fixtures' last set was started, so that how long sets have run doesn't change.
  await page.clock.setFixedTime(tournament === 'octagon' ? '2026-12-28T19:45:00-08:00' : '2026-12-21T19:55:00-08:00');
  await openOn(page, '/report', tournament);
  await expect(page.locator('.bracket-view .bk-set')).toHaveCount(sets);
  await page.mouse.move(0, 0);
}

test('#200\'s bracket: two pools, then the Top 16', async ({ page }) => {
  await openBracket(page, 'octagon', 38);
  await expectLaidOut(page);

  const queued = page.locator('.bk-set', { has: page.getByRole('button', { name: 'Call test3 vs test10' }) });
  const [mark] = await boxes(queued.locator('.bk-live.queued'));
  const [call] = await boxes(queued.locator('.bk-call'));
  expect(mark, 'the stream mark of a set on the stream queue').toBeTruthy();
  expect(overlap(mark, call), 'the Call button covers the stream mark').toBe(false);

  await expect(page.locator('.bracket-view')).toHaveScreenshot('octagon-200-bracket.png', { mask: [page.locator('.bk-time')] });
});

test('#193\'s bracket: 13 players, with byes', async ({ page }) => {
  await openBracket(page, 'octagon-193', 24);
  await expectLaidOut(page);
  await expect(page.locator('.bracket-view')).toHaveScreenshot('octagon-193-bracket.png', { mask: [page.locator('.bk-time')] });
});

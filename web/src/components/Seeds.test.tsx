import type { Mock } from 'vitest';
import React from 'react';
import { act, fireEvent, render, screen, within } from '@testing-library/react';
import Seeds, { CHECK_DELAY_MS, moveSeed } from './Seeds';
import { latestNotice } from '../utils/notifications';

const originalFetch = global.fetch;
const ok = (body: any) => ({ ok: true, json: async () => body });

const seeding = {
  seeds: [
    { seed: 1, id: '1', name: 'Alice', rating: 50, ratingSeed: 1 },
    { seed: 2, id: '3', name: 'Cat', rating: 45, ratingSeed: 3, bias: { spr: 1, reason: 'sandbagging online' } },
    { seed: 3, id: '2', name: 'Bob', rating: 40, ratingSeed: 2 },
    { seed: 4, id: '4', name: 'Dan', rating: 0, ratingSeed: 4, unrated: true },
  ],
  unresolved: [
    { players: [{ id: '1', name: 'Alice' }, { id: '4', name: 'Dan' }], priority: 2, reason: 'recently played', request: false, meets: ['WR1', 'LR2'] },
    { players: [{ id: '3', name: 'Cat' }, { id: '2', name: 'Bob' }], priority: -1, reason: 'rivals', request: true, round: 'WR2', meets: [] },
  ],
};
let publish: Mock;
let check: Mock;

const click = (el: HTMLElement) => act(async () => { fireEvent.click(el); });
const row = (name: string) => screen.getByText(name, { selector: '.name' }).closest('tr') as HTMLElement;

beforeEach(() => {
  publish = vi.fn(async () => ok({ message: 'ok' }));
  check = vi.fn(async () => ok({ unresolved: [] }));
  global.fetch = vi.fn(async (url: any, init: any) => {
    if (String(url).endsWith('/api/seed/publish')) return publish(url, init);
    if (String(url).endsWith('/api/seed/check')) return check(url, init);
    return ok(seeding);
  }) as any;
});

afterEach(() => {
  global.fetch = originalFetch;
});

const generate = async () => {
  render(<Seeds />);
  await click(screen.getByRole('button', { name: 'Generate seeds' }));
};

test('seeds the chosen event', async () => {
  render(<Seeds />);
  await click(screen.getByRole('button', { name: 'Redemption Bracket' }));
  await click(screen.getByRole('button', { name: 'Generate seeds' }));
  const [, init] = (global.fetch as Mock).mock.calls.find(([url]) => String(url).endsWith('/api/seed'))!;
  expect(JSON.parse(init.body)).toMatchObject({ redemption: true });
  // Switching events drops a seeding made for another.
  await click(screen.getByRole('button', { name: 'Ultimate Singles' }));
  expect(screen.queryByRole('table')).not.toBeInTheDocument();
});

test('shows how far conflicts moved each player', async () => {
  await generate();
  expect(within(row('Cat')).getByLabelText('up 1')).toHaveTextContent('↑1');
  expect(within(row('Bob')).getByLabelText('down 1')).toHaveTextContent('↓1');
  expect(within(row('Alice')).queryByLabelText(/up|down/)).not.toBeInTheDocument();
  expect(screen.getByLabelText('Summary')).toHaveTextContent('4 players2 moved for conflicts2 unresolved1 bias1 without a rating');
});

test('marks unresolved conflicts, biases and missing ratings', async () => {
  await generate();
  const box = screen.getByRole('region', { name: 'Unresolved conflicts' });
  expect(box).toHaveTextContent("2 conflicts couldn't be avoided");
  expect(box).toHaveTextContent('p2Alice vs Danrecently playedthey meet in WR1');
  expect(box).toHaveTextContent('r1Cat vs Bobrivalswanted in WR2, they never meet');

  expect(row('Alice')).toHaveClass('has-conflict');
  expect(row('Alice')).toHaveTextContent('meets Dan');
  expect(row('Cat')).toHaveTextContent('wants Bob');
  expect(row('Cat')).toHaveTextContent('+1 SPR Bias');
  // The reason is only on the conflicts page.
  expect(row('Cat')).not.toHaveTextContent('sandbagging');
  expect(within(row('Cat')).getByText(/SPR Bias/).getAttribute('title')).not.toContain('sandbagging');
  expect(within(row('Cat')).getByTitle(/^Seeded 1 placement group better than their rating/)).toBeInTheDocument();
  expect(row('Dan')).toHaveTextContent('no rating');
  expect(screen.getByRole('status')).toHaveTextContent("Couldn't fetch a rating for Dan");
});

test('publishes in one click', async () => {
  await generate();
  await click(screen.getByRole('button', { name: 'Publish to start.gg' }));
  expect(JSON.parse(publish.mock.calls[0][1].body).players.map((p: any) => p.name)).toEqual(['Alice', 'Cat', 'Bob', 'Dan']);
  expect(latestNotice()).toMatchObject({ tone: 'ok', text: 'Published 4 seeds to Ultimate Singles on start.gg.' });
});

test('says why publishing failed', async () => {
  publish.mockResolvedValueOnce({ ok: false, json: async () => ({ error: 'no longer in the bracket: Dan' }) });
  await generate();
  await click(screen.getByRole('button', { name: 'Publish to start.gg' }));
  expect(latestNotice()?.text).toMatch(/not published to Ultimate Singles: no longer in the bracket: Dan/);
  expect(screen.queryByText(/Published/)).not.toBeInTheDocument();
});

describe('changing the seeding by hand', () => {
  const names = () => screen.getAllByText(/./, { selector: '.name' }).map(el => el.textContent);
  const handle = (name: string) => screen.getByRole('button', { name: new RegExp(`^Move ${name},`) });
  const checkedOrder = (call = check.mock.calls.length - 1) => JSON.parse(check.mock.calls[call][1].body).players.map((p: any) => p.name);
  const tick = (ms: number) => act(async () => { vi.advanceTimersByTime(ms); });

  beforeEach(() => vi.useFakeTimers());
  afterEach(() => vi.useRealTimers());

  test('moves a player with the arrow keys, then checks for conflicts once the keys stop', async () => {
    check.mockImplementation(async () => ok({
      unresolved: [{ players: [{ id: '2', name: 'Bob' }, { id: '4', name: 'Dan' }], priority: 3, reason: 'roommates', request: false, meets: ['WR1'] }],
    }));
    await generate();
    fireEvent.keyDown(handle('Bob'), { key: 'ArrowUp' });
    fireEvent.keyDown(handle('Bob'), { key: 'ArrowUp' });
    expect(names()).toEqual(['Bob', 'Alice', 'Cat', 'Dan']);
    expect(within(row('Bob')).getAllByRole('cell')[1]).toHaveTextContent('1');
    expect(screen.getByText('Checking conflicts…', { exact: false })).toBeInTheDocument();
    expect(check).not.toHaveBeenCalled();

    await tick(CHECK_DELAY_MS);
    expect(check).toHaveBeenCalledTimes(1);
    expect(checkedOrder()).toEqual(['Bob', 'Alice', 'Cat', 'Dan']);
    const box = screen.getByRole('region', { name: 'Unresolved conflicts' });
    expect(box).toHaveTextContent('1 conflict in this order');
    expect(box).toHaveTextContent('p3Bob vs Danroommatesthey meet in WR1');
    expect(row('Alice')).not.toHaveClass('has-conflict');
    expect(screen.getByLabelText('Summary')).toHaveTextContent('Changed by hand');
    expect(screen.getByLabelText('Summary')).not.toHaveTextContent('for conflicts');
  });

  test('undo goes back to the generated seeding and its conflicts', async () => {
    await generate();
    fireEvent.keyDown(handle('Alice'), { key: 'ArrowDown' });
    await tick(CHECK_DELAY_MS);
    expect(screen.queryByRole('region', { name: 'Unresolved conflicts' })).not.toBeInTheDocument();

    await click(screen.getByRole('button', { name: 'Undo changes' }));
    expect(names()).toEqual(['Alice', 'Cat', 'Bob', 'Dan']);
    expect(screen.getByRole('region', { name: 'Unresolved conflicts' })).toHaveTextContent("2 conflicts couldn't be avoided");
    expect(screen.queryByText('Changed by hand')).not.toBeInTheDocument();
  });

  test('drags a player, and checks once when dropped', async () => {
    await generate();
    // Rows 30px tall, from the top of the page.
    screen.getAllByRole('row').slice(1).forEach((r, i) => {
      r.getBoundingClientRect = () => ({ top: i * 30, height: 30, bottom: i * 30 + 30, left: 0, right: 0, width: 0, x: 0, y: i * 30, toJSON: () => ({}) });
    });
    fireEvent.pointerDown(handle('Dan'), { button: 0, pointerId: 1, clientY: 100 });
    expect(row('Dan')).toHaveClass('dragging');
    fireEvent.pointerMove(handle('Dan'), { pointerId: 1, clientY: 50 }); // past Bob's middle
    fireEvent.pointerMove(handle('Dan'), { pointerId: 1, clientY: 10 }); // past everyone's
    expect(names()).toEqual(['Dan', 'Alice', 'Cat', 'Bob']);
    expect(check).not.toHaveBeenCalled();

    await act(async () => { fireEvent.pointerUp(handle('Dan'), { pointerId: 1, clientY: 10 }); });
    expect(row('Dan')).not.toHaveClass('dragging');
    expect(check).toHaveBeenCalledTimes(1);
    expect(checkedOrder()).toEqual(['Dan', 'Alice', 'Cat', 'Bob']);
  });

  test('a drag that ends where it started doesn’t check', async () => {
    await generate();
    fireEvent.pointerDown(handle('Cat'), { button: 0, pointerId: 1 });
    await act(async () => { fireEvent.pointerUp(handle('Cat'), { pointerId: 1 }); });
    expect(check).not.toHaveBeenCalled();
  });

  test('an answer about an earlier order is ignored', async () => {
    let answer: (value: any) => void = () => {};
    check.mockImplementationOnce(() => new Promise(resolve => { answer = resolve; }));
    await generate();
    fireEvent.keyDown(handle('Dan'), { key: 'ArrowUp' });
    await tick(CHECK_DELAY_MS);
    await click(screen.getByRole('button', { name: 'Undo changes' }));
    await act(async () => answer(ok({ unresolved: [] })));
    expect(screen.getByRole('region', { name: 'Unresolved conflicts' })).toHaveTextContent("2 conflicts couldn't be avoided");
  });

  test('the button says the seeds are published until one moves, through a tab switch too', async () => {
    const { unmount } = render(<Seeds />);
    await click(screen.getByRole('button', { name: 'Generate seeds' }));
    await click(screen.getByRole('button', { name: 'Publish to start.gg' }));
    expect(screen.getByRole('button', { name: '✓ Published' })).toBeEnabled(); // to publish again
    expect(screen.getByText(/4 seeds on start.gg since/)).toBeInTheDocument();
    unmount();
    render(<Seeds />);
    expect(screen.getByRole('button', { name: '✓ Published' })).toBeInTheDocument();
    fireEvent.keyDown(handle('Dan'), { key: 'ArrowUp' });
    expect(screen.getByRole('button', { name: 'Publish to start.gg' })).toBeInTheDocument();
    expect(screen.queryByText(/on start.gg since/)).not.toBeInTheDocument();
  });

  test('publishes the order as changed', async () => {
    await generate();
    fireEvent.keyDown(handle('Dan'), { key: 'ArrowUp' });
    await tick(CHECK_DELAY_MS);
    await click(screen.getByRole('button', { name: 'Publish to start.gg' }));
    expect(JSON.parse(publish.mock.calls[0][1].body).players.map((p: any) => `${p.seed} ${p.name}`)).toEqual(['1 Alice', '2 Cat', '3 Dan', '4 Bob']);
  });
});

test('moveSeed renumbers', () => {
  const seeds = seeding.seeds.map(s => ({ ...s, unrated: s.unrated ?? false }));
  expect(moveSeed(seeds, 3, 0).map(s => `${s.seed} ${s.name}`)).toEqual(['1 Dan', '2 Alice', '3 Cat', '4 Bob']);
});

test('opened again, still has the seeds generated and the event chosen', async () => {
  const { unmount } = render(<Seeds />);
  await click(screen.getByRole('button', { name: 'Redemption Bracket' }));
  await click(screen.getByRole('button', { name: 'Generate seeds' }));
  unmount();
  render(<Seeds />);
  expect(row('Cat')).toBeInTheDocument();
  expect(screen.getByRole('button', { name: 'Redemption Bracket' })).toHaveAttribute('aria-pressed', 'true');
});

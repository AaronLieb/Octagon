import type { Mock } from 'vitest';
import React from 'react';
import { act, fireEvent, render, screen, within } from '@testing-library/react';
import Results, { ordinal, sprText } from './Results';
import { ResultStanding, ResultsResponse } from '../types';

vi.mock('./top8/paint', () => ({ paint: async () => {} }));

const originalFetch = global.fetch;
const ok = (body: any) => ({ ok: true, json: async () => body });
const standing = (name: string, more: Partial<ResultStanding>): ResultStanding => ({
  id: name, name, status: 'out', spr: 0, sprFinal: true, wins: 0, losses: 0, lostTo: [], ...more,
});

let singles: ResultsResponse;
let redemption: ResultsResponse;
let get: Mock;

const tick = (ms: number) => act(async () => { vi.advanceTimersByTime(ms); });
const row = (name: string) => screen.getAllByText(name).find(el => el.classList.contains('name'))!.closest('tr') as HTMLElement;
const cells = (name: string) => within(row(name)).getAllByRole('cell').map(c => c.textContent);

beforeEach(() => {
  vi.useFakeTimers();
  localStorage.clear();
  singles = {
    started: true,
    finished: false,
    standings: [
      standing('Ann', { status: 'winners', placement: 3, seed: 4, spr: 1, sprFinal: false, wins: 2 }),
      standing('Bo', { status: 'losers', placement: 4, seed: 1, spr: -3, sprFinal: false, wins: 1, losses: 1, lostTo: [{ opponent: 'Ann', round: 'Winners Semi-Final', score: '1-3' }] }),
      standing('Cy', {
        placement: 5, seed: 2, spr: -2, wins: 0, losses: 1,
        lostTo: [{ opponent: 'Ann', round: 'Winners Round 1', score: '0-2' }, { opponent: 'Bo', round: 'Losers Round 1', score: 'DQ', dq: true }],
      }),
    ],
  };
  redemption = { started: false, finished: false, standings: [standing('Dee', { status: 'waiting', seed: 1, sprFinal: false })] };
  get = vi.fn(async (url: string) => ok(url.includes('redemption=true') ? redemption : singles));
  global.fetch = get as any;
});

afterEach(() => {
  vi.useRealTimers();
  global.fetch = originalFetch;
});

test('shows each player’s place, seed, SPR, record and who they lost to', async () => {
  render(<Results />);
  await tick(0);

  expect(screen.getByLabelText('Summary')).toHaveTextContent('2 of 3 still in');
  // Players still in: the worst they can finish, and SPR only once it's above their seed.
  expect(cells('Ann')).toEqual(['3rd', 'AnnWinners side', '4', '≥ +1', '2–0', '']);
  expect(cells('Bo')).toEqual(['4th', 'BoLosers sideAnn', '1', '—', '1–1', 'Ann']);
  expect(within(row('Bo')).getAllByTitle('Winners Semi-Final').map(el => el.textContent)).toEqual(['Ann', 'Ann']);
  expect(cells('Cy')).toEqual(['5th', 'CyAnnBo (DQ)', '2', '−2', '0–1', 'AnnBo (DQ)']);
});

test('switches to the redemption bracket, before it has started', async () => {
  render(<Results />);
  await tick(0);
  await act(async () => { fireEvent.click(screen.getByRole('button', { name: 'Redemption Bracket' })); });
  await tick(0);

  expect(get).toHaveBeenLastCalledWith(expect.stringContaining('redemption=true'), expect.anything());
  expect(screen.getByLabelText('Summary')).toHaveTextContent("The bracket hasn't started yet: 1 seeded.");
  expect(cells('Dee')).toEqual(['—', 'Dee', '1', '', '', '']);
  expect(screen.queryByText('Ann')).not.toBeInTheDocument();
});

test('keeps up with the bracket', async () => {
  render(<Results />);
  await tick(0);
  singles = { started: true, finished: true, standings: [standing('Ann', { status: 'champion', placement: 1, seed: 4, spr: 3, wins: 4 })] };
  await tick(15_000);
  expect(screen.getByLabelText('Summary')).toHaveTextContent('Finished, 1 players.');
  expect(cells('Ann')).toEqual(['1st', 'Ann', '4', '+3', '4–0', '']);
});

test('ordinal', () => {
  expect([1, 2, 3, 4, 5, 11, 12, 13, 21, 22, 33, 49, 101, 111].map(ordinal)).toEqual(
    ['1st', '2nd', '3rd', '4th', '5th', '11th', '12th', '13th', '21st', '22nd', '33rd', '49th', '101st', '111th'],
  );
});

test('sprText', () => {
  expect(sprText(standing('A', { placement: 5, seed: 9, spr: 2 }))).toBe('+2');
  expect(sprText(standing('A', { placement: 5, seed: 2, spr: -2 }))).toBe('−2');
  expect(sprText(standing('A', { placement: 5, seed: 9, spr: 2, sprFinal: false }))).toBe('≥ +2');
  expect(sprText(standing('A', { placement: 5, seed: 2, spr: -2, sprFinal: false }))).toBe('');
  expect(sprText(standing('A', { seed: 2 }))).toBe('');
});

test('offers the top 8 graphic once singles is finished, also while redemption is shown', async () => {
  render(<Results />);
  await tick(0);
  const button = screen.getByRole('button', { name: 'Top 8 graphic' });
  expect(button).toBeDisabled();
  expect(button).toHaveAttribute('title', 'Ready once every set of Ultimate Singles is reported');

  singles.finished = true;
  await tick(15_000);
  expect(button).toBeEnabled();

  fireEvent.click(screen.getByRole('button', { name: 'Redemption Bracket' }));
  await tick(0);
  expect(button).toBeEnabled();

  get.mockImplementation(async (url: string) => ok(url.includes('/top8')
    ? { name: 'The Octagon #104', slug: 'octagon-104', entrants: 3, finished: true, top8: [], redemption: [] }
    : redemption));
  fireEvent.click(button);
  await tick(0);
  expect(screen.getByRole('dialog', { name: 'Top 8 graphic' })).toBeInTheDocument();
  expect(get.mock.calls.some(([url]) => url.includes('/api/results/top8?tournament='))).toBe(true);

  fireEvent.click(screen.getByRole('button', { name: /^Close/ }));
  expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
});

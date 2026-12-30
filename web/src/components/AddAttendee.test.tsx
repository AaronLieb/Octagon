import type { Mock } from 'vitest';
import React from 'react';
import { act, fireEvent, render, screen, within } from '@testing-library/react';
import { AddAttendee, FoundPlayer, SEARCH_DELAY_MS, TournamentEvent, defaultEvent } from './AddAttendee';
import { latestNotice } from '../utils/notifications';

const singles: TournamentEvent = { slug: 'ultimate-singles', name: 'Ultimate Singles' };
const redemption: TournamentEvent = { slug: 'redemption-bracket', name: 'Redemption Bracket' };

const player = (playerId: string, gamerTag: string, more: Partial<FoundPlayer> = {}): FoundPlayer => ({
  playerId, gamerTag, octagons: 0, region: 'other', registered: false, ...more,
});

const originalFetch = global.fetch;
const ok = (body: any) => ({ ok: true, json: async () => body });
const fail = (status: number, error: string) => ({ ok: false, status, json: async () => ({ error }) });
let search: Mock;
let add: Mock;
let onAdded: Mock;

const tick = (ms: number) => act(async () => { vi.advanceTimersByTime(ms); });
const click = (el: HTMLElement) => act(async () => { fireEvent.click(el); });
const type = async (text: string) => {
  fireEvent.change(screen.getByRole('searchbox', { name: 'Add a player' }), { target: { value: text } });
  await tick(SEARCH_DELAY_MS);
};
const eventButton = (name: RegExp) => within(screen.getByRole('group', { name: 'Add to' })).getByRole('button', { name });

const renderAdd = (events = [singles, redemption], canAdd = true) =>
  render(<AddAttendee tournament="octagon" events={events} canAdd={canAdd} onAdded={onAdded} />);

beforeEach(() => {
  vi.useFakeTimers();
  onAdded = vi.fn();
  search = vi.fn(async () => ok({
    players: [
      player('7', 'Bobby', { octagons: 12, aliases: ['Bob'], region: 'octagon', location: 'Seattle, WA', image: 'https://img/7.png' }),
      player('8', 'Boba', { region: 'washington', registered: true }),
      player('9', 'Bobo', { prefix: 'PDX', region: 'oregon' }),
    ],
  }));
  add = vi.fn(async (_url: string, init: any) => ok({ participantId: '600', gamerTag: JSON.parse(init.body).gamerTag, event: 'Ultimate Singles' }));
  global.fetch = vi.fn((url: any, init: any) => (init?.method === 'POST' ? add(url, init) : search(url, init))) as any;
});

afterEach(() => {
  vi.useRealTimers();
  global.fetch = originalFetch;
});

test('defaults to the main bracket until it starts', () => {
  expect(defaultEvent([singles, redemption])).toBe(singles);
  expect(defaultEvent([{ ...singles, started: true }, redemption])).toBe(redemption);
  expect(defaultEvent([{ ...singles, started: true }, { ...redemption, started: true }])).toBeUndefined();
  expect(defaultEvent([redemption, singles])).toBe(singles);
});

test('searches for a one-character tag', async () => {
  renderAdd();
  fireEvent.change(screen.getByRole('searchbox', { name: 'Add a player' }), { target: { value: '1' } });
  await tick(SEARCH_DELAY_MS);
  expect(search).toHaveBeenCalledTimes(1);
  expect(search.mock.calls[0][0]).toContain('q=1');
});

test('searches once typing stops, and shows who was found', async () => {
  renderAdd();
  fireEvent.change(screen.getByRole('searchbox', { name: 'Add a player' }), { target: { value: ' ' } });
  await tick(SEARCH_DELAY_MS);
  expect(search).not.toHaveBeenCalled(); // nothing to search

  fireEvent.change(screen.getByRole('searchbox', { name: 'Add a player' }), { target: { value: 'b' } });
  await tick(100);
  fireEvent.change(screen.getByRole('searchbox', { name: 'Add a player' }), { target: { value: 'bo' } });
  await tick(100);
  await type('bob');
  expect(search).toHaveBeenCalledTimes(1);
  expect(search.mock.calls[0][0]).toContain('/api/players/search?tournament=octagon&q=bob');

  const list = screen.getByRole('list', { name: 'Players found' });
  const rows = within(list).getAllByRole('listitem').filter(li => li.classList.contains('found-player'));
  expect(rows.map(r => r.textContent)).toEqual([
    expect.stringContaining('Bobby'), expect.stringContaining('Boba'), expect.stringContaining('PDX Bobo'),
    expect.stringContaining('No start.gg account'),
  ]);
  expect(rows[0]).toHaveTextContent('Seattle, WA · 12 Octagons · formerly Bob');
  expect(rows[0].querySelector('img')).toHaveAttribute('src', 'https://img/7.png');
  expect(rows[2].querySelector('img')).toBeNull(); // no picture: an initial instead
  expect(list).toHaveTextContent('Been to the Octagon');
  expect(list).toHaveTextContent('Washington');
  expect(list).toHaveTextContent('Oregon');
  expect(within(rows[1]).getByText('Registered')).toBeInTheDocument();
  expect(within(rows[1]).queryByRole('button')).not.toBeInTheDocument();
});

test('adds a player to the main bracket, or to redemption if chosen', async () => {
  renderAdd();
  expect(eventButton(/Ultimate Singles/)).toHaveAttribute('aria-pressed', 'true');
  await type('bob');
  await click(screen.getByRole('button', { name: 'Add Bobby' }));
  expect(add.mock.calls[0][0]).toContain('/api/attendees');
  expect(JSON.parse(add.mock.calls[0][1].body)).toEqual({ tournament: 'octagon', event: 'ultimate-singles', playerId: '7', gamerTag: 'Bobby' });
  expect(latestNotice()).toMatchObject({ tone: 'ok', text: 'Added Bobby to Ultimate Singles' });
  expect(onAdded).toHaveBeenCalled();
  // Shown as registered until the search is run again.
  expect(screen.queryByRole('button', { name: 'Add Bobby' })).not.toBeInTheDocument();

  await click(eventButton(/Redemption Bracket/));
  await click(screen.getByRole('button', { name: 'Add Bobo' }));
  expect(JSON.parse(add.mock.calls[1][1].body)).toMatchObject({ event: 'redemption-bracket', playerId: '9', prefix: 'PDX' });
});

test('adds to redemption once the main bracket has started', async () => {
  renderAdd([{ ...singles, started: true }, redemption]);
  expect(eventButton(/Ultimate Singles \(started\)/)).toBeDisabled();
  expect(eventButton(/Redemption Bracket/)).toHaveAttribute('aria-pressed', 'true');
  await type('bob');
  await click(screen.getByRole('button', { name: 'Add Bobby' }));
  expect(JSON.parse(add.mock.calls[0][1].body).event).toBe('redemption-bracket');
});

test('adds a player without a start.gg account, by the tag typed', async () => {
  renderAdd();
  await type(' New Guy ');
  const guest = screen.getByRole('button', { name: 'Add New Guy without a start.gg account' });
  // Offered last, after everyone start.gg found.
  const rows = within(screen.getByRole('list', { name: 'Players found' })).getAllByRole('listitem');
  expect(rows[rows.length - 1]).toContainElement(guest);
  await click(guest);
  expect(JSON.parse(add.mock.calls[0][1].body)).toEqual({ tournament: 'octagon', event: 'ultimate-singles', gamerTag: 'New Guy' });
  expect(screen.getByRole('searchbox', { name: 'Add a player' })).toHaveValue('');
});

test('offers to add by tag even while searching, or when no one is found', async () => {
  search.mockImplementation(async () => ok({ players: [] }));
  renderAdd();
  fireEvent.change(screen.getByRole('searchbox', { name: 'Add a player' }), { target: { value: 'Zed' } });
  expect(screen.getByRole('button', { name: 'Add Zed without a start.gg account' })).toBeInTheDocument();
  await tick(SEARCH_DELAY_MS);
  expect(screen.getByText(/No one on start.gg is named “Zed”/)).toBeInTheDocument();
  expect(screen.getByRole('button', { name: 'Add Zed without a start.gg account' })).toBeInTheDocument();
});

test('explains why a player was not added', async () => {
  add.mockImplementation(async () => fail(409, 'someone named Alice is already registered'));
  renderAdd();
  await type('alice');
  await click(screen.getByRole('button', { name: 'Add alice without a start.gg account' }));
  expect(latestNotice()).toMatchObject({ tone: 'error', text: expect.stringMatching(/alice not added: someone named Alice is already registered/) });
  expect(screen.getByRole('searchbox', { name: 'Add a player' })).toHaveValue('alice'); // kept, to fix
  expect(onAdded).not.toHaveBeenCalled();
});

test("can't add without a start.gg login, but can still search", async () => {
  renderAdd([singles, redemption], false);
  await type('bob');
  expect(screen.getByRole('button', { name: 'Add Bobby' })).toBeDisabled();
  expect(screen.getByRole('button', { name: 'Add bob without a start.gg account' })).toBeDisabled();
});

test('ignores an older search that answers late', async () => {
  let answer: (v: any) => void = () => {};
  search.mockImplementationOnce(() => new Promise(r => { answer = r; }));
  renderAdd();
  await type('alice');
  await type('bob');
  await act(async () => { answer(ok({ players: [player('1', 'Alice')] })); });
  expect(screen.queryByText('Alice')).not.toBeInTheDocument();
  expect(screen.getByText('Bobby')).toBeInTheDocument();
});

test('says when every event has started', () => {
  renderAdd([{ ...singles, started: true }, { ...redemption, started: true }]);
  expect(screen.getByText(/Every event has started/)).toBeInTheDocument();
  expect(screen.queryByRole('searchbox')).not.toBeInTheDocument();
});

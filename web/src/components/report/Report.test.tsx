import React from 'react';
import { act, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { Report } from './Report';
import { FOLLOW_UP_MS, REFRESH_MS } from './useSets';
import { MIN_SPIN_MS } from './SetList';
import { setTournament } from '../../utils/tournament';
import { Set } from '../../types';

const makeSet = (id: number, p1: string, p2: string, more: Partial<Set> = {}): Set => ({
  id, player1: { name: p1, id: id * 10 }, player2: { name: p2, id: id * 10 + 1 },
  round: 'WR1', state: 2, entrant1: id * 100, entrant2: id * 100 + 1, isRedemption: false, ...more,
});
const alice = makeSet(1, 'Alice', 'Bob');
const carol = makeSet(2, 'Carol', 'Dan', { state: 1 });

const ok = (body: any) => ({ ok: true, json: async () => body });
const originalFetch = global.fetch;
let getSets: jest.Mock;
let report: jest.Mock;
let start: jest.Mock;
let startBracket: jest.Mock;
let hidden = false;

const renderReport = (url = '/report') =>
  render(<MemoryRouter initialEntries={[url]}><Report /></MemoryRouter>);
const options = () => Array.from(document.querySelectorAll('.list-search-item')).map(e => e.textContent);
const tick = (ms: number) => act(async () => { jest.advanceTimersByTime(ms); });
const setHidden = (value: boolean) => act(async () => {
  hidden = value;
  document.dispatchEvent(new Event('visibilitychange'));
});

beforeEach(() => {
  jest.useFakeTimers();
  localStorage.clear();
  hidden = false;
  Object.defineProperty(document, 'hidden', { configurable: true, get: () => hidden });
  getSets = jest.fn().mockResolvedValue(ok({ sets: [alice, carol] }));
  report = jest.fn().mockResolvedValue(ok({}));
  start = jest.fn().mockResolvedValue(ok({}));
  startBracket = jest.fn().mockResolvedValue(ok({}));
  global.fetch = jest.fn((url: any, init?: any) => {
    if (String(url).includes('/api/characters')) return Promise.resolve(ok({ characters: [] }));
    if (String(url).includes('/api/sets/start')) return start(url, init);
    if (String(url).includes('/api/brackets/start')) return startBracket(url, init);
    return String(url).includes('/api/sets/report') ? report(url, init) : getSets(url, init);
  }) as any;
});

afterEach(() => {
  jest.useRealTimers();
  global.fetch = originalFetch;
  delete (document as any).hidden;
});

test('loads the page with one request for sets', async () => {
  renderReport();
  await screen.findByText('Ready to Call (1)');
  expect(options()).toEqual(['Alice vs Bob (WR1)', 'Carol vs Dan (WR1)']);
  expect(getSets).toHaveBeenCalledTimes(1);
});

test('keeps the list up to date while visible', async () => {
  renderReport();
  await tick(0);
  getSets.mockResolvedValue(ok({ sets: [carol] }));
  await tick(REFRESH_MS);
  expect(options()).toEqual(['Carol vs Dan (WR1)']);

  await setHidden(true);
  const calls = getSets.mock.calls.length;
  await tick(10 * REFRESH_MS);
  expect(getSets).toHaveBeenCalledTimes(calls);

  await setHidden(false);
  expect(getSets).toHaveBeenCalledTimes(calls + 1);
});

test('a failed refresh keeps the list and says so', async () => {
  renderReport();
  await tick(0);
  getSets.mockRejectedValueOnce(new TypeError('offline'));
  await tick(REFRESH_MS);
  expect(screen.getByText(/may be out of date/)).toBeInTheDocument();
  expect(options()).toHaveLength(2);

  await tick(REFRESH_MS);
  expect(screen.queryByText(/may be out of date/)).not.toBeInTheDocument();
});

test('gives up on a request that hangs', async () => {
  getSets.mockImplementationOnce((_, { signal }) =>
    new Promise((_, reject) => signal.addEventListener('abort', () => reject(new Error('aborted')))));
  renderReport();
  await tick(15_000);
  expect(screen.getByText(/can't reach the server/i)).toBeInTheDocument();
  await tick(REFRESH_MS);
  expect(options()).toHaveLength(2);
});

test('a refresh keeps the highlighted set and the search', async () => {
  renderReport();
  await tick(0);
  const search = screen.getByPlaceholderText('Search players...');
  fireEvent.keyDown(search, { key: 'ArrowDown' });
  getSets.mockResolvedValue(ok({ sets: [makeSet(3, 'Eve', 'Frank'), alice, carol] }));
  await tick(REFRESH_MS);
  expect(document.querySelector('.selected')).toHaveTextContent('Carol vs Dan');

  fireEvent.change(search, { target: { value: 'ali' } });
  await tick(REFRESH_MS);
  expect(options()).toEqual(['Alice vs Bob (WR1)']);
});

// Regression: reloading /report?set=1 showed the list.
test('opens the set in the URL', async () => {
  renderReport('/report?set=1');
  await tick(0);
  expect(screen.getByText('0 - 0')).toBeInTheDocument();
  expect(screen.getAllByText('Alice').length).toBeGreaterThan(0);
});

test('explains when the set in the URL is gone', async () => {
  renderReport('/report?set=99');
  await tick(0);
  expect(screen.getByText(/no longer open/)).toBeInTheDocument();
  expect(options()).toHaveLength(2);
});

test('refreshes do not disturb a set being entered', async () => {
  renderReport('/report?set=1');
  await tick(0);
  fireEvent.keyDown(window, { key: 'j' });
  getSets.mockResolvedValue(ok({ sets: [carol] }));
  await tick(REFRESH_MS);
  expect(screen.getByText('1 - 0')).toBeInTheDocument();
  expect(screen.getByText(/no longer open on start.gg/)).toBeInTheDocument();
});

test('a reported set leaves the list at once and stays gone', async () => {
  renderReport('/report?set=1');
  await tick(0);
  let finishRefresh: (r: any) => void = () => {};
  getSets.mockImplementationOnce(() => new Promise(resolve => { finishRefresh = resolve; }));
  fireEvent.keyDown(window, { key: 'j' });
  fireEvent.keyDown(window, { key: 'j' });
  fireEvent.keyDown(window, { key: 'Enter' });
  await waitFor(() => expect(options()).toEqual(['Carol vs Dan (WR1)']));
  expect(screen.queryByText(/Reported/)).not.toBeInTheDocument();

  // A list from before the report still has it.
  await act(async () => finishRefresh(ok({ sets: [alice, carol] })));
  expect(options()).toEqual(['Carol vs Dan (WR1)']);

  // start.gg may show the next set only a moment later, so look again soon.
  const calls = getSets.mock.calls.length;
  await tick(FOLLOW_UP_MS);
  expect(getSets.mock.calls.length).toBeGreaterThan(calls);
});

describe('calling sets', () => {
  const sidebar = () => screen.getByRole('heading', { name: /Ready to Call/ }).parentElement!;
  const callButton = () => within(sidebar()).getByRole('button', { name: 'Call Carol vs Dan' });

  test('moves a set to in progress at once and tells start.gg', async () => {
    renderReport();
    await tick(0);
    expect(screen.getByText('In Progress (1)')).toBeInTheDocument(); // Alice vs Bob
    await act(async () => { fireEvent.click(callButton()); });
    expect(JSON.parse(start.mock.calls[0][1].body)).toEqual({ setId: 2, entrant1: 200, entrant2: 201 });
    expect(screen.getByText('Ready to Call')).toBeInTheDocument();
    expect(screen.getByText('In Progress (2)')).toBeInTheDocument();
    expect(screen.getByText('No sets ready')).toBeInTheDocument();

    // Until start.gg shows it started, refreshes don't put it back.
    await tick(REFRESH_MS);
    expect(screen.getByText('In Progress (2)')).toBeInTheDocument();
  });

  test('puts the set back and says why when calling fails', async () => {
    start.mockResolvedValueOnce({ ok: false, json: async () => ({ error: 'this set has already been reported' }) });
    renderReport();
    await tick(0);
    await act(async () => { fireEvent.click(callButton()); });
    expect(screen.getByRole('status')).toHaveTextContent('Carol vs Dan not started: this set has already been reported');
    expect(screen.getByText('Ready to Call (1)')).toBeInTheDocument();
  });

  test('lists queued sets as ready', async () => {
    getSets.mockResolvedValue(ok({ sets: [makeSet(3, 'Eve', 'Fay', { state: 7 })] }));
    renderReport();
    await tick(0);
    expect(within(sidebar()).getByRole('button', { name: 'Call Eve vs Fay' })).toBeInTheDocument();
  });

  test('opens a set from the sidebar to report it', async () => {
    renderReport();
    await tick(0);
    fireEvent.click(within(sidebar()).getByText('Carol vs Dan'));
    expect(await screen.findByRole('button', { name: '← Back' })).toBeInTheDocument();
    expect(screen.queryByText(/Ready to Call/)).not.toBeInTheDocument();
    expect(start).not.toHaveBeenCalled();
  });
});

test('ignores a slow answer for the previous tournament', async () => {
  let finishOld: (r: any) => void = () => {};
  getSets.mockImplementationOnce(() => new Promise(resolve => { finishOld = resolve; }));
  renderReport();
  getSets.mockResolvedValue(ok({ sets: [carol] }));
  await act(async () => setTournament('other'));
  await act(async () => finishOld(ok({ sets: [alice] })));
  expect(options()).toEqual(['Carol vs Dan (WR1)']);
});

test('shows warnings, redemption rounds and every ready set', async () => {
  const many = Array.from({ length: 16 }, (_, i) => makeSet(i + 1, `P${i}`, `Q${i}`, { state: 1, isRedemption: true }));
  getSets.mockResolvedValue(ok({ sets: many, warning: "Couldn't load the Ultimate Singles sets" }));
  renderReport();
  await tick(0);
  expect(screen.getByText(/Couldn't load the Ultimate Singles sets/)).toBeInTheDocument();
  expect(screen.getAllByText('Redemption WR1')).toHaveLength(16);
});

describe('refresh button', () => {
  const button = () => screen.getByRole('button', { name: /Refresh/ });

  test('spins until the new list arrives, and long enough to be seen', async () => {
    renderReport();
    await tick(0);
    expect(button()).toHaveTextContent('Refresh');

    let finish: (r: any) => void = () => {};
    getSets.mockImplementationOnce(() => new Promise(resolve => { finish = resolve; }));
    fireEvent.click(button());
    expect(button()).toHaveTextContent('Refreshing');
    expect(button()).toHaveAttribute('aria-busy', 'true');

    await tick(MIN_SPIN_MS);
    expect(button()).toHaveTextContent('Refreshing'); // still waiting for start.gg
    await act(async () => finish(ok({ sets: [carol] })));
    expect(button()).not.toHaveTextContent('Refreshing');
    expect(options()).toEqual(['Carol vs Dan (WR1)']);
  });

  test('a quick answer still shows the spinner briefly', async () => {
    renderReport();
    await tick(0);
    fireEvent.click(button());
    await tick(0);
    expect(button()).toHaveTextContent('Refreshing');
    await tick(MIN_SPIN_MS);
    expect(button()).not.toHaveTextContent('Refreshing');
  });

  test('automatic refreshes do not spin, and the button works during one', async () => {
    renderReport();
    await tick(0);
    getSets.mockImplementationOnce(() => new Promise(() => {}));
    await tick(REFRESH_MS);
    expect(button()).toHaveTextContent('Refresh');
    expect(button()).not.toHaveTextContent('Refreshing');
    expect(button()).toBeEnabled();
    const calls = getSets.mock.calls.length;
    fireEvent.click(button());
    expect(getSets.mock.calls.length).toBe(calls + 1);
  });
});

test('says when start.gg is still setting up a bracket', async () => {
  getSets.mockResolvedValue(ok({ sets: [], building: ['Redemption Bracket'] }));
  renderReport();
  await tick(0);
  expect(screen.getByText(/start.gg is still setting up the Redemption Bracket/)).toBeInTheDocument();
  getSets.mockResolvedValue(ok({ sets: [carol] }));
  await tick(REFRESH_MS);
  expect(screen.queryByText(/still setting up/)).not.toBeInTheDocument();
});

describe('starting a bracket', () => {
  const redemption = { event: 'redemption-bracket', title: 'Redemption Bracket' };
  const button = () => screen.getByRole('button', { name: 'Start Redemption Bracket' });

  test('starts it after asking, and stops offering once started', async () => {
    getSets.mockResolvedValue(ok({ sets: [alice], startable: [redemption] }));
    const confirm = jest.spyOn(window, 'confirm').mockReturnValueOnce(false).mockReturnValueOnce(true);
    renderReport();
    await tick(0);
    expect(screen.getByText("The Redemption Bracket bracket hasn't started yet.")).toBeInTheDocument();

    await act(async () => { fireEvent.click(button()); });
    expect(startBracket).not.toHaveBeenCalled();

    getSets.mockResolvedValue(ok({ sets: [alice, carol] }));
    await act(async () => { fireEvent.click(button()); });
    expect(confirm).toHaveBeenLastCalledWith(expect.stringContaining('Start the Redemption Bracket bracket on start.gg?'));
    expect(JSON.parse(startBracket.mock.calls[0][1].body)).toEqual({ tournament: 'octagon', event: 'redemption-bracket' });
    await tick(0);
    expect(screen.queryByRole('button', { name: 'Start Redemption Bracket' })).not.toBeInTheDocument();
    expect(screen.getByText('Ready to Call (1)')).toBeInTheDocument();
    confirm.mockRestore();
  });

  test('says why it could not start', async () => {
    getSets.mockResolvedValue(ok({ sets: [], startable: [redemption] }));
    startBracket.mockResolvedValueOnce({ ok: false, json: async () => ({ error: "the website's start.gg login has expired" }) });
    const confirm = jest.spyOn(window, 'confirm').mockReturnValue(true);
    renderReport();
    await tick(0);
    await act(async () => { fireEvent.click(button()); });
    expect(screen.getByRole('status')).toHaveTextContent("Redemption Bracket not started: the website's start.gg login has expired");
    expect(button()).toBeEnabled();
    confirm.mockRestore();
  });
});

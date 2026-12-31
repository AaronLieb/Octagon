import type { Mock } from 'vitest';
import React from 'react';
import { act, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { Report } from './Report';
import { FOLLOW_UP_MS, REFRESH_MS, SETTING_UP_MS } from './useSets';
import { BUSY_NOTICE, elapsed } from './SetList';
import { setTournament } from '../../utils/tournament';
import { Set } from '../../types';
import { fourPlayers, p as bracketPlayer, set as bracketSet } from './bracket/fixtures';
import { latestNotice, notices } from '../../utils/notifications';

const makeSet = (id: number, p1: string, p2: string, more: Partial<Set> = {}): Set => ({
  id, player1: { name: p1, id: id * 10 }, player2: { name: p2, id: id * 10 + 1 },
  round: 'WR1', state: 2, entrant1: id * 100, entrant2: id * 100 + 1, isRedemption: false, event: 'ultimate-singles', ...more,
});
const alice = makeSet(1, 'Alice', 'Bob');
const carol = makeSet(2, 'Carol', 'Dan', { state: 1 });

const ok = (body: any) => ({ ok: true, json: async () => body });
const originalFetch = global.fetch;
let getSets: Mock;
let report: Mock;
let start: Mock;
let startBracket: Mock;
let savedGames: Mock;
let assignStream: Mock;
let results: Mock;
let hidden = false;

const renderReport = (url = '/report') =>
  render(<MemoryRouter initialEntries={[url]}><Report /></MemoryRouter>);
const options = () => Array.from(document.querySelectorAll('.set-card-main')).map(e => e.getAttribute('aria-label')!.replace(/^Report /, ''));
const column = (name: RegExp) => screen.getByRole('region', { name });
const count = (name: RegExp) => within(column(name)).getByRole('heading').querySelector('.count')!.textContent;
const tick = (ms: number) => act(async () => { vi.advanceTimersByTime(ms); });
const setHidden = (value: boolean) => act(async () => {
  hidden = value;
  document.dispatchEvent(new Event('visibilitychange'));
});

beforeEach(() => {
  vi.useFakeTimers();
  localStorage.clear();
  hidden = false;
  Object.defineProperty(document, 'hidden', { configurable: true, get: () => hidden });
  getSets = vi.fn().mockResolvedValue(ok({ sets: [alice, carol] }));
  report = vi.fn().mockResolvedValue(ok({}));
  start = vi.fn().mockResolvedValue(ok({}));
  startBracket = vi.fn().mockResolvedValue(ok({}));
  savedGames = vi.fn().mockResolvedValue(ok({ games: [] }));
  results = vi.fn().mockResolvedValue(ok({ started: true, finished: false, standings: [] }));
  assignStream = vi.fn().mockResolvedValue(ok({}));
  global.fetch = vi.fn((url: any, init?: any) => {
    if (String(url).includes('/api/characters')) return Promise.resolve(ok({ characters: [] }));
    if (String(url).includes('/api/results')) return results(url, init);
    if (String(url).includes('/api/sets/start')) return start(url, init);
    if (String(url).includes('/api/brackets/start')) return startBracket(url, init);
    if (String(url).includes('/api/sets/stream')) return assignStream(url, init);
    if (/\/api\/sets\/\d+\/games/.test(String(url))) return savedGames(url, init);
    return String(url).includes('/api/sets/report') ? report(url, init) : getSets(url, init);
  }) as any;
});

afterEach(() => {
  vi.useRealTimers();
  global.fetch = originalFetch;
  delete (document as any).hidden;
});

test('loads the page with one request for sets', async () => {
  renderReport();
  await screen.findByRole('heading', { name: /Ready to call/ });
  expect(options()).toEqual(['Carol vs Dan', 'Alice vs Bob']);
  expect(count(/Ready to call/)).toBe('1');
  expect(count(/In progress/)).toBe('1');
  expect(getSets).toHaveBeenCalledTimes(1);
});

test('opened again, shows the sets it last loaded, as old as they are, while it loads the latest', async () => {
  const { unmount } = renderReport();
  await tick(0);
  unmount();
  getSets.mockReturnValue(new Promise(() => {})); // start.gg slow
  await tick(20_000);
  renderReport();
  expect(options()).toEqual(['Carol vs Dan', 'Alice vs Bob']);
  expect(document.querySelector('.updated-at')).toHaveTextContent('20s ago');
});

test('keeps the list up to date while visible', async () => {
  renderReport();
  await tick(0);
  getSets.mockResolvedValue(ok({ sets: [carol] }));
  await tick(REFRESH_MS);
  expect(options()).toEqual(['Carol vs Dan']);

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
  const search = screen.getByRole('searchbox', { name: 'Search players' });
  expect(document.querySelector('.highlighted')).toBeNull();
  fireEvent.keyDown(search, { key: 'ArrowDown' });
  getSets.mockResolvedValue(ok({ sets: [makeSet(3, 'Eve', 'Frank', { state: 1 }), alice, carol] }));
  await tick(REFRESH_MS);
  expect(document.querySelector('.highlighted')).toHaveTextContent('Carol');

  fireEvent.change(search, { target: { value: 'ali' } });
  await tick(REFRESH_MS);
  expect(options()).toEqual(['Alice vs Bob']);
  expect(within(column(/Ready to call/)).getByText('No matching sets')).toBeInTheDocument();
});

test('searching highlights the first match, Enter opens it and Escape clears', async () => {
  renderReport();
  await tick(0);
  const search = screen.getByRole('searchbox', { name: 'Search players' });
  fireEvent.change(search, { target: { value: 'bob' } });
  expect(document.querySelector('.highlighted')).toHaveTextContent('Alice');
  fireEvent.keyDown(search, { key: 'Escape' });
  expect(search).toHaveValue('');
  expect(options()).toHaveLength(2);

  fireEvent.change(search, { target: { value: 'dan' } });
  fireEvent.keyDown(search, { key: 'Enter' });
  expect(await screen.findByRole('button', { name: '← Back' })).toBeInTheDocument();
});

test('opens the set in the URL', async () => {
  renderReport('/report?set=1');
  await tick(0);
  expect(screen.getByText('0 - 0')).toBeInTheDocument();
  expect(screen.getAllByText('Alice').length).toBeGreaterThan(0);
});

test('explains when the set in the URL is gone, until dismissed', async () => {
  renderReport('/report?set=99');
  await tick(0);
  expect(screen.getByRole('status')).toHaveTextContent(/no longer open/);
  expect(options()).toHaveLength(2);
  fireEvent.click(screen.getByRole('button', { name: 'Dismiss' }));
  expect(screen.queryByRole('status')).not.toBeInTheDocument();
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
  await waitFor(() => expect(options()).toEqual(['Carol vs Dan']));
  expect(screen.queryByText(/Reported/)).not.toBeInTheDocument();

  // A list from before the report still has it.
  await act(async () => finishRefresh(ok({ sets: [alice, carol] })));
  expect(options()).toEqual(['Carol vs Dan']);

  // start.gg may show the next set only a moment later, so look again soon.
  const calls = getSets.mock.calls.length;
  await tick(FOLLOW_UP_MS);
  expect(getSets.mock.calls.length).toBeGreaterThan(calls);
});

test('the Show completed switch shows its state and adds a Completed column', async () => {
  renderReport();
  await screen.findByRole('heading', { name: /Ready to call/ });
  const toggle = screen.getByRole('switch', { name: 'Show completed' });
  expect(toggle).not.toBeChecked();
  expect(toggle.closest('label')).not.toHaveClass('on');
  expect(screen.queryByRole('region', { name: /Completed/ })).not.toBeInTheDocument();

  const done = makeSet(3, 'Eve', 'Fay', { state: 3 });
  getSets.mockResolvedValue(ok({ sets: [alice, carol, done] }));
  fireEvent.click(toggle);
  await tick(0);
  expect(toggle).toBeChecked();
  expect(toggle.closest('label')).toHaveClass('on');
  expect(String(getSets.mock.calls.at(-1)![0])).toContain('includeCompleted=true');
  expect(count(/Completed/)).toBe('1');

  fireEvent.click(toggle);
  await tick(0);
  expect(toggle).not.toBeChecked();
  expect(screen.queryByRole('region', { name: /Completed/ })).not.toBeInTheDocument();
});

describe('keys and Needs you', () => {
  const key = (k: string, more: KeyboardEventInit = {}) => fireEvent.keyDown(document.activeElement ?? document.body, { key: k, ...more });

  test('j highlights the first set, and C calls it from its Call button, which shows the key', async () => {
    renderReport();
    await tick(0);
    const call = () => within(column(/Ready to call/)).getByRole('button', { name: 'Call Carol vs Dan' });
    expect(call()).toHaveTextContent(/^Call$/);
    key('j');
    expect(call()).toHaveTextContent(/^CallC$/);
    await act(async () => { key('c'); });
    expect(JSON.parse(start.mock.calls[0][1].body)).toEqual({ setId: 2, entrant1: 200, entrant2: 201 });
  });

  test('k highlights a set in progress, and Enter opens it to report, as its card shows', async () => {
    renderReport();
    await tick(0);
    const playingCard = () => within(column(/In progress/)).getByRole('button', { name: 'Report Alice vs Bob' });
    expect(playingCard()).not.toHaveTextContent('Enter');
    key('j');
    key('j');
    expect(playingCard()).toHaveTextContent('Enter');
    key('Enter');
    expect(await screen.findByRole('heading', { name: /WR1/ })).toBeInTheDocument();
  });

  test('Enter on a focused button presses that button, not the highlighted set', async () => {
    renderReport();
    await tick(0);
    key('j');
    const playing = within(column(/In progress/)).getByRole('button', { name: 'Report Alice vs Bob' });
    act(() => playing.focus());
    key('Enter');
    expect(screen.getByRole('region', { name: /Ready to call/ })).toBeInTheDocument();
  });

  test('keys do nothing while typing in the search, and C is not shown then', async () => {
    renderReport();
    await tick(0);
    const search = screen.getByRole('searchbox', { name: 'Search players' });
    act(() => search.focus());
    fireEvent.change(search, { target: { value: 'car' } });
    expect(within(column(/Ready to call/)).getByRole('button', { name: 'Call Carol vs Dan' })).toHaveTextContent(/^Call$/);
    fireEvent.keyDown(search, { key: 'c' });
    expect(start).not.toHaveBeenCalled();
  });

  test('Esc on an empty search leaves it', async () => {
    renderReport();
    await tick(0);
    const search = screen.getByRole('searchbox', { name: 'Search players' });
    act(() => search.focus());
    expect(search).toHaveFocus();
    fireEvent.keyDown(search, { key: 'Escape' });
    expect(search).not.toHaveFocus();
  });

  test('leaves a set waiting to be reported, even one running long, to In progress', async () => {
    const long = makeSet(3, 'Eve', 'Fay', { startedAt: new Date(Date.now() - 27 * 60_000).toISOString() });
    getSets.mockResolvedValue(ok({ sets: [alice, carol, long] }));
    renderReport();
    await tick(0);
    expect(screen.queryByRole('region', { name: /Needs you/ })).not.toBeInTheDocument();
    expect(within(column(/In progress/)).getByText('27 min')).toHaveClass('long');
  });

  test('lists a bracket to start, which N reaches', async () => {
    getSets.mockResolvedValue(ok({ sets: [], startable: [{ event: 'redemption-bracket', title: 'Redemption Bracket' }] }));
    renderReport();
    await tick(0);
    const needs = screen.getByRole('region', { name: /Needs you/ });
    expect(within(needs).getByRole('heading')).toHaveTextContent('Needs you 1');
    key('n');
    expect(within(needs).getByRole('button', { name: 'Start bracket' })).toHaveFocus();
  });

  test('has nothing to show when nothing needs the TO', async () => {
    renderReport();
    await tick(0);
    expect(screen.queryByRole('region', { name: /Needs you/ })).not.toBeInTheDocument();
  });
});

describe('calling sets', () => {
  const sidebar = () => column(/Ready to call/);
  const callButton = () => within(sidebar()).getByRole('button', { name: 'Call Carol vs Dan' });

  test('moves a set to in progress once start.gg has it', async () => {
    renderReport();
    await tick(0);
    expect(count(/In progress/)).toBe('1'); // Alice vs Bob
    await act(async () => { fireEvent.click(callButton()); });
    expect(JSON.parse(start.mock.calls[0][1].body)).toEqual({ setId: 2, entrant1: 200, entrant2: 201 });
    expect(count(/Ready to call/)).toBe('0');
    expect(count(/In progress/)).toBe('2');
    expect(within(sidebar()).getByText('Nothing to call right now')).toBeInTheDocument();
    // start.gg hasn't said when yet, so it's from when it was called.
    expect(within(column(/In progress/)).getByText('just now')).toBeInTheDocument();

    // Until start.gg shows it started, refreshes don't put it back.
    await tick(REFRESH_MS);
    expect(count(/In progress/)).toBe('2');
  });

  test('puts the set back and says why when calling fails', async () => {
    start.mockResolvedValueOnce({ ok: false, json: async () => ({ error: 'this set has already been reported' }) });
    renderReport();
    await tick(0);
    await act(async () => { fireEvent.click(callButton()); });
    expect(latestNotice()).toMatchObject({ tone: 'error', text: 'Carol vs Dan not called: this set has already been reported' });
    expect(count(/Ready to call/)).toBe('1');
  });

  test('shows the call on its way until start.gg has it, and sends it once', async () => {
    let answer: (v: any) => void = () => {};
    start.mockReturnValueOnce(new Promise(resolve => { answer = resolve; }));
    renderReport();
    await tick(0);
    await act(async () => { fireEvent.click(callButton()); });
    expect(callButton()).toBeDisabled();
    expect(callButton()).toHaveTextContent('Calling…');
    expect(count(/Ready to call/)).toBe('1');
    await act(async () => { fireEvent.click(callButton()); });
    expect(start).toHaveBeenCalledTimes(1);
    await act(async () => { answer(ok({})); });
    expect(count(/Ready to call/)).toBe('0');
    expect(count(/In progress/)).toBe('2');
  });

  test('says a call is queued while start.gg is busy, and notifies once that the list may be behind', async () => {
    getSets.mockResolvedValue(ok({ sets: [alice, carol], busy: true }));
    start.mockReturnValueOnce(new Promise(() => {}));
    renderReport();
    await tick(0);
    expect(latestNotice()).toMatchObject({ tone: 'warn', text: BUSY_NOTICE });
    expect(screen.queryByText(/start.gg is limiting/)).not.toBeInTheDocument();
    await act(async () => { fireEvent.click(callButton()); });
    expect(callButton()).toHaveTextContent('Queued');
    await tick(REFRESH_MS);
    expect(notices().filter(n => n.text === BUSY_NOTICE)).toHaveLength(1);
  });

  test('says it again when start.gg limits requests again, but not straight away', async () => {
    getSets.mockResolvedValue(ok({ sets: [alice, carol], busy: true }));
    renderReport();
    await tick(0);
    getSets.mockResolvedValue(ok({ sets: [alice, carol] }));
    await tick(REFRESH_MS);
    getSets.mockResolvedValue(ok({ sets: [alice, carol], busy: true }));
    await tick(REFRESH_MS);
    expect(notices().filter(n => n.text === BUSY_NOTICE)).toHaveLength(1);
    getSets.mockResolvedValue(ok({ sets: [alice, carol] }));
    await tick(3 * 60_000);
    getSets.mockResolvedValue(ok({ sets: [alice, carol], busy: true }));
    await tick(REFRESH_MS);
    expect(notices().filter(n => n.text === BUSY_NOTICE)).toHaveLength(2);
  });

  test('sets start.gg gave a while ago show as old as they are', async () => {
    const at = new Date(Date.now() - 90_000).toISOString();
    getSets.mockResolvedValue(ok({ sets: [alice, carol], fetchedAt: at }));
    renderReport();
    await tick(0);
    expect(document.querySelector('.updated-at')).toHaveTextContent('1 min ago');
  });

  test('lists queued sets as ready', async () => {
    getSets.mockResolvedValue(ok({ sets: [makeSet(3, 'Eve', 'Fay', { state: 7 })] }));
    renderReport();
    await tick(0);
    expect(within(sidebar()).getByRole('button', { name: 'Call Eve vs Fay' })).toBeInTheDocument();
  });

  test('calls a set from its report, once', async () => {
    renderReport();
    await tick(0);
    fireEvent.click(within(sidebar()).getByRole('button', { name: 'Report Carol vs Dan' }));
    const call = await screen.findByRole('button', { name: 'Call Carol vs Dan' });
    await act(async () => { fireEvent.click(call); });
    expect(JSON.parse(start.mock.calls[0][1].body)).toEqual({ setId: 2, entrant1: 200, entrant2: 201 });
    expect(screen.queryByRole('button', { name: 'Call Carol vs Dan' })).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: '← Back' })).toBeInTheDocument();
  });

  test("doesn't offer to call a set already in progress", async () => {
    renderReport();
    await tick(0);
    fireEvent.click(within(column(/In progress/)).getByRole('button', { name: 'Report Alice vs Bob' }));
    await screen.findByRole('button', { name: '← Back' });
    expect(screen.queryByRole('button', { name: 'Call Alice vs Bob' })).not.toBeInTheDocument();
  });

  test('says why calling from a report failed, and offers it again', async () => {
    start.mockResolvedValueOnce({ ok: false, json: async () => ({ error: 'this set has already been reported' }) });
    renderReport();
    await tick(0);
    fireEvent.click(within(sidebar()).getByRole('button', { name: 'Report Carol vs Dan' }));
    await act(async () => { fireEvent.click(await screen.findByRole('button', { name: 'Call Carol vs Dan' })); });
    expect(latestNotice()?.text).toMatch(/not called: this set has already been reported/);
    expect(screen.getByRole('button', { name: 'Call Carol vs Dan' })).toBeEnabled();
  });

  test('opens a set from the sidebar to report it', async () => {
    renderReport();
    await tick(0);
    fireEvent.click(within(sidebar()).getByRole('button', { name: 'Report Carol vs Dan' }));
    expect(await screen.findByRole('button', { name: '← Back' })).toBeInTheDocument();
    expect(screen.queryByText(/Ready to call/)).not.toBeInTheDocument();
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
  expect(options()).toEqual(['Carol vs Dan']);
});

test('shows warnings, redemption rounds and every ready set', async () => {
  const many = Array.from({ length: 16 }, (_, i) => makeSet(i + 1, `P${i}`, `Q${i}`, { state: 1, isRedemption: true, event: 'redemption-bracket' }));
  getSets.mockResolvedValue(ok({ sets: many, warning: "Couldn't load the Ultimate Singles sets" }));
  renderReport();
  await tick(0);
  expect(screen.getByText(/Couldn't load the Ultimate Singles sets/)).toBeInTheDocument();
  expect(within(column(/Ready to call/)).getAllByText('Redemption')).toHaveLength(16);
  expect(within(column(/Ready to call/)).getAllByText('WR1')).toHaveLength(16);
});

test('says when start.gg is still setting up a bracket', async () => {
  getSets.mockResolvedValue(ok({ sets: [], building: ['Redemption Bracket'] }));
  renderReport();
  await tick(0);
  expect(screen.getByText(/Setting up/)).toHaveTextContent('Setting up Redemption Bracket…');
  expect(document.querySelector('.spinner')).toBeInTheDocument();
  expect(screen.queryByText(/No open sets/)).not.toBeInTheDocument();
  getSets.mockResolvedValue(ok({ sets: [carol] }));
  await tick(REFRESH_MS);
  expect(screen.queryByText(/Setting up/)).not.toBeInTheDocument();
});

test('says when there is nothing to report', async () => {
  getSets.mockResolvedValue(ok({ sets: [] }));
  renderReport();
  await tick(0);
  expect(screen.getByText(/No open sets/)).toBeInTheDocument();
});

describe('starting a bracket', () => {
  const redemption = { event: 'redemption-bracket', title: 'Redemption Bracket' };
  // Above the lists when nothing is open, and quietly below them while sets are going.
  const brackets = () => screen.queryByRole('region', { name: /Needs you/ }) ?? screen.getByLabelText('Brackets');
  const button = (name: string) => within(brackets()).getByRole('button', { name });

  test('asks on the page before starting, and stops offering once started', async () => {
    getSets.mockResolvedValue(ok({ sets: [alice], startable: [redemption] }));
    const confirm = vi.spyOn(window, 'confirm');
    renderReport();
    await tick(0);
    expect(brackets()).toHaveTextContent("Redemption Bracket hasn't started");
    expect(within(brackets()).getByRole('link', { name: 'Who to offer it to' })).toHaveAttribute('href', '/attendees?view=offer');

    fireEvent.click(button('Start bracket'));
    expect(brackets()).toHaveTextContent("Start Redemption Bracket on start.gg? Seeding can't be changed after.");
    fireEvent.click(button('Cancel'));
    expect(startBracket).not.toHaveBeenCalled();

    getSets.mockResolvedValue(ok({ sets: [alice, { ...carol, isRedemption: true, event: 'redemption-bracket' }] }));
    fireEvent.click(button('Start bracket'));
    await act(async () => { fireEvent.click(button('Start now')); });
    expect(JSON.parse(startBracket.mock.calls[0][1].body)).toEqual({ tournament: 'octagon', event: 'redemption-bracket' });
    await tick(0);
    expect(screen.queryByRole('button', { name: 'Start bracket' })).not.toBeInTheDocument();
    expect(screen.queryByText(/Setting up/)).not.toBeInTheDocument();
    expect(count(/Ready to call/)).toBe('1');
    expect(confirm).not.toHaveBeenCalled(); // no browser pop-ups
    confirm.mockRestore();
  });

  test('says why it could not start', async () => {
    getSets.mockResolvedValue(ok({ sets: [], startable: [redemption] }));
    startBracket.mockResolvedValueOnce({ ok: false, json: async () => ({ error: "the website's start.gg login has expired" }) });
    renderReport();
    await tick(0);
    expect(screen.queryByText(/No open sets/)).not.toBeInTheDocument();
    fireEvent.click(button('Start bracket'));
    await act(async () => { fireEvent.click(button('Start now')); });
    expect(latestNotice()?.text).toContain("Redemption Bracket not started: the website's start.gg login has expired");
    expect(button('Start bracket')).toBeEnabled();
  });
});

describe('pools', () => {
  const poolFilter = () => screen.queryByRole('group', { name: 'Pool' });
  const chip = (name: RegExp) => within(poolFilter()!).getByRole('button', { name });
  const pool1 = makeSet(3, 'Eve', 'Fay', { state: 1, pool: 'Pool 1' });
  const pool2 = makeSet(4, 'Gus', 'Hal', { state: 1, pool: 'Pool 2' });
  const pool2Going = makeSet(5, 'Ida', 'Jo', { pool: 'Pool 2' });
  beforeEach(() => sessionStorage.clear());

  test('one bracket has no pools to choose', async () => {
    renderReport();
    await tick(0);
    expect(poolFilter()).not.toBeInTheDocument();
    expect(document.querySelector('.tag.pool')).not.toBeInTheDocument();
  });

  test('each set says its pool, and a TO can show only theirs', async () => {
    getSets.mockResolvedValue(ok({ sets: [pool1, pool2, pool2Going] }));
    const { unmount } = renderReport();
    await tick(0);
    expect(within(poolFilter()!).getAllByRole('button').map(b => b.textContent)).toEqual(['All 3 sets', 'Pool 1 1 set', 'Pool 2 2 sets']);
    expect(chip(/All/)).toHaveAttribute('aria-pressed', 'true');
    expect(screen.getByRole('button', { name: 'Report Eve vs Fay' })).toHaveTextContent('Pool 1');

    fireEvent.click(chip(/Pool 2/));
    expect(options()).toEqual(['Gus vs Hal', 'Ida vs Jo']);

    unmount();
    renderReport();
    await tick(0);
    expect(chip(/Pool 2/)).toHaveAttribute('aria-pressed', 'true');
    expect(options()).toEqual(['Gus vs Hal', 'Ida vs Jo']);

    getSets.mockResolvedValue(ok({ sets: [makeSet(6, 'Kim', 'Lu', { pool: 'Top 16' })] }));
    await tick(REFRESH_MS);
    expect(poolFilter()).not.toBeInTheDocument();
    expect(options()).toEqual(['Kim vs Lu']);
  });

  test('the Top 16 is started by name once the pools are over', async () => {
    getSets.mockResolvedValue(ok({ sets: [], startable: [{ event: 'ultimate-singles', title: 'Ultimate Singles Top 16', phase: 'Top 16' }] }));
    renderReport();
    await tick(0);
    const brackets = screen.getByRole('region', { name: /Needs you/ });
    expect(brackets).toHaveTextContent("Ultimate Singles Top 16 hasn't started");
    expect(screen.queryByRole('link', { name: 'Who to offer it to' })).not.toBeInTheDocument();
    fireEvent.click(within(brackets).getByRole('button', { name: 'Start bracket' }));
    await act(async () => { fireEvent.click(within(brackets).getByRole('button', { name: 'Start now' })); });
    expect(JSON.parse(startBracket.mock.calls[0][1].body)).toEqual({ tournament: 'octagon', event: 'ultimate-singles', phase: 'Top 16' });
  });
});

describe('how long sets have been going', () => {
  test('in minutes, then hours', () => {
    const at = Date.parse('2026-12-16T22:00:00-08:00');
    const started = '2026-12-16T22:00:00-08:00';
    expect(elapsed(started, at + 30_000)).toBe('just now');
    expect(elapsed(started, at + 12 * 60_000 + 59_000)).toBe('12 min');
    expect(elapsed(started, at + 60 * 60_000)).toBe('1 h');
    expect(elapsed(started, at + 65 * 60_000)).toBe('1 h');
    expect(elapsed(started, at + 4.5 * 60 * 60_000)).toBe('4 h');
  });

  test('shown on sets in progress, and kept current', async () => {
    vi.setSystemTime(Date.parse('2026-12-16T22:20:30-08:00'));
    getSets.mockResolvedValue(ok({ sets: [
      { ...alice, startedAt: '2026-12-16T22:08:00-08:00' },
      { ...carol, startedAt: '2026-12-16T22:00:00-08:00' }, // ready again: not shown
    ] }));
    renderReport();
    await tick(0);
    expect(within(column(/In progress/)).getByText('12 min')).toBeInTheDocument();
    expect(within(column(/Ready to call/)).queryByText(/min/)).not.toBeInTheDocument();
    getSets.mockImplementation(() => new Promise(() => {})); // no refreshes needed
    await tick(60_000);
    expect(within(column(/In progress/)).getByText('13 min')).toBeInTheDocument();
  });

  test('flags sets running long', async () => {
    vi.setSystemTime(Date.parse('2026-12-16T22:30:00-08:00'));
    getSets.mockResolvedValue(ok({ sets: [
      { ...alice, startedAt: '2026-12-16T22:10:00-08:00' },
      makeSet(3, 'Eve', 'Fay', { startedAt: '2026-12-16T22:04:00-08:00' }),
    ] }));
    renderReport();
    await tick(0);
    expect(within(column(/In progress/)).getByText('20 min')).not.toHaveClass('long');
    expect(within(column(/In progress/)).getByText('26 min')).toHaveClass('long');
    expect(within(column(/In progress/)).getByText('26 min')).toHaveAttribute('title', expect.stringContaining('running long'));
  });
});

describe('how old the sets are', () => {
  test('counts up from the last refresh, and says when one fails', async () => {
    getSets.mockResolvedValue(ok({ sets: [alice] }));
    renderReport();
    await tick(0);
    expect(screen.getByText(/^Live · updated 0s ago$/)).toBeInTheDocument();
    getSets.mockRejectedValue(new Error('Failed to fetch'));
    await tick(REFRESH_MS);
    expect(screen.getByText(/^Couldn't refresh · updated \d+s ago$/)).toBeInTheDocument();
  });
});

describe('where an unstarted bracket is offered', () => {
  const redemption = { event: 'redemption-bracket', title: 'Redemption Bracket' };

  test('above the lists when nothing is open', async () => {
    getSets.mockResolvedValue(ok({ sets: [], startable: [redemption] }));
    renderReport();
    await tick(0);
    expect(screen.getByRole('region', { name: /Needs you/ })).toHaveTextContent("Redemption Bracket hasn't started");
    expect(screen.queryByLabelText('Brackets')).not.toBeInTheDocument();
    expect(screen.queryByRole('region', { name: /Ready to call/ })).not.toBeInTheDocument();
  });

  test('quietly below them while sets are going', async () => {
    getSets.mockResolvedValue(ok({ sets: [alice, carol], startable: [redemption] }));
    renderReport();
    await tick(0);
    const footer = screen.getByLabelText('Brackets');
    expect(footer).toHaveClass('bracket-footer');
    expect(footer.compareDocumentPosition(column(/In progress/)) & Node.DOCUMENT_POSITION_PRECEDING).toBeTruthy();
    expect(within(footer).getByRole('button', { name: 'Start bracket' })).toHaveClass('btn-secondary');
  });
});

describe('order', () => {
  test('in progress: longest-running first', async () => {
    getSets.mockResolvedValue(ok({ sets: [
      makeSet(1, 'New', 'Set', { startedAt: '2026-12-16T22:30:00-08:00' }),
      makeSet(2, 'No', 'Time', { state: 6 }),
      makeSet(3, 'Old', 'Set', { startedAt: '2026-12-16T21:50:00-08:00' }),
    ] }));
    renderReport();
    await tick(0);
    expect(options()).toEqual(['Old vs Set', 'New vs Set', 'No vs Time']);
  });

  test('ready: as the server sends them, saying who is waiting', async () => {
    getSets.mockResolvedValue(ok({ sets: [
      makeSet(1, 'Losers', 'Set', { state: 1, round: 'LR2', waiting: ['Carol'] }),
      makeSet(2, 'Winners', 'Set', { state: 1 }),
    ] }));
    renderReport();
    await tick(0);
    expect(options()).toEqual(['Losers vs Set', 'Winners vs Set']);
    const ready = column(/Ready to call/);
    expect(within(ready).getByText('Carol waiting')).toBeInTheDocument();
    expect(within(ready).getAllByText(/waiting/)).toHaveLength(1);
  });
});

describe('a bracket just started', () => {
  const redemption = { event: 'redemption-bracket', title: 'Redemption Bracket' };
  const start = async () => {
    fireEvent.click(screen.getByRole('button', { name: 'Start bracket' }));
    await act(async () => { fireEvent.click(screen.getByRole('button', { name: 'Start now' })); });
    await tick(0);
  };

  test('shows a spinner until its sets arrive, even while start.gg still calls it unstarted', async () => {
    getSets.mockResolvedValue(ok({ sets: [alice], startable: [redemption] }));
    renderReport();
    await tick(0);
    await start(); // start.gg hasn't caught up: still unstarted

    expect(screen.getByText(/Setting up/)).toHaveTextContent('Setting up Redemption Bracket…');
    expect(screen.queryByRole('button', { name: 'Start bracket' })).not.toBeInTheDocument();

    getSets.mockResolvedValue(ok({ sets: [alice] })); // started, no sets yet
    await tick(REFRESH_MS);
    expect(screen.getByText(/Setting up/)).toBeInTheDocument();

    getSets.mockResolvedValue(ok({ sets: [alice, { ...carol, isRedemption: true, event: 'redemption-bracket' }] }));
    await tick(REFRESH_MS);
    expect(screen.queryByText(/Setting up/)).not.toBeInTheDocument();
    expect(count(/Ready to call/)).toBe('1');
  });

  test('stops waiting after a few minutes', async () => {
    getSets.mockResolvedValue(ok({ sets: [], startable: [redemption] }));
    renderReport();
    await tick(0);
    getSets.mockResolvedValue(ok({ sets: [] }));
    await start();
    expect(screen.getByText(/Setting up/)).toBeInTheDocument();
    await tick(SETTING_UP_MS + REFRESH_MS);
    expect(screen.queryByText(/Setting up/)).not.toBeInTheDocument();
    expect(screen.getByText(/No open sets/)).toBeInTheDocument();
  });

  test('a failed start leaves the button', async () => {
    getSets.mockResolvedValue(ok({ sets: [alice], startable: [redemption] }));
    startBracket.mockResolvedValueOnce({ ok: false, json: async () => ({ error: 'no' }) });
    renderReport();
    await tick(0);
    await start();
    expect(screen.queryByText(/Setting up/)).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Start bracket' })).toBeInTheDocument();
  });
});

test('marks sets that are on stream, and those on its queue not called yet', async () => {
  const stream = { id: 5, name: 'satellitesmash' };
  getSets.mockResolvedValue(ok({ sets: [{ ...carol, stream }, { ...alice, stream }] }));
  renderReport();
  await tick(0);
  expect(within(column(/Ready to call/)).getByTitle("On satellitesmash's stream queue, not called yet")).toHaveTextContent('satellitesmash');
  expect(within(column(/Ready to call/)).queryByTitle('On stream')).not.toBeInTheDocument();
  expect(within(column(/In progress/)).getByTitle('On stream')).toHaveTextContent('satellitesmash');
});

describe('bracket view', () => {
  const brackets = [{
    event: 'ultimate-singles',
    title: 'Ultimate Singles',
    sets: fourPlayers.map(s => (s.id === 'w2' ? { ...s, state: 1, startedAt: undefined } : s)),
  }, {
    event: 'redemption-bracket',
    title: 'Redemption Bracket',
    sets: [bracketSet('r1', 1, 'WR1', [bracketPlayer('Zed', 1), bracketPlayer('Yan', 2)], { setId: 9 })],
  }];
  beforeEach(() => {
    sessionStorage.clear(); // the event chosen
    getSets.mockResolvedValue(ok({ sets: [], brackets }));
  });

  test('shows the placement of a player knocked out in losers when their set is hovered', async () => {
    const played = fourPlayers.map(s => (s.id === 'l1'
      ? { ...s, slots: [{ ...bracketPlayer('Dee', 4), from: 'w1' }, { ...bracketPlayer('Cal', 3), from: 'w2' }] as typeof s.slots, state: 3, winner: 2, scores: ['0', '2'] }
      : s));
    getSets.mockResolvedValue(ok({ sets: [], brackets: [{ ...brackets[0], sets: played }] }));
    results.mockResolvedValue(ok({
      started: true, finished: false,
      standings: [{ id: '4', name: 'Dee', status: 'out', placement: 4, spr: 0, sprFinal: true, wins: 0, losses: 2, lostTo: [] }],
    }));
    renderReport();
    const placed = await screen.findByText('Out · 4th');
    expect(placed.closest('[data-set]')).toHaveAttribute('data-set', 'l1');
    expect(screen.getAllByText(/^Out ·/)).toHaveLength(1);
    expect(results.mock.calls[0][0]).toContain('redemption=false');
  });

  test('is asked for with the lists, and drawn under them', async () => {
    renderReport();
    await screen.findByRole('heading', { name: 'Bracket' });
    expect(getSets.mock.calls[0][0]).toContain('bracket=true');
    expect(screen.getByRole('heading', { name: 'Winners' })).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: 'Losers' })).toBeInTheDocument();
  });

  test('draws a side bracket, and opens its sets named for it', async () => {
    const side = {
      event: '6pm-dubois-spacies-side-bracket',
      title: '6pm - Dubois Spacies Side Bracket',
      sets: [
        bracketSet('s1', 1, 'R1', [bracketPlayer('Orni', 1), bracketPlayer('Raf', 2)], { setId: 31 }),
        bracketSet('s2', 1, 'R1', [bracketPlayer('Cozy', 3), bracketPlayer('Grek', 4)], { setId: 32 }),
        bracketSet('sf', 2, 'F', [{ from: 's1' }, { from: 's2' }]),
      ],
    };
    getSets.mockResolvedValue(ok({
      sets: [makeSet(31, 'Orni', 'Raf', { state: 1, event: side.event, sideBracket: side.title, round: 'R1' })],
      brackets: [...brackets, side],
    }));
    renderReport();
    await screen.findByRole('heading', { name: 'Bracket' });
    expect(within(column(/Ready to call/)).getByTitle(side.title)).toBeInTheDocument();
    fireEvent.click(within(screen.getByRole('group', { name: 'Event' })).getByRole('button', { name: side.title }));
    expect(screen.queryByRole('heading', { name: 'Winners' })).not.toBeInTheDocument();
    expect(screen.queryByRole('heading', { name: 'Losers' })).not.toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: 'Report Cozy vs Grek, R1' }));
    expect(await screen.findByRole('heading', { name: `${side.title} R1` })).toBeInTheDocument();
  });

  test('marks a set on stream LIVE only once called, and one not called yet greyed, clear of its Call button', async () => {
    const stream = { id: 5, name: 'neturtle' };
    getSets.mockResolvedValue(ok({
      sets: [],
      brackets: [{ ...brackets[0], sets: brackets[0].sets.map(s => (s.id === 'w2' ? { ...s, stream } : s)) }, {
        ...brackets[1], sets: [{ ...brackets[1].sets[0], state: 2, startedAt: '2026-12-21T20:00:00Z', stream }],
      }],
    }));
    renderReport();
    await screen.findByRole('heading', { name: 'Bracket' });
    const card = (id: string) => document.querySelector(`[data-set="${id}"]`)!;
    const queued = within(card('w2') as HTMLElement).getByTitle("On neturtle's stream queue, not called yet");
    expect(queued).toHaveClass('queued');
    expect(card('w2').querySelector('.bk-card')).toHaveClass('has-call');
    fireEvent.click(within(screen.getByRole('group', { name: 'Event' })).getByRole('button', { name: 'Redemption Bracket' }));
    expect(within(card('r1') as HTMLElement).getByText('LIVE')).not.toHaveClass('queued');
  });

  test('Predictions shows who is expected in every empty slot, and stays on', async () => {
    renderReport();
    const toggle = await screen.findByRole('button', { name: 'Predictions' });
    const view = document.querySelector('.bracket-view')!;
    expect(toggle).toHaveAttribute('aria-pressed', 'false');
    expect(view).not.toHaveClass('show-predicted');
    expect(document.querySelectorAll('.bk-slot.predicted').length).toBeGreaterThan(0);
    fireEvent.click(toggle);
    expect(toggle).toHaveAttribute('aria-pressed', 'true');
    expect(view).toHaveClass('show-predicted');
    expect(localStorage.getItem('report-bracket-predictions')).toBe('true');
  });

  test('calls a ready set in one click', async () => {
    renderReport();
    fireEvent.click(await screen.findByRole('button', { name: 'Call Bea vs Cal' }));
    await tick(0);
    expect(JSON.parse(start.mock.calls[0][1].body)).toEqual({ setId: 2, entrant1: 20, entrant2: 30 });
  });

  test('opens a set to report, even a completed one', async () => {
    renderReport();
    fireEvent.click(await screen.findByRole('button', { name: 'Report Ace vs Dee, WR1' }));
    await waitFor(() => expect(screen.queryByRole('heading', { name: 'Bracket' })).not.toBeInTheDocument());
    expect(screen.getAllByText('Dee').length).toBeGreaterThan(0);
    expect(screen.queryByText(/no longer open/)).not.toBeInTheDocument();
  });

  test('sets without both players can\'t be opened', async () => {
    renderReport();
    await screen.findByRole('heading', { name: 'Bracket' });
    expect(screen.queryByRole('button', { name: /Report Ace vs to be decided/ })).not.toBeInTheDocument();
  });

  test('/ goes to the search, which finds a player\'s losers set, then their winners set', async () => {
    renderReport();
    await screen.findByRole('heading', { name: 'Bracket' });
    fireEvent.keyDown(document.body, { key: '/' });
    const search = screen.getByRole('searchbox', { name: 'Find a player in the bracket' });
    expect(search).toHaveFocus();
    fireEvent.change(search, { target: { value: 'dee' } });
    const card = (id: string) => document.querySelector(`[data-set="${id}"] .bk-card`);
    expect(card('l1')).toHaveClass('found');
    expect(card('w1')).not.toHaveClass('found');
    expect(card('l1')).toHaveClass('theirs');
    expect(card('w1')).toHaveClass('theirs');
    expect(card('w2')).not.toHaveClass('theirs');
    fireEvent.keyDown(search, { key: 'Enter' });
    expect(card('w1')).toHaveClass('found');
    expect(card('l1')).not.toHaveClass('found');
    expect(screen.queryByRole('status')).not.toBeInTheDocument();
  });

  test('/ still goes to the search from the empty list search, which has the cursor', async () => {
    renderReport();
    await screen.findByRole('heading', { name: 'Bracket' });
    const lists = screen.getByRole('searchbox', { name: 'Search players' });
    lists.focus();
    fireEvent.keyDown(lists, { key: '/' });
    expect(screen.getByRole('searchbox', { name: 'Find a player in the bracket' })).toHaveFocus();
  });

  test('an event can be chosen while a search finds a player in another', async () => {
    renderReport();
    await screen.findByRole('heading', { name: 'Bracket' });
    fireEvent.change(screen.getByRole('searchbox', { name: 'Find a player in the bracket' }), { target: { value: 'dee' } });
    const redemption = screen.getByRole('button', { name: 'Redemption Bracket' });
    fireEvent.click(redemption);
    await tick(0);
    expect(redemption).toHaveAttribute('aria-pressed', 'true');
    expect(document.querySelector('[data-set="r1"]')).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: 'Ultimate Singles' }));
    await tick(0);
    expect(screen.getByRole('button', { name: 'Ultimate Singles' })).toHaveAttribute('aria-pressed', 'true');
  });

  test('a player only in the other event is found there', async () => {
    renderReport();
    await screen.findByRole('heading', { name: 'Bracket' });
    fireEvent.change(screen.getByRole('searchbox', { name: 'Find a player in the bracket' }), { target: { value: 'zed' } });
    await waitFor(() => expect(screen.getByRole('button', { name: 'Redemption Bracket' })).toHaveAttribute('aria-pressed', 'true'));
    expect(document.querySelector('[data-set="r1"] .bk-card')).toHaveClass('found');
  });
});

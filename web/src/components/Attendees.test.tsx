import type { Mock } from 'vitest';
import React from 'react';
import { act, fireEvent, render, screen, within } from '@testing-library/react';
import Attendees, { REFRESH_MS, REMOVED_MS, RESULTS_REFRESH_MS, SESSION_REFRESH_MS } from './Attendees';
import { Attendee, RedemptionOffer, ResultStanding } from '../types';
import { latestNotice } from '../utils/notifications';

const singles = { slug: 'ultimate-singles', name: 'Ultimate Singles' };
const redemption = { slug: 'redemption-bracket', name: 'Redemption Bracket' };
const makeAttendee = (id: string, gamerTag: string, more: Partial<Attendee> = {}): Attendee => ({
  id: `p${id}`, gamerTag, firstName: 'First', lastName: 'Last', playerId: id, events: [singles], payment: '', notes: '', setup: false, ...more,
});

const originalFetch = global.fetch;
const ok = (body: any) => ({ ok: true, json: async () => body });
let server: Attendee[];
let put: Mock;
let get: Mock;
let del: Mock;
let events: { slug: string; name: string; started?: boolean }[];
let connected: boolean;
let expired: boolean;
let standings: ResultStanding[];
let offered: RedemptionOffer[];

const payment = (tag: string, label: string) =>
  within(screen.getByRole('group', { name: `Payment for ${tag}` })).getByRole('button', { name: label });
const other = (tag: string) => screen.getByRole('combobox', { name: `Other payment for ${tag}` }) as HTMLSelectElement;
const choose = (tag: string, value: string) => act(async () => { fireEvent.change(other(tag), { target: { value } }); });
const tick = (ms: number) => act(async () => { vi.advanceTimersByTime(ms); });
const click = (el: HTMLElement) => act(async () => { fireEvent.click(el); });
const breakdown = () => screen.getByRole('complementary', { name: 'Payment breakdown' });

const renderPage = async () => {
  const view = render(<Attendees />);
  await tick(0);
  return view;
};

beforeEach(async () => {
  vi.useFakeTimers();
  localStorage.clear();
  events = [singles, redemption];
  connected = true;
  expired = false;
  server = [makeAttendee('1', 'Alice'), makeAttendee('2', 'Bob', { events: [singles, redemption] }), makeAttendee('3', 'Cat', { events: [redemption] })];
  standings = [];
  offered = [];
  get = vi.fn(async (url: string) => {
    if (url.endsWith('/api/startgg/session')) return ok({ connected, expired, user: 'alieb' });
    if (url.includes('/api/results?')) return ok({ started: true, finished: false, standings });
    if (url.includes('/api/redemption/offers?')) {
      const inRedemption = (id: string) => server.some(a => a.playerId === id && a.events.some(e => e.slug === redemption.slug));
      return ok({ entrants: 20, deepRun: 8, players: offered.filter(p => !inRedemption(p.playerId)) });
    }
    return ok({ slug: 'tournament/octagon-7', events, attendees: server });
  });
  put = vi.fn(async (url: string, init) => {
    if (url.endsWith('/api/attendees/event')) {
      const { participantId, event: slug, in: add } = JSON.parse(init.body);
      const event = events.find(e => e.slug === slug)!;
      server = server.map(a => (a.id !== participantId ? a : {
        ...a, events: add ? [...a.events, event] : a.events.filter(e => e.slug !== slug),
      }));
      return ok({ changed: true });
    }
    const { playerId, tournament, ...change } = JSON.parse(init.body);
    server = server.map(a => (a.playerId === playerId ? { ...a, ...change } : a));
    return ok({});
  });
  del = vi.fn(async (url: string) => {
    server = server.filter(a => !url.endsWith(`/api/attendees/${a.id}`));
    return ok({ removed: true });
  });
  global.fetch = vi.fn((url: any, init: any) => {
    if (init?.method === 'PUT') return put(url, init);
    if (init?.method === 'DELETE') return del(url, init);
    return get(url, init);
  }) as any;
});

afterEach(() => {
  vi.useRealTimers();
  global.fetch = originalFetch;
});

const view = (name: RegExp) => within(screen.getByRole('group', { name: 'Show' })).getByRole('button', { name });

test('shows everyone, the players not here yet, or the redemption bracket', async () => {
  await renderPage();
  expect(screen.getByRole('heading', { name: 'Players (3)' })).toBeInTheDocument();
  expect(view(/Everyone 3/)).toHaveAttribute('aria-pressed', 'true');

  await click(view(/Redemption 2/));
  expect(screen.getByRole('heading', { name: 'Players (2)' })).toBeInTheDocument();
  expect(screen.queryByText('Alice')).not.toBeInTheDocument();
  expect(breakdown()).toHaveTextContent('0 of 3 checked in');

  // Not here yet: not checked in. Checking someone in takes them off the list.
  await click(view(/Not here yet 3/));
  await click(payment('Alice', '$10'));
  expect(screen.queryByText('Alice')).not.toBeInTheDocument();
  expect(view(/Not here yet 2/)).toHaveAttribute('aria-pressed', 'true');
});

test('names who wins each prize, once their place is decided', async () => {
  await renderPage();
  const standing = (name: string, placement: number, status: ResultStanding['status']): ResultStanding =>
    ({ id: name, name, placement, status, spr: 0, sprFinal: true, wins: 0, losses: 0, lostTo: [] });
  // Alice won and Bob came 3rd; Cat is in grand finals, so 2nd is hers at worst but not decided.
  standings = [standing('Alice', 1, 'champion'), standing('Cat', 2, 'losers'), standing('Bob', 3, 'out')];
  await act(async () => { vi.advanceTimersByTime(RESULTS_REFRESH_MS); });
  const prize = (place: string) => within(breakdown()).getByText(place).closest('.breakdown-line')!;
  expect(prize('1st')).toHaveTextContent('1st Alice');
  expect(prize('2nd')).not.toHaveTextContent('Cat');
  expect(prize('3rd')).toHaveTextContent('3rd Bob');
  expect(get.mock.calls.some(([url]) => /\/api\/results\?tournament=octagon&redemption=false/.test(url))).toBe(true);
});

test('checks people in, changes how they paid, and undoes it', async () => {
  await renderPage();
  await click(payment('Alice', '$15'));
  expect(JSON.parse(put.mock.calls[0][1].body)).toEqual({ tournament: 'tournament/octagon-7', playerId: '1', payment: '15' });
  expect(payment('Alice', '$15')).toHaveAttribute('aria-pressed', 'true');
  await choose('Bob', 'unpaid');
  expect(other('Bob')).toHaveValue('unpaid');
  await click(payment('Cat', '$10'));

  expect(breakdown()).toHaveTextContent('3 of 3 checked in');
  expect(breakdown()).not.toHaveTextContent('paid $10');
  expect(breakdown()).toHaveTextContent('2 in Ultimate Singles × $5$10');
  expect(breakdown()).toHaveTextContent('TOs take home$10');
  expect(breakdown()).toHaveTextContent('Once the 1 unpaid pay$20');

  await choose('Bob', 'free');
  expect(server[1].payment).toBe('free');
  expect(other('Bob')).toHaveValue('free');
  expect(within(other('Bob')).getByRole('option', { name: 'Clear' })).toBeInTheDocument();
  await choose('Bob', '');
  expect(server[1].payment).toBe('');
  expect(within(other('Bob')).getByRole('option', { name: 'More' })).toBeInTheDocument();

  await choose('Alice', 'free');
  expect(payment('Alice', '$15')).toHaveAttribute('aria-pressed', 'false');
  await click(payment('Alice', '$10'));
  expect(other('Alice')).toHaveValue('');
  expect(breakdown()).toHaveTextContent('2 of 3 checked in');
});

test('checks in a redemption-only player at $5, from More', async () => {
  await renderPage();
  expect(within(other('Bob')).getByRole('option', { name: '$5 - Redemption' })).toHaveValue('5');
  await choose('Bob', '5');
  expect(server[1].payment).toBe('5');
  expect(other('Bob')).toHaveValue('5');
  expect(breakdown()).toHaveTextContent('1 of 3 checked in');
});

test('undoes a change that failed to save and says whose', async () => {
  await renderPage();
  put.mockResolvedValueOnce({ ok: false, json: async () => ({ error: 'disk full' }) });
  await click(payment('Alice', '$10'));
  expect(payment('Alice', '$10')).toHaveAttribute('aria-pressed', 'false');
  expect(latestNotice()?.text).toBe("Alice's payment not saved: disk full");
});

test("shows other TOs' check-ins", async () => {
  await renderPage();
  server = server.map(a => ({ ...a, payment: '10' }));
  await tick(REFRESH_MS);
  expect(payment('Cat', '$10')).toHaveAttribute('aria-pressed', 'true');
});

test('an answer from before a change does not undo it', async () => {
  await renderPage();
  let finish: (r: any) => void = () => {};
  const old = server;
  get.mockImplementationOnce(() => new Promise(resolve => { finish = resolve; }));
  await tick(REFRESH_MS);
  await click(payment('Alice', '$10'));
  await act(async () => finish(ok({ slug: 'tournament/octagon-7', attendees: old })));
  expect(payment('Alice', '$10')).toHaveAttribute('aria-pressed', 'true');
});

describe('brought a setup', () => {
  const setup = (tag: string) => screen.getByRole('checkbox', { name: `${tag} brought a setup` });

  test('is ticked in one click, saved under the full slug, and unticked', async () => {
    await renderPage();
    expect(setup('Alice')).not.toBeChecked();
    await click(setup('Alice'));
    expect(put.mock.calls[0][0]).toMatch(/\/api\/attendees\/setup$/);
    expect(JSON.parse(put.mock.calls[0][1].body)).toEqual({ tournament: 'tournament/octagon-7', playerId: '1', setup: true });
    expect(setup('Alice')).toBeChecked();
    expect(server[0].setup).toBe(true);

    await click(setup('Alice'));
    expect(JSON.parse(put.mock.calls[1][1].body)).toEqual({ tournament: 'tournament/octagon-7', playerId: '1', setup: false });
    expect(setup('Alice')).not.toBeChecked();
  });

  test('shows as ticked while it saves, and goes back if saving fails', async () => {
    await renderPage();
    let finish: (r: any) => void = () => {};
    put.mockImplementationOnce(() => new Promise(resolve => { finish = resolve; }));
    await click(setup('Bob'));
    expect(setup('Bob')).toBeChecked();
    expect(setup('Bob')).toBeDisabled();
    await act(async () => finish({ ok: false, json: async () => ({ error: 'disk full' }) }));
    expect(setup('Bob')).not.toBeChecked();
    expect(setup('Bob')).toBeEnabled();
    expect(latestNotice()?.text).toBe("Bob's setup not saved: disk full");
  });

  test("shows other TOs' ticks", async () => {
    await renderPage();
    server = server.map(a => ({ ...a, setup: a.gamerTag === 'Cat' }));
    await tick(REFRESH_MS);
    expect(setup('Cat')).toBeChecked();
    expect(setup('Bob')).not.toBeChecked();
  });
});

describe('free drink wheel', () => {
  const panel = () => screen.getByRole('region', { name: 'Free drink' });

  test('shows only with everyone in view', async () => {
    await renderPage();
    await click(view(/Redemption 2/));
    expect(screen.queryByRole('region', { name: 'Free drink' })).not.toBeInTheDocument();
    await click(view(/Everyone/));
    expect(panel()).toBeInTheDocument();
  });

  test('counts who brought a setup', async () => {
    server = server.map(a => ({ ...a, setup: a.gamerTag !== 'Alice' }));
    await renderPage();
    expect(panel()).toHaveTextContent('2 brought a setup.');
    server = server.map(a => ({ ...a, setup: a.gamerTag === 'Alice' }));
    await tick(REFRESH_MS);
    expect(panel()).toHaveTextContent('1 brought a setup.');
  });

  test('says how to use it before anyone is ticked', async () => {
    await renderPage();
    expect(panel()).toHaveTextContent('Tick “Setup” for who brought one.');
  });

  test("opens in its own window, for the page's tournament", async () => {
    const focus = vi.fn();
    const open = vi.spyOn(window, 'open').mockReturnValue({ focus } as unknown as Window);
    localStorage.setItem('tournament', 'octagon-7');
    await renderPage();
    await click(within(panel()).getByRole('button', { name: 'Open the free drink wheel' }));
    expect(open).toHaveBeenCalledWith('/wheel?tournament=octagon-7', 'octagon-drink-wheel', 'popup,width=900,height=900');
    expect(focus).toHaveBeenCalled();
  });
});

describe('notes', () => {
  const notes = (tag: string) => screen.getByLabelText(`Notes for ${tag}`) as HTMLInputElement;
  const type = (tag: string, text: string) => {
    notes(tag).focus();
    fireEvent.change(notes(tag), { target: { value: text } });
  };
  const leave = (tag: string) => act(async () => notes(tag).blur());

  test('are saved on leaving the box', async () => {
    await renderPage();
    type('Alice', ' owes $5 ');
    await leave('Alice');
    expect(put.mock.calls[0][0]).toMatch(/\/api\/attendees\/notes$/);
    expect(JSON.parse(put.mock.calls[0][1].body)).toEqual({ tournament: 'tournament/octagon-7', playerId: '1', notes: 'owes $5' });
    expect(put).toHaveBeenCalledTimes(1);
    expect(notes('Alice').value).toBe('owes $5');
  });

  test('are saved when typing pauses, without disturbing it', async () => {
    await renderPage();
    type('Alice', 'left ');
    await tick(1000);
    expect(server[0].notes).toBe('left');
    expect(notes('Alice').value).toBe('left ');
    await tick(REFRESH_MS);
    expect(notes('Alice').value).toBe('left ');
    type('Alice', 'left early');
    await leave('Alice');
    expect(server[0].notes).toBe('left early');
  });

  test('are kept if saving fails', async () => {
    await renderPage();
    put.mockResolvedValueOnce({ ok: false, json: async () => ({ error: 'disk full' }) });
    type('Alice', 'important');
    await leave('Alice');
    expect(latestNotice()?.text).toBe("Alice's notes not saved: disk full");
    await tick(REFRESH_MS);
    expect(notes('Alice').value).toBe('important');
  });

  test('invite one where there are none', async () => {
    await renderPage();
    expect(notes('Alice')).toHaveAttribute('placeholder', 'Add a note');
  });

  test('from other TOs appear', async () => {
    await renderPage();
    server = server.map(a => ({ ...a, notes: 'hi' }));
    await tick(REFRESH_MS);
    expect(notes('Bob').value).toBe('hi');
    expect(put).not.toHaveBeenCalled();
  });
});

describe('side brackets', () => {
  const spacies = { slug: '6pm-dubois-spacies-side-bracket', name: '6pm - Dubois Spacies Side Bracket' };
  const eventCalls = () => put.mock.calls.filter(([url]) => url.endsWith('/api/attendees/event'));
  const item = async (tag: string, name: RegExp) => {
    await click(screen.getByRole('button', { name: `More for ${tag}` }));
    return screen.getByRole('menuitem', { name });
  };
  const row = (tag: string) => screen.getByRole('switch', { name: `${tag} in Redemption Bracket` }).closest('tr')!;

  beforeEach(() => {
    events = [spacies, singles, redemption];
    server = [makeAttendee('1', 'Alice'), makeAttendee('2', 'Bob', { events: [singles, spacies] })];
  });

  test('adds a player from their menu, without a tag in their row', async () => {
    await renderPage();
    // Only the menu says who is in a side bracket.
    expect(within(row('Bob')).queryByText(spacies.name)).not.toBeInTheDocument();
    await click(await item('Alice', /Add to 6pm - Dubois Spacies Side Bracket/));
    expect(JSON.parse(eventCalls()[0][1].body)).toEqual({ participantId: 'p1', event: spacies.slug, in: true });
    expect(await item('Alice', /Take out of 6pm - Dubois Spacies Side Bracket/)).toBeInTheDocument();
    expect(screen.getByRole('switch', { name: 'Alice in Redemption Bracket' })).not.toBeChecked();
  });

  test('takes a player out, once confirmed', async () => {
    await renderPage();
    const confirm = vi.spyOn(window, 'confirm').mockReturnValue(true);
    await click(await item('Bob', /Take out of 6pm - Dubois Spacies Side Bracket/));
    expect(confirm).toHaveBeenLastCalledWith('Take Bob out of 6pm - Dubois Spacies Side Bracket?');
    expect(JSON.parse(eventCalls()[0][1].body)).toEqual({ participantId: 'p2', event: spacies.slug, in: false });
    expect(await item('Bob', /Add to 6pm - Dubois Spacies Side Bracket/)).toBeInTheDocument();
    confirm.mockRestore();
  });

  test("can't be changed once the side bracket has started", async () => {
    events = [{ ...spacies, started: true }, singles, redemption];
    await renderPage();
    expect(await item('Alice', /Add to 6pm - Dubois Spacies Side Bracket \(started\)/)).toBeDisabled();
  });
});

describe('redemption', () => {
  const toggle = (tag: string) => screen.getByRole('switch', { name: `${tag} in Redemption Bracket` });
  const eventCalls = () => put.mock.calls.filter(([url]) => url.endsWith('/api/attendees/event'));

  test('adds a player in one click', async () => {
    await renderPage();
    expect(toggle('Alice')).toHaveAttribute('aria-checked', 'false');
    await click(toggle('Alice'));
    expect(JSON.parse(eventCalls()[0][1].body)).toEqual({ participantId: 'p1', event: 'redemption-bracket', in: true });
    expect(toggle('Alice')).toHaveAttribute('aria-checked', 'true');
    await click(view(/Redemption/));
    expect(screen.getByRole('heading', { name: 'Players (3)' })).toBeInTheDocument();
  });

  test('shows where it is going while start.gg saves it', async () => {
    await renderPage();
    // start.gg answers, and saves the change, only when told to.
    const save = put.getMockImplementation()!;
    let answer = () => {};
    put.mockImplementationOnce((url: string, init: any) => new Promise(r => { answer = () => r(save(url, init)); }));
    await click(toggle('Alice'));
    expect(toggle('Alice')).toHaveAttribute('aria-checked', 'true');
    expect(toggle('Alice')).toHaveAttribute('aria-busy', 'true');
    expect(toggle('Alice')).toBeDisabled();
    await act(async () => { answer(); });
    expect(toggle('Alice')).toHaveAttribute('aria-busy', 'false');
    expect(toggle('Alice')).toHaveAttribute('aria-checked', 'true');
  });

  test('asks before taking a player out', async () => {
    await renderPage();
    const confirm = vi.spyOn(window, 'confirm').mockReturnValueOnce(false).mockReturnValueOnce(true);
    await click(toggle('Bob'));
    expect(eventCalls()).toHaveLength(0);
    expect(toggle('Bob')).toHaveAttribute('aria-checked', 'true');

    await click(toggle('Bob'));
    expect(confirm).toHaveBeenLastCalledWith('Take Bob out of Redemption Bracket?');
    expect(JSON.parse(eventCalls()[0][1].body)).toMatchObject({ participantId: 'p2', in: false });
    expect(toggle('Bob')).toHaveAttribute('aria-checked', 'false');
    confirm.mockRestore();
  });

  test('says why a change failed and keeps what start.gg has', async () => {
    await renderPage();
    put.mockResolvedValueOnce({ ok: false, json: async () => ({ error: "the website isn't logged in to start.gg" }) });
    await click(toggle('Alice'));
    expect(latestNotice()?.text).toContain("Alice not added to redemption: the website isn't logged in to start.gg");
    expect(toggle('Alice')).toHaveAttribute('aria-checked', 'false');
  });

  test("can't be changed once redemption has started", async () => {
    events = [singles, { ...redemption, started: true }];
    await renderPage();
    expect(toggle('Alice')).toBeDisabled();
    expect(toggle('Bob')).toBeDisabled();
    expect(toggle('Bob')).toHaveAttribute('aria-checked', 'true'); // still shows who is in it
    expect(toggle('Alice')).toHaveAttribute('title', 'Redemption Bracket has started');
  });

  test('lists who to offer it to, best placed first, until they are in', async () => {
    server = [...server, makeAttendee('4', 'Dan')];
    offered = [{ playerId: '1', name: 'Alice', placement: 9 }, { playerId: '4', name: 'Dan', placement: 13 }];
    await renderPage();
    expect(get.mock.calls.some(([url]) => /\/api\/redemption\/offers\?tournament=octagon$/.test(url))).toBe(true);
    await click(view(/Offer redemption 2/));
    expect(screen.getByText('Out of singles, not in redemption, and placed below the top 8 (20 entrants). Best placed first.')).toBeInTheDocument();
    const rows = screen.getAllByRole('row').slice(1).map(r => [
      within(r).getAllByRole('cell')[0].textContent, within(r).getAllByRole('cell')[2].textContent,
    ]);
    expect(rows).toEqual([['Alice', '9th'], ['Dan', '13th']]);

    // Alice stays where she was, so Dan's row doesn't move under the pointer.
    await click(toggle('Alice'));
    expect(toggle('Alice')).toHaveAttribute('aria-checked', 'true');
    expect(screen.getAllByRole('row').slice(1).map(r => within(r).getAllByRole('cell')[0].textContent)).toEqual(['Alice', 'Dan']);
    expect(view(/Offer redemption 1/)).toHaveAttribute('aria-pressed', 'true');

    await click(view(/Everyone/));
    await click(view(/Offer redemption 1/));
    expect(screen.queryByText('Alice')).not.toBeInTheDocument();
  });

  test('says when there is no one to offer it to', async () => {
    await renderPage();
    await click(view(/Offer redemption 0/));
    expect(screen.getByText(/placed below the top 8 \(20 entrants\)\. No one right now\./)).toBeInTheDocument();
  });

  test('opens on the view a link asks for', async () => {
    window.history.pushState({}, '', '/attendees?view=offer');
    await renderPage();
    expect(view(/Offer redemption/)).toHaveAttribute('aria-pressed', 'true');
    window.history.pushState({}, '', '/');
  });

  test('has no one to offer it to once it has started', async () => {
    events = [singles, { ...redemption, started: true }];
    offered = [{ playerId: '1', name: 'Alice', placement: 9 }];
    await renderPage();
    expect(screen.queryByRole('button', { name: /Offer redemption/ })).not.toBeInTheDocument();
  });

  test("heads its column Redemption, whatever the event's name", async () => {
    await renderPage();
    expect(screen.getByRole('columnheader', { name: 'Redemption' })).toBeInTheDocument();
    expect(screen.queryByRole('columnheader', { name: 'Redemption Bracket' })).not.toBeInTheDocument();
  });

  test('is only offered when the tournament has a redemption bracket', async () => {
    events = [singles];
    await renderPage();
    expect(screen.queryByRole('switch', { name: /in Redemption Bracket/ })).not.toBeInTheDocument();
  });

  test('warns when the login expires, without waiting for a click', async () => {
    await renderPage();
    expect(screen.queryByText(/has expired/)).not.toBeInTheDocument();
    connected = false;
    expired = true;
    await tick(SESSION_REFRESH_MS);
    expect(screen.getByRole('status')).toHaveTextContent("The website's start.gg login (alieb) has expired");
    expect(screen.getByRole('status')).toHaveTextContent('octagon login --server');
  });

  test('warns at once when a click finds the login expired', async () => {
    await renderPage();
    put.mockImplementationOnce(async () => {
      connected = false;
      expired = true;
      return { ok: false, json: async () => ({ error: "the website's start.gg login has expired or was never set up", code: 'not_logged_in' }) };
    });
    await click(toggle('Alice'));
    await tick(0);
    expect(latestNotice()?.text).toContain('Alice not added to redemption');
    expect(screen.getByRole('status')).toHaveTextContent('has expired');
  });

  test('explains how to log in when the website is not logged in', async () => {
    const view = await renderPage();
    expect(screen.queryByText(/octagon login/)).not.toBeInTheDocument();
    view.unmount();
    connected = false;
    await renderPage();
    expect(screen.getByText(/octagon login --server/)).toBeInTheDocument();
  });
});

describe('removing a player from the tournament', () => {
  const menuButton = (tag: string) => screen.getByRole('button', { name: `More for ${tag}` });
  const removeButton = async (tag: string) => {
    await click(menuButton(tag));
    return screen.getByRole('menuitem', { name: 'Remove from tournament…' });
  };
  const confirm = (tag: string) => screen.getByRole('group', { name: `Remove ${tag} from the tournament?` });

  test('asks on the page first, and Cancel keeps them', async () => {
    await renderPage();
    await click(await removeButton('Alice'));
    expect(confirm('Alice')).toHaveTextContent('Remove from tournament?');
    await click(within(confirm('Alice')).getByRole('button', { name: 'Cancel' }));
    expect(del).not.toHaveBeenCalled();
    expect(menuButton('Alice')).toBeInTheDocument();
  });

  test('removes them on start.gg and from the list', async () => {
    await renderPage();
    const stale = server; // start.gg's list may still have them for a while
    del.mockImplementationOnce(async () => ok({ removed: true }));
    await click(await removeButton('Alice'));
    await click(within(confirm('Alice')).getByRole('button', { name: 'Remove' }));
    expect(del.mock.calls[0][0]).toMatch(/\/api\/attendees\/p1$/);
    expect(screen.queryByText('Alice')).not.toBeInTheDocument();
    expect(screen.getByRole('heading', { name: 'Players (2)' })).toBeInTheDocument();
    expect(breakdown()).toHaveTextContent('0 of 2 checked in');

    server = stale;
    await tick(REFRESH_MS);
    expect(screen.queryByText('Alice')).not.toBeInTheDocument();
    await tick(REMOVED_MS);
    expect(screen.getByText('Alice')).toBeInTheDocument();
  });

  test('says why when start.gg refuses, and keeps them', async () => {
    await renderPage();
    del.mockResolvedValueOnce({ ok: false, json: async () => ({ error: "the website's start.gg login has expired" }) });
    await click(await removeButton('Bob'));
    await click(within(confirm('Bob')).getByRole('button', { name: 'Remove' }));
    expect(latestNotice()?.text).toContain("Bob not removed: the website's start.gg login has expired");
    expect(screen.getByText('Bob')).toBeInTheDocument();
    expect(menuButton('Bob')).toBeInTheDocument();
  });
});

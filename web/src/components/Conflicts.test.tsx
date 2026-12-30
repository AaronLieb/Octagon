import type { Mock } from 'vitest';
import React from 'react';
import { act, fireEvent, render, screen, within } from '@testing-library/react';
import Conflicts, { EXPIRIES } from './Conflicts';
import { latestNotice } from '../utils/notifications';

const originalFetch = global.fetch;
const attendees = [
  { id: '1', gamerTag: 'Cat', firstName: '', lastName: '', playerId: '33' },
  { id: '2', gamerTag: 'Alice', firstName: '', lastName: '', playerId: '11' },
  { id: '3', gamerTag: 'Bob', firstName: '', lastName: '', playerId: '22' },
];
let conflicts: any[];
let biases: any[];

const requests = (method: string) =>
  (global.fetch as Mock).mock.calls.filter(([, init]) => init?.method === method);
const body = (method: string, i = 0) => JSON.parse(requests(method)[i][1].body);
const settle = () => act(async () => {});
const click = async (el: HTMLElement) => { fireEvent.click(el); await settle(); };
const addForm = () => within(screen.getByRole('region', { name: 'Add a conflict' }));
const biasForm = () => within(screen.getByRole('region', { name: 'Add a rating bias' }));
const pick = (name: string) => fireEvent.change(addForm().getByRole('combobox', { name: 'Players' }), {
  target: { value: attendees.find(a => a.gamerTag === name)!.playerId },
});

beforeEach(async () => {
  conflicts = [];
  biases = [];
  global.fetch = vi.fn(async (url: any) => {
    const u = String(url);
    const data = u.includes('/attendees') ? { attendees } : u.includes('/biases') ? { biases } : { conflicts };
    return { ok: true, json: async () => data };
  }) as any;
});

afterEach(() => {
  global.fetch = originalFetch;
});

const renderPage = async () => {
  render(<Conflicts />);
  await settle();
};

test('keeps a group of players apart', async () => {
  vi.spyOn(Date, 'now').mockReturnValue(Date.UTC(2999, 0, 1));
  await renderPage();
  expect(addForm().getByRole('button', { name: 'Add conflict' })).toBeDisabled();
  pick('Alice');
  pick('Bob');
  pick('Cat');
  // Players are listed alphabetically, and only once.
  expect(within(addForm().getByRole('combobox', { name: 'Players' })).getAllByRole('option')).toHaveLength(1);
  await click(addForm().getByRole('button', { name: 'P3' }));
  fireEvent.change(addForm().getByLabelText('Round'), { target: { value: 'LR1' } });
  fireEvent.change(addForm().getByLabelText('Expires'), { target: { value: String(EXPIRIES[2].ms) } });
  fireEvent.change(addForm().getByLabelText('Reason'), { target: { value: ' crew ' } });
  await click(addForm().getByRole('button', { name: 'Add conflict' }));

  expect(body('POST')).toEqual({
    players: [{ id: '11', name: 'Alice' }, { id: '22', name: 'Bob' }, { id: '33', name: 'Cat' }],
    priority: 3, reason: 'crew', round: 'LR1', expiration: new Date(Date.UTC(2999, 0, 8)).toISOString(),
  });
  // The form empties for the next one.
  expect(addForm().queryByRole('button', { name: 'Remove Alice' })).not.toBeInTheDocument();
  (Date.now as Mock).mockRestore();
});

test('makes two players play, as a set request', async () => {
  await renderPage();
  await click(addForm().getByRole('button', { name: 'Must play' }));
  pick('Alice');
  pick('Bob');
  expect(addForm().getByRole('combobox', { name: 'Players' })).toBeDisabled();
  await click(addForm().getByRole('button', { name: 'R1' }));
  await click(addForm().getByRole('button', { name: 'Add set request' }));
  expect(body('POST')).toMatchObject({ priority: -1, expiration: null, round: null });
});

test('explains strictness and biases', async () => {
  await renderPage();
  expect(addForm().getByText('Higher is stricter. P1 gives way if keeping it would change the seeding a lot.')).toBeInTheDocument();
  expect(biasForm().getByText(/\+1 seeds a player to last one more losers round than their rating says/)).toBeInTheDocument();
  expect(addForm().getByPlaceholderText('Carpool, roommates…')).toBeInTheDocument();
});

test('lists conflicts as the server orders them, newest first, and deletes by ID', async () => {
  conflicts = [
    { id: 'b', players: [{ id: '1', name: 'X' }, { id: '2', name: 'Y' }], reason: 'rivals', priority: -2, expiration: '', created: '2999-01-03T10:00:00Z', round: 'WR2' },
    { id: 'a', players: [{ id: '3', name: 'P' }, { id: '4', name: 'Q' }, { id: '5', name: 'R' }], reason: 'crew', priority: 3, expiration: '', created: '', round: null },
  ];
  await renderPage();
  const toggle = screen.getByRole('button', { name: 'Saved (2)' });
  expect(toggle).toHaveAttribute('aria-expanded', 'false');
  expect(screen.queryByText('rivals')).not.toBeInTheDocument(); // collapsed at first

  await click(toggle);
  expect(toggle).toHaveAttribute('aria-expanded', 'true');
  const rows = screen.getAllByRole('row').slice(1);
  expect(rows[0]).toHaveTextContent('X & YMust play R2WR2rivals');
  expect(rows[1]).toHaveTextContent('P, Q, RKeep apart P3AnycrewNever');

  await click(screen.getByRole('button', { name: 'More for P, Q, R' }));
  await click(screen.getByRole('menuitem', { name: 'Delete conflict' }));
  expect(requests('DELETE')[0][0]).toMatch(/\/api\/conflicts\/a$/);

  await click(toggle);
  expect(screen.queryByText('crew')).not.toBeInTheDocument();
});

test('saves, lists and deletes rating biases', async () => {
  biases = [{ playerId: '22', name: 'Bob', spr: -1, reason: 'sandbagging' }];
  await renderPage();
  expect(screen.getByText('−1')).toHaveAttribute('title', 'Seeded 1 placement group worse than their rating');

  fireEvent.change(biasForm().getByLabelText('Player'), { target: { value: '11' } });
  for (const bad of ['0', '6', '-5.5', '']) {
    fireEvent.change(biasForm().getByLabelText('SPR bias'), { target: { value: bad } });
    expect(biasForm().getByRole('button', { name: 'Save bias' })).toBeDisabled();
  }
  fireEvent.change(biasForm().getByLabelText('SPR bias'), { target: { value: '1.5' } });
  fireEvent.change(biasForm().getByLabelText('Reason'), { target: { value: 'won a regional' } });
  await click(biasForm().getByRole('button', { name: 'Save bias' }));
  expect(body('POST')).toEqual({ playerId: '11', name: 'Alice', spr: 1.5, reason: 'won a regional', expiration: null });

  await click(screen.getByRole('button', { name: "More for Bob's bias" }));
  await click(screen.getByRole('menuitem', { name: 'Delete bias' }));
  expect(requests('DELETE')[0][0]).toMatch(/\/api\/biases\/22$/);
});

test('says what failed', async () => {
  await renderPage();
  (global.fetch as Mock).mockResolvedValueOnce({ ok: false, json: async () => ({ error: 'disk full' }) });
  pick('Alice');
  pick('Bob');
  await click(addForm().getByRole('button', { name: 'Add conflict' }));
  expect(latestNotice()?.text).toMatch(/Conflict not saved: disk full/);
  // What was entered is kept, to try again.
  expect(addForm().getByRole('button', { name: 'Remove Alice' })).toBeInTheDocument();
});

test('opened again, shows the conflicts it last loaded while it loads the latest', async () => {
  conflicts = [{ id: 'a', players: [{ id: '3', name: 'P' }, { id: '4', name: 'Q' }], reason: 'crew', priority: 3, expiration: '', created: '', round: null }];
  const { unmount } = render(<Conflicts />);
  await settle();
  unmount();
  global.fetch = jest.fn(() => new Promise(() => {})) as any; // start.gg slow
  render(<Conflicts />);
  expect(screen.getByRole('button', { name: 'Saved (1)' })).toBeInTheDocument();
});

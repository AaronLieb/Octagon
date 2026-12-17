import React from 'react';
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import Conflicts from './Conflicts';

const originalFetch = global.fetch;
const attendees = [
  { id: '1', gamerTag: 'Alice', firstName: '', lastName: '', playerId: '11' },
  { id: '2', gamerTag: 'Bob', firstName: '', lastName: '', playerId: '22' },
];
let conflicts: any[];

const requests = (method: string) =>
  (global.fetch as jest.Mock).mock.calls.filter(([, init]) => init?.method === method);

beforeEach(() => {
  conflicts = [];
  global.fetch = jest.fn(async (url: any) => ({
    ok: true,
    json: async () => (String(url).includes('/attendees') ? { attendees } : { conflicts }),
  })) as any;
});

afterEach(() => {
  global.fetch = originalFetch;
});

test('sends and shows expirations in the local time zone', async () => {
  const local = '2999-01-02T15:04';
  const instant = new Date(2999, 0, 2, 15, 4);
  conflicts = [
    { id: 'a', player1: 'X', player2: 'Y', reason: '', priority: 1, expiration: instant.toISOString(), round: null },
  ];
  render(<Conflicts />);

  expect(await screen.findByText(/Jan 2, 2999.*3:04/)).toBeInTheDocument();

  await screen.findAllByRole('option', { name: 'Alice' });
  const [player1, player2] = screen.getAllByRole('combobox');
  fireEvent.change(player1, { target: { value: '11' } });
  fireEvent.change(player2, { target: { value: '22' } });
  fireEvent.change(screen.getByTitle(/no expiration/), { target: { value: local } });
  fireEvent.click(screen.getByText('Add Conflict'));

  await waitFor(() => expect(requests('POST')).toHaveLength(1));
  const body = JSON.parse(requests('POST')[0][1].body);
  expect(body).toMatchObject({ player1: 'Alice', player2Id: '22', expiration: instant.toISOString() });
  await screen.findByText('Add Conflict');
});

test('deletes a conflict by its ID', async () => {
  conflicts = ['a', 'b'].map(id => ({
    id, player1: `${id}1`, player2: `${id}2`, reason: '', priority: 1, expiration: '', round: null,
  }));
  render(<Conflicts />);
  fireEvent.click((await screen.findAllByText('Delete'))[1]);

  await waitFor(() => expect(requests('DELETE')).toHaveLength(1));
  expect(requests('DELETE')[0][0]).toMatch(/\/api\/conflicts\/b$/);
  await screen.findAllByText('Delete');
});

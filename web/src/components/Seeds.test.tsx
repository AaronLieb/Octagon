import React from 'react';
import { act, fireEvent, render, screen, within } from '@testing-library/react';
import Seeds from './Seeds';

const originalFetch = global.fetch;
const ok = (body: any) => ({ ok: true, json: async () => body });

const seeding = {
  seeds: [
    { seed: 1, id: '1', name: 'Alice', rating: 50, ratingSeed: 1 },
    { seed: 2, id: '3', name: 'Cat', rating: 45, ratingSeed: 3, bias: { ratio: 1.5, reason: 'sandbagging online' } },
    { seed: 3, id: '2', name: 'Bob', rating: 40, ratingSeed: 2 },
    { seed: 4, id: '4', name: 'Dan', rating: 0, ratingSeed: 4, unrated: true },
  ],
  unresolved: [
    { players: [{ id: '1', name: 'Alice' }, { id: '4', name: 'Dan' }], priority: 2, reason: 'recently played', request: false, meets: ['WR1', 'LR2'] },
    { players: [{ id: '3', name: 'Cat' }, { id: '2', name: 'Bob' }], priority: -1, reason: 'rivals', request: true, round: 'WR2', meets: [] },
  ],
};
let publish: jest.Mock;

const click = (el: HTMLElement) => act(async () => { fireEvent.click(el); });
const row = (name: string) => screen.getByText(name, { selector: '.name' }).closest('tr') as HTMLElement;

beforeEach(() => {
  publish = jest.fn(async () => ok({ message: 'ok' }));
  global.fetch = jest.fn(async (url: any, init: any) => (String(url).endsWith('/api/seed/publish') ? publish(url, init) : ok(seeding))) as any;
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
  const [, init] = (global.fetch as jest.Mock).mock.calls[0];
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
  expect(row('Cat')).toHaveTextContent('×1.5 sandbagging online');
  expect(row('Dan')).toHaveTextContent('no rating');
  expect(screen.getByRole('status')).toHaveTextContent("Couldn't fetch a rating for Dan");
});

test('asks on the page before publishing', async () => {
  await generate();
  await click(screen.getByRole('button', { name: 'Publish to start.gg' }));
  const confirm = screen.getByRole('group', { name: 'Confirm publishing' });
  expect(confirm).toHaveTextContent("Replace Ultimate Singles's seeding on start.gg with these 4, with 2 unresolved conflicts?");
  await click(within(confirm).getByRole('button', { name: 'Cancel' }));
  expect(publish).not.toHaveBeenCalled();

  await click(screen.getByRole('button', { name: 'Publish to start.gg' }));
  await click(screen.getByRole('button', { name: 'Publish' }));
  expect(JSON.parse(publish.mock.calls[0][1].body).players.map((p: any) => p.name)).toEqual(['Alice', 'Cat', 'Bob', 'Dan']);
  expect(screen.getByText('Published 4 seeds to Ultimate Singles on start.gg.')).toBeInTheDocument();
});

test('says why publishing failed', async () => {
  publish.mockResolvedValueOnce({ ok: false, json: async () => ({ error: 'no longer in the bracket: Dan' }) });
  await generate();
  await click(screen.getByRole('button', { name: 'Publish to start.gg' }));
  await click(screen.getByRole('button', { name: 'Publish' }));
  expect(screen.getByText(/no longer in the bracket: Dan/)).toBeInTheDocument();
  expect(screen.queryByText(/Published/)).not.toBeInTheDocument();
});

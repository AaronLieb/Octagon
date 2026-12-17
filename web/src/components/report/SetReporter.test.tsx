import React from 'react';
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { SetReporter } from './SetReporter';
import { Set } from '../../types';

const set: Set = {
  id: 100,
  player1: { name: 'Alice', id: 1 },
  player2: { name: 'Bob', id: 2 },
  round: 'WR1',
  entrant1: 11,
  entrant2: 22,
  p1Char: 'Mario',
  isRedemption: false,
};

const characters = [{ id: 1302, name: 'Mario', aliases: [] }, { id: 1746, name: 'Random', aliases: [] }];

const key = (k: string) => fireEvent.keyDown(window, { key: k });
const originalFetch = global.fetch;
let report: jest.Mock;

const renderReporter = async () => {
  const onBack = jest.fn();
  render(<SetReporter set={set} tournament="octagon" onBack={onBack} />);
  await screen.findAllByText('Mario'); // characters have loaded
  return onBack;
};

beforeEach(() => {
  report = jest.fn().mockResolvedValue({ ok: true, json: async () => ({}) });
  global.fetch = jest.fn((url: any, init?: any) =>
    String(url).includes('/api/characters')
      ? Promise.resolve({ ok: true, json: async () => ({ characters }) })
      : report(url, init)
  ) as any;
});

afterEach(() => {
  global.fetch = originalFetch;
});

test('reports games with the characters in use', async () => {
  const onBack = await renderReporter();
  key('j');
  key('k');
  key('j');
  key('Enter');

  await waitFor(() => expect(onBack).toHaveBeenCalled());
  const [url, init] = report.mock.calls[0];
  expect(url).toContain('/api/sets/report?tournament=octagon');
  expect(JSON.parse(init.body)).toEqual({
    setId: 100,
    games: [1, 2, 1].map(winner => ({ winner, p1Char: 'Mario', p2Char: '' })),
  });
});

test('pressing Enter twice reports once', async () => {
  const onBack = await renderReporter();
  key('j');
  key('j');
  key('Enter');
  key('Enter');

  await waitFor(() => expect(onBack).toHaveBeenCalled());
  expect(report).toHaveBeenCalledTimes(1);
});

test('does not report an unfinished set', async () => {
  await renderReporter();
  key('j');
  key('Enter');

  expect(await screen.findByText(/invalid score/i)).toBeInTheDocument();
  expect(report).not.toHaveBeenCalled();
});

test('shows why reporting failed and allows another try', async () => {
  report.mockResolvedValueOnce({ ok: false, json: async () => ({ error: 'start.gg is down' }) });
  const onBack = await renderReporter();
  key('j');
  key('j');
  key('Enter');
  expect(await screen.findByText(/start.gg is down/)).toBeInTheDocument();
  expect(onBack).not.toHaveBeenCalled();

  key('Enter');
  await waitFor(() => expect(onBack).toHaveBeenCalled());
});

test('Backspace undoes the last game', async () => {
  await renderReporter();
  key('j');
  key('j');
  expect(screen.getByText('2 - 0')).toBeInTheDocument();
  key('Backspace');
  expect(screen.getByText('1 - 0')).toBeInTheDocument();
});

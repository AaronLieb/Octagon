import React from 'react';
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { SetReporter } from './SetReporter';
import { Set } from '../../types';

const set: Set = {
  id: 100,
  player1: { name: 'Alice', id: 1 },
  player2: { name: 'Bob', id: 2 },
  round: 'WR1',
  state: 2,
  entrant1: 11,
  entrant2: 22,
  p1Char: 'Mario',
  isRedemption: false,
};

const characters = [{ id: 1302, name: 'Mario', aliases: [] }, { id: 1746, name: 'Random', aliases: [] }];

const key = (k: string) => fireEvent.keyDown(window, { key: k });
const originalFetch = global.fetch;
let report: jest.Mock;

const renderReporter = (props: Partial<Set> = {}) => {
  const onReported = jest.fn();
  render(<SetReporter set={{ ...set, ...props }} onBack={jest.fn()} onReported={onReported} />);
  return onReported;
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
  const onReported = renderReporter();
  key('j');
  key('k');
  key('j');
  key('Enter');

  await waitFor(() => expect(onReported).toHaveBeenCalled());
  const [url, init] = report.mock.calls[0];
  expect(url).toMatch(/\/api\/sets\/report$/);
  expect(JSON.parse(init.body)).toEqual({
    setId: 100,
    entrant1: 11,
    entrant2: 22,
    replace: false,
    games: [1, 2, 1].map(winner => ({ winner, p1Char: 'Mario', p2Char: '' })),
  });
});

test('shows the stock icon of each character', async () => {
  const { container } = render(
    <SetReporter set={{ ...set, p2Char: 'Random' }} onBack={jest.fn()} onReported={jest.fn()} />
  );
  await waitFor(() => expect(container.querySelectorAll('img')).toHaveLength(10));
  const icons = Array.from(container.querySelectorAll('img')).map(i => i.getAttribute('src'));
  expect(icons.slice(0, 2)).toEqual(['/characters/1302.webp', '/characters/1746.webp']);
});

test('pressing Enter twice reports once', async () => {
  const onReported = renderReporter();
  key('j');
  key('j');
  key('Enter');
  key('Enter');

  await waitFor(() => expect(onReported).toHaveBeenCalled());
  expect(report).toHaveBeenCalledTimes(1);
});

test('does not report an unfinished set', async () => {
  renderReporter();
  key('j');
  key('Enter');

  expect(await screen.findByText(/invalid score/i)).toBeInTheDocument();
  expect(report).not.toHaveBeenCalled();
});

test('shows why reporting failed and allows another try', async () => {
  report.mockResolvedValueOnce({ ok: false, json: async () => ({ error: 'start.gg is down' }) });
  const onReported = renderReporter();
  key('j');
  key('j');
  key('Enter');
  expect(await screen.findByText(/start.gg is down/)).toBeInTheDocument();
  expect(onReported).not.toHaveBeenCalled();

  key('Enter');
  await waitFor(() => expect(onReported).toHaveBeenCalled());
});

test('Backspace undoes the last game', async () => {
  renderReporter();
  key('j');
  key('j');
  expect(screen.getByText('2 - 0')).toBeInTheDocument();
  key('Backspace');
  expect(screen.getByText('1 - 0')).toBeInTheDocument();
});

test('replaces the result only of a set opened as completed', async () => {
  const onReported = renderReporter({ state: 3 });
  key('k');
  key('k');
  key('Enter');
  await waitFor(() => expect(onReported).toHaveBeenCalled());
  const body = JSON.parse(report.mock.calls[0][1].body);
  expect(body.replace).toBe(true);
  expect(body.games.map((g: any) => g.winner)).toEqual([2, 2]);
});

test('can be used without a keyboard', async () => {
  const onReported = renderReporter();
  const win = (name: string) => fireEvent.click(screen.getAllByText(name, { selector: '.player-label' })[0]);
  win('Alice');
  win('Bob');
  fireEvent.click(screen.getByRole('button', { name: 'Undo' }));
  expect(screen.getByText('1 - 0')).toBeInTheDocument();

  fireEvent.click(screen.getByLabelText('Game 1 character for Bob'));
  fireEvent.click(screen.getByText('← Cancel'));
  fireEvent.click(screen.getByLabelText('Game 1 character for Bob'));
  fireEvent.click(await screen.findByText('Random'));

  win('Alice');
  fireEvent.click(screen.getByText('Submit Set'));
  await waitFor(() => expect(onReported).toHaveBeenCalled());
  expect(JSON.parse(report.mock.calls[0][1].body).games).toEqual(
    [1, 1].map(winner => ({ winner, p1Char: 'Mario', p2Char: 'Random' }))
  );
});

// Regression: typing a tournament name or pressing Cmd+A entered games.
test('ignores keys meant for something else', () => {
  renderReporter();
  const input = document.body.appendChild(document.createElement('input'));
  fireEvent.keyDown(input, { key: 'a' });
  input.remove();
  fireEvent.keyDown(window, { key: 'a', metaKey: true });
  fireEvent.keyDown(window, { key: 'j', repeat: true });
  fireEvent.keyDown(screen.getByText('← Back'), { key: 'Enter' });
  expect(screen.getByText('0 - 0')).toBeInTheDocument();
  expect(screen.queryByText(/invalid score/i)).not.toBeInTheDocument();
});

test('reports a DQ only on submit, instead of the games', async () => {
  const onReported = renderReporter();
  key('j');
  fireEvent.click(screen.getByRole('button', { name: 'DQ Bob' }));
  fireEvent.click(screen.getByRole('button', { name: 'DQ Alice' })); // changed their mind
  expect(screen.getByText('DQ - W')).toBeInTheDocument();
  key('j'); // games can't be entered for a DQ
  expect(report).not.toHaveBeenCalled();

  fireEvent.click(screen.getByText('Submit DQ: Bob wins'));
  await waitFor(() => expect(onReported).toHaveBeenCalled());
  expect(JSON.parse(report.mock.calls[0][1].body)).toEqual({
    setId: 100, entrant1: 11, entrant2: 22, replace: false, dq: 1, games: [],
  });
});

test.each([
  ['clicking it again', () => fireEvent.click(screen.getByRole('button', { name: 'DQ Bob' }))],
  ['undo', () => key('Backspace')],
])('%s cancels a DQ and keeps the games', (_, cancel) => {
  renderReporter();
  key('j');
  fireEvent.click(screen.getByRole('button', { name: 'DQ Bob' }));
  expect(screen.getByText('W - DQ')).toBeInTheDocument();
  cancel();
  expect(screen.getByText('1 - 0')).toBeInTheDocument();
});

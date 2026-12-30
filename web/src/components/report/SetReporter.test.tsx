import type { Mock } from 'vitest';
import React from 'react';
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { SetReporter } from './SetReporter';
import { Set, Stream } from '../../types';
import { latestNotice } from '../../utils/notifications';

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
let report: Mock;
let savedGames: Mock;
let assignStream: Mock;
const ok = (body: any) => ({ ok: true, json: async () => body });

const renderReporter = (props: Partial<Set> = {}, streams: Stream[] = []) => {
  const onReported = vi.fn();
  render(<SetReporter set={{ ...set, ...props }} streams={streams} onBack={vi.fn()} onReported={onReported} />);
  return onReported;
};

beforeEach(() => {
  localStorage.clear();
  report = vi.fn().mockResolvedValue(ok({}));
  savedGames = vi.fn().mockResolvedValue(ok({ games: [] }));
  assignStream = vi.fn().mockResolvedValue(ok({}));
  global.fetch = vi.fn((url: any, init?: any) => {
    if (String(url).includes('/api/characters')) return Promise.resolve(ok({ characters }));
    if (/\/api\/sets\/\d+\/games/.test(String(url))) return savedGames(url, init);
    if (String(url).includes('/api/sets/stream')) return assignStream(url, init);
    return report(url, init);
  }) as any;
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
    <SetReporter set={{ ...set, p2Char: 'Random' }} onBack={vi.fn()} onReported={vi.fn()} />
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
  await waitFor(() => expect(latestNotice()).toMatchObject({ tone: 'error', text: expect.stringMatching(/not reported: start.gg is down/) }));
  expect(onReported).not.toHaveBeenCalled();

  key('Enter');
  await waitFor(() => expect(onReported).toHaveBeenCalled());
  expect(latestNotice()).toMatchObject({ tone: 'ok', text: expect.stringMatching(/^Reported .* 2 - 0 /) });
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

test('a reported set opens with its games and characters, to edit them', async () => {
  savedGames.mockResolvedValue(ok({ games: [
    { winner: 1, p1Char: 'Mario', p2Char: 'Fox', p1Stocks: 2, p2Stocks: 0 },
    { winner: 2, p1Char: 'Mario', p2Char: 'Fox', p1Stocks: 0, p2Stocks: 1 },
    { winner: 1, p1Char: 'Mario', p2Char: 'Fox', p1Stocks: 1, p2Stocks: 0 },
  ] }));
  const onReported = renderReporter({ state: 3 });
  expect(await screen.findByText('2 - 1')).toBeInTheDocument();
  expect(screen.getByLabelText('Game 2 character for Bob')).toHaveTextContent('Fox');

  // Bob won game 1, not Alice, and Alice won games 4 and 5.
  fireEvent.click(screen.getAllByText('Bob', { selector: '.player-label' })[0]);
  expect(screen.getByText('1 - 2')).toBeInTheDocument();
  key('j');
  key('j');
  key('Enter');
  await waitFor(() => expect(onReported).toHaveBeenCalled());
  const body = JSON.parse(report.mock.calls[0][1].body);
  expect(body.replace).toBe(true);
  expect(body.games.map((g: any) => [g.winner, g.p1Char, g.p2Char])).toEqual([
    [2, 'Mario', 'Fox'], [2, 'Mario', 'Fox'], [1, 'Mario', 'Fox'], [1, 'Mario', 'Fox'], [1, 'Mario', 'Fox'],
  ]);
});

test('can be used without a keyboard', async () => {
  const onReported = renderReporter();
  // Each game's row: clicking a game already entered changes its winner.
  const win = (name: string, game: number) => fireEvent.click(screen.getAllByText(name, { selector: '.player-label' })[game - 1]);
  win('Alice', 1);
  win('Bob', 2);
  fireEvent.click(screen.getByRole('button', { name: 'Undo' }));
  expect(screen.getByText('1 - 0')).toBeInTheDocument();

  fireEvent.click(screen.getByLabelText('Game 1 character for Bob'));
  fireEvent.click(screen.getByText('← Cancel'));
  fireEvent.click(screen.getByLabelText('Game 1 character for Bob'));
  fireEvent.click(await screen.findByText('Random'));

  win('Alice', 2);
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

// Once a player has 3 wins the set is over in any format: no game can follow.
test('no game can be entered after a player has 3 wins', () => {
  renderReporter();
  'jkjj'.split('').forEach(key);
  expect(screen.getByText('3 - 1')).toBeInTheDocument();

  'dkajDKAJqe'.split('').forEach(key);
  fireEvent.click(screen.getAllByText('Bob', { selector: '.player-label' })[4]);
  fireEvent.click(screen.getAllByText('Alice', { selector: '.player-label' })[4]);
  expect(screen.getByText('3 - 1')).toBeInTheDocument();
  expect(screen.queryByText('← Cancel')).not.toBeInTheDocument(); // no character to choose
  expect(screen.getByLabelText('Game 5 character for Bob')).toBeDisabled();
  expect(screen.getByLabelText('Game 4 character for Bob')).toBeEnabled(); // games played can be fixed

  // Undoing the last game opens the rest again.
  key('Backspace');
  key('k');
  expect(screen.getByText('2 - 2')).toBeInTheDocument();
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

describe('stream sets', () => {
  const satellite = { id: 1453783, name: 'satellitesmash' };
  const neturtle = { id: 1453784, name: 'neturtle' };
  const saveButton = () => screen.queryByRole('button', { name: 'Save Progress' });
  const unsaved = () => saveButton()!.classList.contains('unsaved');
  const save = () => key('s');

  test('a set not on stream has no Save Progress, and S does nothing', async () => {
    const onReported = renderReporter({}, [satellite]);
    expect(saveButton()).not.toBeInTheDocument();
    key('j');
    key('j');
    save();
    await waitFor(() => expect(savedGames).toHaveBeenCalled());
    expect(report).not.toHaveBeenCalled();
    expect(onReported).not.toHaveBeenCalled();
  });

  test('Save Progress, or S, saves the score without finishing the set', async () => {
    const onReported = renderReporter({ stream: satellite }, [satellite]);
    await waitFor(() => expect(savedGames).toHaveBeenCalled());
    expect(unsaved()).toBe(false); // 0 - 0, nothing to save

    key('j');
    expect(unsaved()).toBe(true);
    save();
    await waitFor(() => expect(report).toHaveBeenCalledTimes(1));
    expect(JSON.parse(report.mock.calls[0][1].body)).toEqual({
      setId: 100, entrant1: 11, entrant2: 22, progress: true, games: [{ winner: 1, p1Char: 'Mario', p2Char: '' }],
    });
    await waitFor(() => expect(unsaved()).toBe(false));
    expect(onReported).not.toHaveBeenCalled(); // still reporting it

    key('k');
    expect(unsaved()).toBe(true);
    fireEvent.click(saveButton()!);
    await waitFor(() => expect(report).toHaveBeenCalledTimes(2));
    expect(JSON.parse(report.mock.calls[1][1].body).games).toHaveLength(2);

    // Enter still submits the whole set.
    key('j');
    key('Enter');
    await waitFor(() => expect(onReported).toHaveBeenCalled());
    expect(JSON.parse(report.mock.calls[2][1].body).progress).toBeUndefined();
  });

  test('undoing back to 0 - 0 can be saved too', async () => {
    savedGames.mockResolvedValue(ok({ games: [{ winner: 1, p1Char: '', p2Char: '' }] }));
    renderReporter({ stream: satellite }, [satellite]);
    await waitFor(() => expect(unsaved()).toBe(false));
    key('Backspace');
    expect(unsaved()).toBe(true);
    save();
    await waitFor(() => expect(report).toHaveBeenCalled());
    expect(JSON.parse(report.mock.calls[0][1].body).games).toEqual([]);
  });

  test('carries on from a saved score', async () => {
    savedGames.mockResolvedValue(ok({ games: [{ winner: 2, p1Char: 'Mario', p2Char: 'Random' }, { winner: 1, p1Char: 'Mario', p2Char: 'Random' }] }));
    renderReporter({ stream: satellite }, [satellite]);
    expect(await screen.findByText('1 - 1')).toBeInTheDocument();
    expect(savedGames.mock.calls[0][0]).toMatch(/\/api\/sets\/100\/games\?entrant1=11&entrant2=22$/);
    expect(unsaved()).toBe(false);
  });

  test('a saved score does not replace games already entered', async () => {
    let answer: (r: any) => void = () => {};
    savedGames.mockImplementation(() => new Promise(resolve => { answer = resolve; }));
    renderReporter({ stream: satellite }, [satellite]);
    key('j');
    await waitFor(() => expect(savedGames).toHaveBeenCalled());
    answer(ok({ games: [{ winner: 2, p1Char: '', p2Char: '' }] }));
    await waitFor(() => expect(unsaved()).toBe(true));
    expect(screen.getByText('1 - 0')).toBeInTheDocument();
  });

  test('puts the set on a stream, or takes it off', async () => {
    renderReporter({}, [satellite, neturtle]);
    const option = (name: string) => screen.getByRole('button', { name });
    expect(option('Off')).toHaveAttribute('aria-pressed', 'true');

    fireEvent.click(option('neturtle'));
    expect(option('neturtle')).toHaveAttribute('aria-pressed', 'true');
    expect(saveButton()).toBeInTheDocument();
    await waitFor(() => expect(assignStream).toHaveBeenCalledTimes(1));
    expect(JSON.parse(assignStream.mock.calls[0][1].body)).toEqual({ setId: 100, entrant1: 11, entrant2: 22, streamId: 1453784 });

    fireEvent.click(option('Off'));
    await waitFor(() => expect(assignStream).toHaveBeenCalledTimes(2));
    expect(JSON.parse(assignStream.mock.calls[1][1].body).streamId).toBe(0);
    expect(saveButton()).not.toBeInTheDocument();
  });

  test('a failed stream change is undone, and says why', async () => {
    assignStream.mockResolvedValueOnce({ ok: false, json: async () => ({ error: 'start.gg is down' }) });
    renderReporter({}, [satellite]);
    fireEvent.click(screen.getByRole('button', { name: 'satellitesmash' }));
    await waitFor(() => expect(latestNotice()?.text).toMatch(/Couldn't change .*'s stream: start.gg is down/));
    expect(screen.getByRole('button', { name: 'Off' })).toHaveAttribute('aria-pressed', 'true');
  });

  test('no streams on start.gg: no stream choice', () => {
    renderReporter();
    expect(screen.queryByRole('group', { name: 'Stream' })).not.toBeInTheDocument();
  });

  test('a DQ cannot be saved as progress', async () => {
    renderReporter({ stream: satellite }, [satellite]);
    fireEvent.click(screen.getByRole('button', { name: 'DQ Bob' }));
    expect(saveButton()).toBeDisabled();
    save();
    await waitFor(() => expect(savedGames).toHaveBeenCalled());
    expect(report).not.toHaveBeenCalled();
  });
});

describe('the Submit button', () => {
  const submit = () => screen.getByRole('button', { name: /^Submit/ });

  test.each([
    ['', false], ['j', false], ['jj', true], ['jkj', true], ['jkjk', false], ['jkjkj', true], ['jjj', true], ['kkk', true],
    // The set was over before the last game.
    ['jjk', false], ['kkj', false], ['kkjjj', true],
    // After 3 wins no more games go in: these stay 3 - 0 and 3 - 1.
    ['jjjkk', true], ['jjkjk', true],
  ])('after %p: enabled %p', (keys, enabled) => {
    renderReporter();
    keys.split('').filter(Boolean).forEach(key);
    expect(submit()).toHaveProperty('disabled', !enabled);
  });

  test('is enabled for a DQ whatever the games', () => {
    renderReporter();
    key('j');
    fireEvent.click(screen.getByRole('button', { name: 'DQ Bob' }));
    expect(submit()).toBeEnabled();
  });

  test('says why a game after the set was won can’t be submitted', () => {
    renderReporter();
    'jjk'.split('').forEach(key);
    expect(submit()).toHaveAttribute('title', expect.stringMatching(/winner must win the last game/));
    key('Enter');
    expect(screen.getByRole('alert')).toHaveTextContent(/winner must win the last game/);
    expect(report).not.toHaveBeenCalled();
  });

  test('Enter on an unfinished score still says why', () => {
    renderReporter();
    key('j');
    key('Enter');
    expect(screen.getByRole('alert')).toHaveTextContent(/Invalid score/);
    expect(report).not.toHaveBeenCalled();
  });
});

describe('keyboard shortcuts', () => {
  const toggle = () => screen.getByRole('button', { name: /keyboard shortcuts/ });
  const shown = () => document.getElementById('shortcuts') !== null;

  test('are hidden until asked for, and that is remembered', () => {
    const { unmount } = render(<SetReporter set={set} onBack={vi.fn()} onReported={vi.fn()} />);
    expect(shown()).toBe(false);
    expect(toggle()).toHaveTextContent('Show keyboard shortcuts');
    expect(toggle()).toHaveAttribute('aria-expanded', 'false');

    fireEvent.click(toggle());
    expect(shown()).toBe(true);
    expect(document.getElementById('shortcuts')).toHaveTextContent('A/J P1 Win');
    // Q and E still pick characters, but aren't listed.
    expect(document.getElementById('shortcuts')).toHaveTextContent('Shift+A/Shift+J P1 Char');
    expect(document.getElementById('shortcuts')).not.toHaveTextContent(/\bQ\b|\bE\b/);
    expect(toggle()).toHaveTextContent('Hide keyboard shortcuts');

    unmount();
    renderReporter();
    expect(shown()).toBe(true);
    fireEvent.click(toggle());
    expect(shown()).toBe(false);
  });

  test('work while hidden', async () => {
    const onReported = renderReporter();
    key('j');
    key('j');
    key('Enter');
    await waitFor(() => expect(onReported).toHaveBeenCalled());
  });
});

test('Shift+Enter neither saves nor submits', async () => {
  const onReported = renderReporter({ stream: { id: 5, name: 'satellitesmash' } }, [{ id: 5, name: 'satellitesmash' }]);
  key('j');
  key('j');
  fireEvent.keyDown(window, { key: 'Enter', shiftKey: true });
  await waitFor(() => expect(savedGames).toHaveBeenCalled());
  expect(report).not.toHaveBeenCalled();
  expect(onReported).not.toHaveBeenCalled();
});

// The cells to click for a player, one a game.
const cells = (name: string) => screen.getAllByText(name, { selector: '.player-label' });

test('a game lost can be given to the other player', async () => {
  savedGames.mockResolvedValue(ok({ games: [{ winner: 1, p1Char: 'Mario', p2Char: '', p1Stocks: 2, p2Stocks: 0 }] }));
  const onReported = renderReporter();
  await screen.findByText('1 - 0');
  key('j');
  fireEvent.click(cells('Bob')[0]);
  expect(screen.getByText('1 - 1')).toBeInTheDocument();
  key('k');
  key('k');
  key('Enter');

  await waitFor(() => expect(onReported).toHaveBeenCalled());
  const games = JSON.parse(report.mock.calls[0][1].body).games;
  expect(games.map((g: any) => g.winner)).toEqual([2, 1, 2, 2]);
  // The stocks saved were Alice's, who no longer won it.
  expect(games[0]).toEqual({ winner: 2, p1Char: 'Mario', p2Char: '' });
});

test("a game can't be given to a player if the set would be over before the games after it", async () => {
  const onReported = renderReporter();
  key('j');
  key('j');
  key('k');
  key('j');
  // Alice winning game 3 would make it 3 - 0, with game 4 after.
  expect(screen.getByTitle(/Alice can't win game 3/)).toHaveAttribute('aria-disabled', 'true');
  fireEvent.click(cells('Alice')[2]);
  expect(screen.getByText('3 - 1')).toBeInTheDocument();
  // The set is over, so a win enters no more games.
  fireEvent.click(cells('Alice')[0]);
  expect(screen.getByText('3 - 1')).toBeInTheDocument();
  // Bob can win game 1, though: 2 - 2.
  fireEvent.click(cells('Bob')[0]);
  expect(screen.getByText('2 - 2')).toBeInTheDocument();
  key('Enter');
  expect(onReported).not.toHaveBeenCalled();
});

test("clicking a player's win enters the next game for them", () => {
  renderReporter();
  key('j');
  key('k');
  fireEvent.click(cells('Alice')[0]);
  expect(screen.getByText('2 - 1')).toBeInTheDocument();
});

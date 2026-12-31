import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { Stream } from './Stream';
import { Clip, FutureSet, Set, StreamPage, WatcherStatus } from '../../types';
import { mergeManual } from './manual';
import { latestNotice } from '../../utils/notifications';

const set = (id: number, p1: string, p2: string, extra: Partial<Set> = {}): Set => ({
  id, entrant1: id * 10 + 1, entrant2: id * 10 + 2, state: 1, round: 'Winners Round 2', isRedemption: false,
  player1: { name: p1, id: id * 10 + 1 }, player2: { name: p2, id: id * 10 + 2 }, ...extra,
});

const streams = [{ id: 5, name: 'satellitesmash', twitch: true }, { id: 6, name: 'neturtle', twitch: true }];
type WatcherChange = Partial<Omit<WatcherStatus, 'clips'>> & { clips?: (Partial<Clip> & Pick<Clip, 'id' | 'game' | 'caption' | 'seconds' | 'at'>)[] };

/** A watcher's status as the API sends it: a clip from an older watcher has no kind, and zeros. */
const status = ({ clips = [], ...change }: WatcherChange): WatcherStatus => ({
  streamId: 5, setId: 1, swapped: false, playing: false, stocks: [0, 0], characters: ['', ''], percents: [-1, -1],
  games: [], lengths: [], ...change,
  clips: clips.map(c => ({ dealt: 0, koPercent: 0, stringMs: 0, inGame: 0, ...c })),
});

const page = ({ watcher, ...change }: Partial<Omit<StreamPage, 'watcher'>> & { watcher?: WatcherChange | null } = {}): StreamPage => ({
  streams, streamId: 5, current: set(1, 'Alice', 'Bob', { state: 2 }), games: [], manual: [], watched: null, swapped: false,
  queue: [set(2, 'Carol', 'Dan')], sets: [set(3, 'Erin', 'Frank'), set(4, 'Gus', 'Hal', { stream: streams[1] })], future: [],
  watcher: watcher ? status(watcher) : null, ...change,
});

const won = (...winners: (1 | 2)[]) => winners.map(winner => ({ winner, p1Char: '', p2Char: '' }));

let posts: { path: string; body: any }[];
function serve(...answers: StreamPage[]) {
  posts = [];
  // The API merges what was entered by hand over the first page's games.
  const watched = answers[0].watched ?? answers[0].games;
  const fetchMock = vi.fn(async (url: any, init?: any) => {
    const path = new URL(String(url)).pathname;
    if (init?.method === 'POST') {
      const body = JSON.parse(init.body);
      posts.push({ path, body });
      if (path === '/api/stream/manual') return { ok: true, json: async () => ({ games: mergeManual(watched, body.games), manual: body.games }) };
      return { ok: true, json: async () => ({}) };
    }
    if (path.endsWith('/games')) return { ok: true, json: async () => ({ games: [] }) };
    if (path === '/api/characters') {
      return { ok: true, json: async () => ({ characters: [{ id: 1316, name: 'Palutena', aliases: [] }, { id: 1274, name: 'Captain Falcon', aliases: [] }] }) };
    }
    const body = answers.length > 1 ? answers.shift() : answers[0];
    return { ok: true, json: async () => body };
  });
  global.fetch = fetchMock as unknown as typeof fetch;
  return fetchMock;
}

beforeEach(() => localStorage.clear());

test('shows the set on stream, its sides, the queue and the chat', async () => {
  serve(page({
    swapped: true,
    games: [{ winner: 1, p1Char: 'Captain Falcon', p2Char: 'Palutena', p1Stocks: 2, p2Stocks: 0 }],
    watcher: {
      streamId: 5, setId: 1, swapped: true, playing: true, stocks: [2, 3], percents: [87, -1], characters: ['Palutena', 'Captain Falcon'],
      games: [1], lengths: [252],
    },
  }));
  render(<Stream />);
  const onStream = await screen.findByRole('region', { name: 'On stream' });
  expect(within(onStream).getByText('LIVE')).toBeInTheDocument();
  expect(within(onStream).getByTitle('On the left of the screen')).toHaveTextContent('Bob');
  expect(within(onStream).getByTitle('On the right of the screen')).toHaveTextContent('Alice');
  // Alice, entrant 1, won game 1 from the right.
  expect(within(onStream).getByTitle(/Games won/)).toHaveTextContent('0–1');
  const games = within(onStream).getByRole('list', { name: 'Games' });
  expect(within(games).getByRole('button', { name: 'Game 1: Alice won. Correct it' })).toHaveTextContent('Game 14:12Alice');
  expect(within(games).getByRole('button', { name: 'Game 2: in play. Report it' })).toHaveTextContent('2 stocks to 3');
  const left = within(games).getByRole('img', { name: 'Alice: 2 stocks of Captain Falcon' });
  await waitFor(() => expect(within(left).getAllByRole('presentation')).toHaveLength(2));
  expect(within(left).getAllByRole('presentation')[0]).toHaveAttribute('src', '/characters/1274.webp');
  expect(screen.getByText(/Watcher running · watching game 2/)).toBeInTheDocument();
  expect(within(onStream).getByLabelText('Bob: 87%')).toBeInTheDocument();
  expect(within(onStream).getByLabelText('Alice: percent not shown')).toBeInTheDocument();

  // The game being played, in stock icons: Bob's Palutena on the left, with 2.
  const bob = within(onStream).getByRole('img', { name: 'Bob: 2 stocks of Palutena' });
  await waitFor(() => expect(within(bob).getAllByRole('presentation')).toHaveLength(2));
  expect(within(bob).getAllByRole('presentation')[0]).toHaveAttribute('src', '/characters/1316.webp');
  expect(within(within(onStream).getByRole('img', { name: 'Alice: 3 stocks of Captain Falcon' })).getAllByRole('presentation')).toHaveLength(3);

  const queue = screen.getByRole('region', { name: 'Queue' });
  expect(within(queue).getByText(/Carol/)).toHaveTextContent('Carol vs Dan');
  expect(within(queue).getByText('Ready: both free')).toBeInTheDocument();

  const chat = screen.getByTitle('satellitesmash chat');
  expect(chat).toHaveAttribute('src', expect.stringContaining('twitch.tv/embed/satellitesmash/chat?parent=localhost'));
});

test('shows stocks as dots without the character, and both players\' stocks on time', async () => {
  serve(page({ games: [{ winner: 2, p1Char: '', p2Char: '', p1Stocks: 1, p2Stocks: 2 }] }));
  render(<Stream />);
  const games = await screen.findByRole('list', { name: 'Games' });
  const bob = within(games).getByRole('img', { name: 'Bob: 2 stocks' });
  expect(within(bob).getAllByTestId('stock-dot')).toHaveLength(2);
  expect(within(games).getByText('on time, to 1')).toBeInTheDocument();
});

test('shows ? for stocks nobody knows', async () => {
  serve(page({ games: won(2) }));
  render(<Stream />);
  const games = await screen.findByRole('list', { name: 'Games' });
  expect(within(games).getByTitle("The stocks left aren't known")).toHaveTextContent('?');
});

test('says when no watcher is running, and when it has stopped', async () => {
  serve(page());
  const { unmount } = render(<Stream />);
  expect(await screen.findByText(/No stream watcher is running/)).toBeInTheDocument();
  expect(screen.queryByRole('region', { name: 'Needs you' })).not.toBeInTheDocument();
  unmount();

  serve(page({ watcher: { streamId: 5, setId: 1, swapped: false, playing: false, stocks: [0, 0], games: [], problem: 'A TO has reported this set, so the watcher has stopped.' } }));
  render(<Stream />);
  const needs = await screen.findByRole('region', { name: 'Needs you' });
  expect(within(needs).getByRole('alert')).toHaveTextContent('A TO has reported this set');
});

const watching = { streamId: 5, setId: 1, swapped: false, playing: false, stocks: [0, 0] as [number, number] };

test('asks about a game the watcher was unsure of', async () => {
  serve(page({ games: won(1), watcher: { ...watching, games: [1], unsure: 2, problem: 'Game 2: the game took only 40 seconds: did the players reset it?' } }), page({ games: won(1), watcher: { ...watching, games: [1] } }));
  render(<Stream />);
  const needs = await screen.findByRole('region', { name: 'Needs you' });
  expect(within(needs).getByRole('alert')).toHaveTextContent("Game 2: the watcher isn't sure who won");
  expect(within(needs).getByRole('alert')).toHaveTextContent('The game took only 40 seconds: did the players reset it? It carries on from game 3');
  expect(screen.getByRole('button', { name: /Game 2: not reported/ })).toHaveTextContent('Watcher unsure');

  await userEvent.click(within(needs).getByRole('button', { name: 'Cancel game' }));
  await waitFor(() => expect(posts).toHaveLength(1));
  expect(posts[0]).toEqual({ path: '/api/stream/watchers/replayed', body: { setId: 1, game: 2 } });
  expect(within(needs).getByText(/All clear/)).toBeInTheDocument();
});

test('reports an unsure game by hand', async () => {
  serve(page({ games: won(1), watcher: { ...watching, games: [1], unsure: 2, problem: 'Game 2: a quit.' } }));
  render(<Stream />);
  expect(screen.queryByRole('region', { name: 'Report by hand' })).not.toBeInTheDocument();
  await userEvent.click(await screen.findByRole('button', { name: 'Report game 2' }));
  const reporter = screen.getByRole('region', { name: 'Report by hand' });
  expect(within(reporter).getByText(/Saved as you go/)).toHaveTextContent('Saved as you go. ✎ marks what you entered: it wins over the watcher.');
  expect(within(reporter).queryByRole('button', { name: 'Save Progress' })).not.toBeInTheDocument();
  expect(within(reporter).queryByRole('group', { name: 'Stream' })).not.toBeInTheDocument();
  await userEvent.click(within(reporter).getByRole('button', { name: 'Close' }));
  expect(screen.queryByRole('region', { name: 'Report by hand' })).not.toBeInTheDocument();
});

test('opens the report by hand from a game', async () => {
  serve(page({ games: won(1) }));
  render(<Stream />);
  await userEvent.click(await screen.findByRole('button', { name: 'Game 1: Alice won. Correct it' }));
  expect(screen.getByRole('region', { name: 'Report by hand' })).toBeInTheDocument();
  expect(screen.getByRole('button', { name: 'Game 1: Alice won. Correct it' })).toHaveClass('chosen');
});

test('says when start.gg keeps refusing the score', async () => {
  serve(page({ watcher: { ...watching, games: [1], retrying: { since: '2026-12-22T21:41:00-08:00', tries: 3, error: "can't reach start.gg" } } }));
  render(<Stream />);
  const needs = await screen.findByRole('region', { name: 'Needs you' });
  expect(within(needs).getByRole('alert')).toHaveTextContent(/isn't saved on start.gg yet.*can't reach start.gg.*3 tries so far/);
});

test('swaps sides', async () => {
  serve(page(), page({ swapped: true }));
  render(<Stream />);
  const onStream = await screen.findByRole('region', { name: 'On stream' });
  await userEvent.click(within(onStream).getByRole('button', { name: /Swap sides/ }));
  await waitFor(() => expect(posts).toHaveLength(1));
  expect(posts[0]).toEqual({ path: '/api/stream/watchers/swap', body: { setId: 1, swapped: true } });
  expect(within(onStream).getByTitle('On the left of the screen')).toHaveTextContent('Bob');
});

test('marks the set on stream a best of 3', async () => {
  serve(page({ current: set(1, 'Alice', 'Bob', { state: 2, bestOf: 5 }), games: won(1, 1) }),
    page({ current: set(1, 'Alice', 'Bob', { state: 2, bestOf: 3 }), games: won(1, 1) }));
  render(<Stream />);
  const onStream = await screen.findByRole('region', { name: 'On stream' });
  const bestOf = within(onStream).getByRole('group', { name: 'Best of' });
  expect(within(bestOf).getByRole('button', { name: 'Bo5' })).toHaveAttribute('aria-pressed', 'true');
  expect(within(bestOf).getByRole('button', { name: 'Bo3' })).toHaveAttribute('aria-pressed', 'false');
  const games = within(onStream).getByRole('list', { name: 'Games' });
  expect(within(games).getAllByRole('listitem')).toHaveLength(5);
  expect(within(onStream).queryByText('Set decided')).not.toBeInTheDocument();

  await userEvent.click(within(bestOf).getByRole('button', { name: 'Bo3' }));
  await waitFor(() => expect(posts).toHaveLength(1));
  expect(posts[0]).toEqual({ path: '/api/stream/watchers/bestof', body: { setId: 1, bestOf: 3 } });
  expect(within(bestOf).getByRole('button', { name: 'Bo3' })).toHaveAttribute('aria-pressed', 'true');
  expect(within(games).getAllByRole('listitem')).toHaveLength(3);
  expect(within(games).getAllByRole('listitem')[2]).toHaveTextContent('Game 3Not needed');
  expect(within(onStream).getByText('Set decided')).toBeInTheDocument();
});

test('marks a best of 3 set on stream a best of 5', async () => {
  serve(page({ current: set(1, 'Alice', 'Bob', { state: 2, bestOf: 3, isRedemption: true }) }),
    page({ current: set(1, 'Alice', 'Bob', { state: 2, bestOf: 5, isRedemption: true }) }));
  render(<Stream />);
  const onStream = await screen.findByRole('region', { name: 'On stream' });
  const bestOf = within(onStream).getByRole('group', { name: 'Best of' });
  expect(within(bestOf).getByRole('button', { name: 'Bo3' })).toHaveAttribute('aria-pressed', 'true');
  await userEvent.click(within(bestOf).getByRole('button', { name: 'Bo3' }));
  expect(posts).toHaveLength(0);

  await userEvent.click(within(bestOf).getByRole('button', { name: 'Bo5' }));
  await waitFor(() => expect(posts).toHaveLength(1));
  expect(posts[0]).toEqual({ path: '/api/stream/watchers/bestof', body: { setId: 1, bestOf: 5 } });
  expect(within(onStream).getByRole('list', { name: 'Games' }).children).toHaveLength(5);
});

test('takes a set without its length for a best of 5', async () => {
  serve(page());
  render(<Stream />);
  const onStream = await screen.findByRole('region', { name: 'On stream' });
  expect(within(onStream).getByRole('button', { name: 'Bo5' })).toHaveAttribute('aria-pressed', 'true');
});

test("asks a TO to check the sides when the characters don't say who is who", async () => {
  const unsure = { ...watching, playing: true, games: [], checkSides: true, characters: ['Palutena', 'Captain Falcon'] as [string, string] };
  serve(page({ watcher: unsure }), page({ swapped: true, watcher: { ...unsure, swapped: true, checkSides: false } }));
  render(<Stream />);
  const needs = await screen.findByRole('region', { name: 'Needs you' });
  expect(within(needs).getByRole('alert')).toHaveTextContent(
    "Check the players' sidesWhat they've played before doesn't say who is who. The watcher has Alice as Palutena on the left and Bob as Captain Falcon on the right.");
  await userEvent.click(within(needs).getByRole('button', { name: 'Swap sides' }));
  await waitFor(() => expect(posts).toHaveLength(1));
  expect(posts[0]).toEqual({ path: '/api/stream/watchers/swap', body: { setId: 1, swapped: true } });
  expect(within(needs).getByText(/All clear/)).toBeInTheDocument();
});

test("takes a TO's word that the sides are right", async () => {
  serve(page({ watcher: { ...watching, playing: true, games: [], checkSides: true } }), page({ watcher: { ...watching, playing: true, games: [] } }));
  render(<Stream />);
  const needs = await screen.findByRole('region', { name: 'Needs you' });
  expect(within(needs).getByRole('alert')).toHaveTextContent('The watcher has Alice on the left and Bob on the right.');
  await userEvent.click(within(needs).getByRole('button', { name: "They're right" }));
  await waitFor(() => expect(posts).toHaveLength(1));
  expect(posts[0]).toEqual({ path: '/api/stream/watchers/swap', body: { setId: 1, swapped: false } });
  expect(within(needs).getByText(/All clear/)).toBeInTheDocument();
});

test('finishes a set at its score', async () => {
  serve(page({ games: won(2, 1, 2) }));
  render(<Stream />);
  const onStream = await screen.findByRole('region', { name: 'On stream' });
  await userEvent.click(within(onStream).getByRole('button', { name: /More for Alice vs Bob/ }));
  await userEvent.click(screen.getByRole('menuitem', { name: 'Finish set: Bob wins 2 – 1' }));
  await waitFor(() => expect(posts).toHaveLength(1));
  expect(posts[0]).toEqual({ path: '/api/stream/finish', body: { setId: 1, entrant1: 11, entrant2: 12 } });
});

test("can't finish a set nobody has won", async () => {
  serve(page({ games: won(1) }));
  render(<Stream />);
  const onStream = await screen.findByRole('region', { name: 'On stream' });
  await userEvent.click(within(onStream).getByRole('button', { name: /More for Alice vs Bob/ }));
  expect(screen.getByRole('menuitem', { name: /Finish set \(1 – 0/ })).toBeDisabled();
});

test('queues sets and takes them off', async () => {
  serve(page());
  render(<Stream />);
  const add = await screen.findByRole('region', { name: 'Add to queue' });
  expect(within(add).queryByRole('list')).not.toBeInTheDocument();
  await userEvent.type(within(add).getByRole('searchbox'), 'erin');
  expect(within(add).queryByText('Gus vs Hal')).not.toBeInTheDocument();
  await userEvent.click(within(add).getByRole('button', { name: 'Queue' }));
  await waitFor(() => expect(posts).toHaveLength(1));
  expect(posts[0]).toEqual({ path: '/api/sets/stream', body: { setId: 3, entrant1: 31, entrant2: 32, streamId: 5 } });

  const queue = screen.getByRole('region', { name: 'Queue' });
  await userEvent.click(within(queue).getByRole('button', { name: 'More for Carol vs Dan' }));
  await userEvent.click(screen.getByRole('menuitem', { name: 'Take off stream' }));
  await waitFor(() => expect(posts).toHaveLength(2));
  expect(posts[1].body).toEqual({ setId: 2, entrant1: 21, entrant2: 22, streamId: 0 });
});

test('a set on another stream can be moved here', async () => {
  serve(page());
  render(<Stream />);
  const add = await screen.findByRole('region', { name: 'Add to queue' });
  await userEvent.type(within(add).getByRole('searchbox'), 'gus');
  const row = within(add).getByText('Gus vs Hal').closest('li') as HTMLElement;
  expect(within(row).getByText('neturtle')).toBeInTheDocument();
  expect(within(row).getByRole('button', { name: 'Move here' })).toBeInTheDocument();
});

const waiting = (id: number, extra: Partial<FutureSet> = {}): FutureSet => ({
  id, round: 'Winners Semi-Final', isRedemption: false,
  slots: [{ player: { name: 'Ivy', id: 91 } }, { source: 'Winner of Erin vs Frank' }], ...extra,
});

test('queues a set still waiting on a player', async () => {
  serve(page({ future: [waiting(8)] }));
  render(<Stream />);
  const add = await screen.findByRole('region', { name: 'Add to queue' });
  await userEvent.type(within(add).getByRole('searchbox'), 'winner of erin');
  const row = within(add).getByText('Winner of Erin vs Frank').closest('li') as HTMLElement;
  expect(row).toHaveTextContent('Ivy vs Winner of Erin vs Frank');
  expect(within(row).getByText('Waiting on players')).toBeInTheDocument();
  await userEvent.click(within(row).getByRole('button', { name: 'Queue' }));
  await waitFor(() => expect(posts).toHaveLength(1));
  expect(posts[0]).toEqual({ path: '/api/sets/stream/future', body: { tournament: 'octagon', setId: 8, streamId: 5 } });
});

test('shows sets waiting on players at the end of the queue, and takes them off', async () => {
  serve(page({ future: [waiting(8, { stream: streams[0], planned: true }), waiting(9, { stream: streams[1] }), waiting(10)] }));
  render(<Stream />);
  const queue = await screen.findByRole('region', { name: 'Queue' });
  expect(within(queue).getByRole('heading')).toHaveTextContent('1 queued, 1 waiting on players');
  const later = within(queue).getByRole('list', { name: 'Waiting on players' });
  expect(within(later).getAllByRole('listitem')).toHaveLength(1);
  expect(later).toHaveTextContent('2Winners Semi-Final');
  expect(later).toHaveTextContent('Ivy vs Winner of Erin vs Frank');
  expect(within(later).getByText('Goes on stream once both players are in')).toBeInTheDocument();

  await userEvent.click(within(later).getByRole('button', { name: 'More for Ivy vs Winner of Erin vs Frank' }));
  await userEvent.click(screen.getByRole('menuitem', { name: 'Take off stream' }));
  await waitFor(() => expect(posts).toHaveLength(1));
  expect(posts[0]).toEqual({ path: '/api/sets/stream/future', body: { tournament: 'octagon', setId: 8, streamId: 0 } });
});

test('picks a stream and remembers it', async () => {
  const fetchMock = serve(page(), page({ streamId: 6, current: set(4, 'Gus', 'Hal'), queue: [], sets: [] }));
  render(<Stream />);
  await userEvent.click(await screen.findByRole('button', { name: 'neturtle' }));
  await waitFor(() => expect(fetchMock).toHaveBeenLastCalledWith(expect.stringContaining('stream=6'), expect.anything()));
  expect(await screen.findByTitle('On the left of the screen')).toHaveTextContent('Gus');
  expect(localStorage.getItem('stream')).toBe('neturtle');
});

test('says when the tournament has no streams', async () => {
  serve(page({ streams: [], streamId: 0, current: null, queue: [] }));
  render(<Stream />);
  expect(await screen.findByText(/no streams on start.gg/)).toBeInTheDocument();
});

test('says who holds up a queued set', async () => {
  serve(page({ sets: [set(3, 'Carol', 'Erin', { player1: { name: 'Carol', id: 21 }, state: 2, startedAt: new Date(Date.now() - 12 * 60_000).toISOString() })] }));
  render(<Stream />);
  const queue = await screen.findByRole('region', { name: 'Queue' });
  expect(within(queue).getByText('Carol is playing Winners Round 2, 12 min in')).toBeInTheDocument();
});

test('shows the set that ended for a minute, then the next', async () => {
  const ended = {
    set: set(9, 'Ivy', 'Jules', { state: 3, round: 'Winners Final' }),
    games: won(1, 1, 2, 1),
    swapped: false,
    until: new Date(Date.now() + 42_000).toISOString(),
  };
  serve(page({ ended }));
  render(<Stream />);
  const onStream = await screen.findByRole('region', { name: 'On stream' });
  expect(within(onStream).getByText('FINAL')).toBeInTheDocument();
  expect(within(onStream).getByTitle(/Games won/)).toHaveTextContent('3–1');
  expect(within(onStream).queryByRole('button')).not.toBeInTheDocument();
  const pause = screen.getByRole('region', { name: 'Between sets' });
  expect(pause).toHaveTextContent('Next up: Alice vs Bob');
  expect(within(pause).getByTitle('Until the next set comes up')).toHaveTextContent(/0:4[12]/);

  await userEvent.click(within(pause).getByRole('button', { name: 'Bring it up now' }));
  expect(screen.queryByRole('region', { name: 'Between sets' })).not.toBeInTheDocument();
  expect(screen.getByRole('region', { name: 'On stream' })).toHaveTextContent('Alice');
});

test('shows the next set once the minute is up', async () => {
  serve(page({ ended: { set: set(9, 'Ivy', 'Jules', { state: 3 }), games: won(1, 1, 1), swapped: false, until: new Date(Date.now() - 1000).toISOString() } }));
  render(<Stream />);
  const onStream = await screen.findByRole('region', { name: 'On stream' });
  expect(within(onStream).getByText('LIVE')).toBeInTheDocument();
  expect(screen.queryByRole('region', { name: 'Between sets' })).not.toBeInTheDocument();
});

test('plays a clip of the set on stream from its game\'s timeline', async () => {
  const at = '2026-12-22T20:01:00-08:00';
  const clips = [
    { id: 7, game: 1, caption: 'GAME 1 · BOB TAKES A STOCK', seconds: 12, at, kind: 'stock' as const, entrant: 2 as const, dealt: 64, koPercent: 118, stringMs: 4200, inGame: 135 },
    { id: 8, game: 1, caption: 'GAME 1 · ALICE · 48% COMBO', seconds: 7, at, kind: 'combo' as const, entrant: 1 as const, dealt: 48, koPercent: -1, stringMs: 2000, inGame: 60 },
    { id: 9, game: 2, caption: 'GAME 2 · ALICE WINS IT', seconds: 9, at, kind: 'game' as const, entrant: 1 as const, dealt: 0, koPercent: 131, stringMs: 0, inGame: 200 },
    { id: 10, game: 2, caption: 'GAME 2 · ALICE TAKES A STOCK', seconds: 9, at, kind: 'stock' as const, entrant: 1 as const, dealt: -1, koPercent: -1, stringMs: 0, inGame: 100 },
    { id: 11, game: 2, caption: 'GAME 2 · BOB TAKES A STOCK', seconds: 9, at, kind: 'stock' as const, entrant: 2 as const, dealt: 30, koPercent: 166, koEstimated: true, stringMs: 4400, inGame: 150 },
  ];
  const games = [{ winner: 2 as const, p1Char: 'Palutena', p2Char: 'Palutena' }, { winner: 1 as const, p1Char: 'Palutena', p2Char: 'Captain Falcon' }];
  const watcher: WatcherChange = { streamId: 5, setId: 1, swapped: false, playing: false, stocks: [0, 0] as [number, number], games: [2, 1], lengths: [271, 215], clips, clipsOf: 1 };
  serve(page({ games, watcher }), page({ games, watcher: { ...watcher, replaying: true } }));
  render(<Stream />);
  const replays = await screen.findByRole('region', { name: 'Replays' });
  const game1 = within(replays).getByRole('list', { name: 'Game 1' });
  expect(within(game1).getAllByRole('button').map(b => b.getAttribute('aria-label'))).toEqual([
    'Play on stream: Alice: a combo · 1:00. +48% in 2 s',
    'Play on stream: Bob takes a stock · 2:15. KO at 118%, after a combo of +64% in 4.2 s',
  ]);
  expect(game1).toHaveTextContent('+48%');
  expect(within(game1).getByRole('button', { name: /Bob takes a stock/ })).toHaveTextContent(/^118%\+64%/);
  expect(replays).toHaveTextContent('Game 1Bob won· a Palutena ditto4:31');
  const game2 = within(replays).getByRole('list', { name: 'Game 2' });
  expect(within(game2).getAllByRole('button').map(b => b.getAttribute('aria-label'))).toEqual([
    "Play on stream: Alice takes a stock · 1:40. The damage wasn't read",
    'Play on stream: Bob takes a stock · 2:30. KO at ~166%, after a combo of ~+30% in 4.4 s (not read clearly)',
    'Play on stream: Alice wins the game · 3:20. KO at 131%, in one hit',
  ]);
  expect(within(game2).getByRole('button', { name: /Alice wins the game/ })).toHaveTextContent(/^131%/);
  await userEvent.click(within(game2).getByRole('button', { name: /Alice wins the game/ }));
  await waitFor(() => expect(posts).toHaveLength(1));
  expect(posts[0]).toEqual({ path: '/api/stream/watchers/play', body: { streamId: 5, setId: 1, clip: 9 } });
  expect(within(game2).getByRole('button', { name: /Alice wins the game/ })).toHaveTextContent('Starting…');
});

test('puts moments close together side by side, each player in their own lane', async () => {
  const at = '2026-12-22T20:01:00-08:00';
  const moment = (id: number, entrant: 1 | 2, inGame: number) =>
    ({ id, game: 1, caption: '', seconds: 9, at, kind: 'stock' as const, entrant, dealt: 30, koPercent: 120, stringMs: 1000, inGame });
  const clips = [moment(7, 1, 60), moment(8, 1, 62), moment(9, 2, 61)];
  // Alice, entrant 1, is on the right of the screen: she's the bottom lane.
  const watcher: WatcherChange = { streamId: 5, setId: 1, swapped: true, playing: true, stocks: [2, 2] as [number, number], games: [], clips, clipsOf: 1 };
  serve(page({ swapped: true, watcher }));
  render(<Stream />);
  const game = await screen.findByRole('list', { name: 'Game 1' });
  const [first, other, second] = within(game).getAllByRole('button');
  const left = (b: HTMLElement) => parseFloat(b.style.left);
  // jsdom keeps every digit of a left, so allow for floating point's last one.
  expect(left(second) - left(first)).toBeGreaterThanOrEqual(84 - 1e-9);
  // The line spans 4:30 while the game is shorter, so moments stay put as it's played.
  expect(left(first)).toBeCloseTo(60 / 270 * (560 - 84), 0);
  expect(first).toHaveClass('bottom');
  expect(other).toHaveClass('top');
  expect(within(screen.getByRole('region', { name: 'Replays' })).getByText('In play')).toBeInTheDocument();
});

test('squeezes the line of a game longer than 4:30', async () => {
  const at = '2026-12-22T20:01:00-08:00';
  const clips = [{ id: 7, game: 1, caption: '', seconds: 9, at, kind: 'stock' as const, entrant: 1 as const, dealt: 30, koPercent: 120, stringMs: 1000, inGame: 300 }];
  const watcher: WatcherChange = { streamId: 5, setId: 1, swapped: false, playing: false, stocks: [0, 0] as [number, number], games: [1], lengths: [360], clips, clipsOf: 1 };
  serve(page({ games: [{ winner: 1 as const, p1Char: 'Palutena', p2Char: 'Greninja' }], watcher }));
  render(<Stream />);
  const game = await screen.findByRole('list', { name: 'Game 1' });
  const [mark] = within(game).getAllByRole('button');
  expect(parseFloat(mark.style.left)).toBeCloseTo(300 / 360 * (560 - 84), 0);
});

test("leaves room for the tag of a game's last moment, right of its marker", async () => {
  const at = '2026-12-22T20:01:00-08:00';
  const clips = [{ id: 7, game: 1, caption: '', seconds: 9, at, kind: 'game' as const, entrant: 1 as const, dealt: 64, koPercent: 118, stringMs: 4000, inGame: 175 }];
  const watcher: WatcherChange = { streamId: 5, setId: 1, swapped: false, playing: false, stocks: [0, 0] as [number, number], games: [1], lengths: [180], clips, clipsOf: 1 };
  serve(page({ games: [{ winner: 1 as const, p1Char: 'Palutena', p2Char: 'Greninja' }], watcher }));
  render(<Stream />);
  const game = await screen.findByRole('list', { name: 'Game 1' });
  const [mark] = within(game).getAllByRole('button');
  expect(mark).not.toHaveClass('flip');
  expect(parseFloat(mark.style.left) + 84).toBeLessThanOrEqual(560);
});

test('fits the line of a game shorter than 4:30 to it once it ends', async () => {
  const at = '2026-12-22T20:01:00-08:00';
  const clips = [{ id: 7, game: 1, caption: '', seconds: 9, at, kind: 'stock' as const, entrant: 1 as const, dealt: 30, koPercent: 120, stringMs: 1000, inGame: 90 }];
  const watcher: WatcherChange = { streamId: 5, setId: 1, swapped: false, playing: false, stocks: [0, 0] as [number, number], games: [1], lengths: [180], clips, clipsOf: 1 };
  serve(page({ games: [{ winner: 1 as const, p1Char: 'Palutena', p2Char: 'Greninja' }], watcher }));
  render(<Stream />);
  const game = await screen.findByRole('list', { name: 'Game 1' });
  const [mark] = within(game).getAllByRole('button');
  expect(parseFloat(mark.style.left)).toBeCloseTo(90 / 180 * (560 - 84), 0);
});

test('keeps the last set\'s clips until the next set starts', async () => {
  const clips = [{ id: 7, game: 1, caption: 'GAME 1 · ERIN TAKES A STOCK', seconds: 9, at: '2026-12-22T20:01:00-08:00' }];
  // The next set is up, but its first game hasn't started: the watcher still has set 3's clips.
  serve(page({ watcher: { streamId: 5, setId: 3, swapped: false, playing: false, stocks: [0, 0], games: [], clips, clipsOf: 3 } }));
  render(<Stream />);
  const replays = await screen.findByRole('region', { name: 'Replays' });
  expect(within(replays).getByRole('heading')).toHaveTextContent('Replays · Erin vs Frank');
  await userEvent.click(within(replays).getByRole('button', { name: /ERIN TAKES A STOCK/ }));
  await waitFor(() => expect(posts).toHaveLength(1));
  expect(posts[0].body).toEqual({ streamId: 5, setId: 3, clip: 7 });
});

test('shows clips from an API that doesn\'t say their set as the watcher\'s', async () => {
  const clips = [{ id: 7, game: 1, caption: 'GAME 1 · BOB TAKES A STOCK', seconds: 9, at: '2026-12-22T20:01:00-08:00' }];
  serve(page({ watcher: { streamId: 5, setId: 1, swapped: false, playing: true, stocks: [3, 2], games: [], clips } }));
  render(<Stream />);
  const replays = await screen.findByRole('region', { name: 'Replays' });
  expect(within(replays).getByRole('heading')).toHaveTextContent(/^Replays$/);
});

test('clears the set\'s replays from the menu, once confirmed', async () => {
  const clips = [
    { id: 7, game: 1, caption: 'GAME 1 · BOB TAKES A STOCK', seconds: 9, at: '2026-12-22T20:01:00-08:00' },
    { id: 8, game: 2, caption: 'GAME 2 · ALICE WINS IT', seconds: 9, at: '2026-12-22T20:09:00-08:00' },
  ];
  const watcher: WatcherChange = { streamId: 5, setId: 1, swapped: false, playing: false, stocks: [0, 0] as [number, number], games: [2, 1], clips, clipsOf: 1 };
  serve(page({ watcher }), page({ watcher: { ...watcher, clips: [], clipsOf: 0 } }));
  const confirm = vi.spyOn(window, 'confirm').mockReturnValueOnce(false).mockReturnValueOnce(true);
  render(<Stream />);
  const replays = await screen.findByRole('region', { name: 'Replays' });

  await userEvent.click(within(replays).getByRole('button', { name: 'More for the replays' }));
  await userEvent.click(screen.getByRole('menuitem', { name: 'Clear replays' }));
  expect(confirm).toHaveBeenLastCalledWith("Delete all 2 replays of Alice vs Bob? They can't be played again.");
  expect(posts).toHaveLength(0);

  await userEvent.click(within(replays).getByRole('button', { name: 'More for the replays' }));
  await userEvent.click(screen.getByRole('menuitem', { name: 'Clear replays' }));
  await waitFor(() => expect(posts).toHaveLength(1));
  expect(posts[0]).toEqual({ path: '/api/stream/watchers/clear', body: { streamId: 5, setId: 1 } });
  expect(screen.queryByRole('region', { name: 'Replays' })).not.toBeInTheDocument();
  confirm.mockRestore();
});

const fromWatcher = [{ winner: 1 as const, p1Char: 'Captain Falcon', p2Char: 'Palutena', p1Stocks: 2 }];

test('a character entered by hand is saved at once, marked, and can be given back to the watcher', async () => {
  serve(page({ games: fromWatcher, watched: fromWatcher }));
  render(<Stream />);
  await userEvent.click(await screen.findByRole('button', { name: 'Game 1: Alice won. Correct it' }));
  const reporter = screen.getByRole('region', { name: 'Report by hand' });
  expect(within(reporter).queryByText(/By hand/)).not.toBeInTheDocument();

  await userEvent.click(within(reporter).getByLabelText('Game 1 character for Bob'));
  await userEvent.click(await screen.findByText('Captain Falcon'));
  await waitFor(() => expect(posts).toHaveLength(1));
  expect(posts[0]).toEqual({ path: '/api/stream/manual', body: { setId: 1, entrant1: 11, entrant2: 12, games: [{ game: 1, p2Char: 'Captain Falcon' }] } });
  const report = screen.getByRole('region', { name: 'Report by hand' });
  expect(within(report).getByLabelText('Game 1 character for Bob')).toHaveTextContent('Captain Falcon');
  const clear = within(report).getByRole('button', { name: "Clear the character for Bob in game 1 entered by hand: back to the watcher's Palutena" });
  expect(clear.closest('.manual-tag')).toHaveTextContent('✎ By hand');

  await userEvent.click(clear);
  await waitFor(() => expect(posts).toHaveLength(2));
  expect(posts[1].body.games).toEqual([]);
  expect(within(report).getByLabelText('Game 1 character for Bob')).toHaveTextContent('Palutena');
  expect(within(report).queryByText(/By hand/)).not.toBeInTheDocument();
});

test('a result entered by hand wins over the watcher, and Undo gives it back', async () => {
  serve(page({ games: fromWatcher, watched: fromWatcher }));
  render(<Stream />);
  await userEvent.click(await screen.findByRole('button', { name: 'Game 1: Alice won. Correct it' }));
  const reporter = screen.getByRole('region', { name: 'Report by hand' });
  const undo = within(reporter).getByRole('button', { name: 'Undo' });
  expect(undo).toBeDisabled();

  await userEvent.click(within(reporter).getAllByText('Bob', { selector: '.player-label' })[0]);
  await waitFor(() => expect(posts).toHaveLength(1));
  expect(posts[0].body.games).toEqual([{ game: 1, winner: 2, p1Stocks: 0, p2Stocks: 0 }]);
  expect(within(reporter).getByText('0 - 1')).toBeInTheDocument();
  expect(within(reporter).getByRole('button', { name: "Clear the result of game 1 entered by hand: back to the watcher's Alice" })
    .closest('.manual-tag')).toHaveTextContent('Win by hand');

  await userEvent.click(within(reporter).getAllByText('Alice', { selector: '.player-label' })[1]);
  await waitFor(() => expect(posts).toHaveLength(2));
  expect(posts[1].body.games).toEqual([{ game: 1, winner: 2, p1Stocks: 0, p2Stocks: 0 }, { game: 2, winner: 1, p1Stocks: 0, p2Stocks: 0 }]);

  await userEvent.click(undo);
  await waitFor(() => expect(posts).toHaveLength(3));
  expect(posts[2].body.games).toEqual([{ game: 1, winner: 2, p1Stocks: 0, p2Stocks: 0 }]);
  await userEvent.click(undo);
  await waitFor(() => expect(posts).toHaveLength(4));
  expect(posts[3].body.games).toEqual([]);
  expect(within(reporter).getByText('1 - 0')).toBeInTheDocument();
  expect(undo).toBeDisabled();
});

test('shows what was entered by hand before, from the API', async () => {
  serve(page({
    games: [{ ...fromWatcher[0], p1Char: 'Palutena' }], watched: fromWatcher, manual: [{ game: 1, p1Char: 'Palutena' }],
  }));
  render(<Stream />);
  await userEvent.click(await screen.findByRole('button', { name: 'Game 1: Alice won. Correct it' }));
  const reporter = screen.getByRole('region', { name: 'Report by hand' });
  expect(within(reporter).getByLabelText('Game 1 character for Alice')).toHaveTextContent('Palutena');
  expect(within(reporter).getByRole('button', { name: "Clear the character for Alice in game 1 entered by hand: back to the watcher's Captain Falcon" })).toBeInTheDocument();
});

test("says when what was entered by hand is refused, and shows the API's games again", async () => {
  const fetchMock = serve(page({ games: fromWatcher, watched: fromWatcher }));
  const answer = fetchMock.getMockImplementation()!;
  fetchMock.mockImplementation(async (url: any, init?: any) => {
    if (init?.method === 'POST') return { ok: false, status: 400, json: async () => ({ error: 'enter who won game 2 before game 3' }) };
    return answer(url, init);
  });
  render(<Stream />);
  await userEvent.click(await screen.findByRole('button', { name: 'Game 1: Alice won. Correct it' }));
  const reporter = screen.getByRole('region', { name: 'Report by hand' });
  await userEvent.click(within(reporter).getAllByText('Bob', { selector: '.player-label' })[0]);
  await waitFor(() => expect(latestNotice()?.text).toBe("Couldn't save what you entered for Alice vs Bob: enter who won game 2 before game 3"));
  await waitFor(() => expect(within(reporter).getByText('1 - 0')).toBeInTheDocument());
});

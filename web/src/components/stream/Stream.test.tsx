import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { Stream } from './Stream';
import { Set, StreamPage } from '../../types';

const set = (id: number, p1: string, p2: string, extra: Partial<Set> = {}): Set => ({
  id, entrant1: id * 10 + 1, entrant2: id * 10 + 2, state: 1, round: 'Winners Round 2', isRedemption: false,
  player1: { name: p1, id: id * 10 + 1 }, player2: { name: p2, id: id * 10 + 2 }, ...extra,
});

const streams = [{ id: 5, name: 'satellitesmash', twitch: true }, { id: 6, name: 'neturtle', twitch: true }];
const page = (change: Partial<StreamPage> = {}): StreamPage => ({
  streams, streamId: 5, current: set(1, 'Alice', 'Bob', { state: 2 }), games: [], swapped: false,
  queue: [set(2, 'Carol', 'Dan')], sets: [set(3, 'Erin', 'Frank'), set(4, 'Gus', 'Hal', { stream: streams[1] })],
  watcher: null, ...change,
});

let posts: { path: string; body: any }[];
function serve(...answers: StreamPage[]) {
  posts = [];
  const fetchMock = jest.fn(async (url: any, init?: any) => {
    const path = new URL(String(url)).pathname;
    if (init?.method === 'POST') {
      posts.push({ path, body: JSON.parse(init.body) });
      return { ok: true, json: async () => ({}) };
    }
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
    watcher: { streamId: 5, setId: 1, swapped: true, playing: true, stocks: [2, 3], characters: ['Palutena', 'Captain Falcon'], games: [1] },
  }));
  render(<Stream />);
  const onStream = await screen.findByRole('region', { name: 'On stream' });
  expect(within(onStream).getByText('Playing')).toBeInTheDocument();
  expect(within(onStream).getByTitle('On the left of the screen')).toHaveTextContent('Bob');
  expect(within(onStream).getByTitle('On the right of the screen')).toHaveTextContent('Alice');
  // Alice, entrant 1, won game 1 from the right.
  expect(within(onStream).getByTitle(/Games won/)).toHaveTextContent('0 – 1');
  const games = within(onStream).getByRole('list', { name: 'Games' });
  expect(games).toHaveTextContent('Game 1Alice');
  const left = within(games).getByRole('img', { name: 'Alice: 2 stocks of Captain Falcon' });
  await waitFor(() => expect(within(left).getAllByRole('presentation')).toHaveLength(2));
  expect(within(left).getAllByRole('presentation')[0]).toHaveAttribute('src', '/characters/1274.webp');
  expect(within(onStream).getByText('Watching game 2: 2 – 3 stocks')).toBeInTheDocument();

  // The game being played, in stock icons: Bob's Palutena on the left, with 2.
  const bob = within(onStream).getByRole('img', { name: 'Bob: 2 stocks of Palutena' });
  await waitFor(() => expect(within(bob).getAllByRole('presentation')).toHaveLength(2));
  expect(within(bob).getAllByRole('presentation')[0]).toHaveAttribute('src', '/characters/1316.webp');
  expect(within(within(onStream).getByRole('img', { name: 'Alice: 3 stocks of Captain Falcon' })).getAllByRole('presentation')).toHaveLength(3);

  const queue = screen.getByRole('region', { name: 'Queue' });
  expect(within(queue).getByText('Carol vs Dan')).toBeInTheDocument();

  const chat = screen.getByTitle('satellitesmash chat');
  expect(chat).toHaveAttribute('src', expect.stringContaining('twitch.tv/embed/satellitesmash/chat?parent=localhost'));
});

test('shows stocks as dots without the character, and both players\' stocks on time', async () => {
  serve(page({ games: [{ winner: 2, p1Char: '', p2Char: '', p1Stocks: 1, p2Stocks: 2 }] }));
  render(<Stream />);
  const games = await screen.findByRole('list', { name: 'Games' });
  const bob = within(games).getByRole('img', { name: 'Bob: 2 stocks' });
  expect(within(bob).getAllByTestId('stock-dot')).toHaveLength(2);
  expect(within(games).getByRole('img', { name: 'Alice: 1 stock' })).toBeInTheDocument();
});

test('says when no watcher is running, and when it has stopped', async () => {
  serve(page());
  const { unmount } = render(<Stream />);
  expect(await screen.findByText(/No stream watcher is running/)).toBeInTheDocument();
  unmount();

  serve(page({ watcher: { streamId: 5, setId: 1, swapped: false, playing: false, stocks: [0, 0], games: [2], problem: 'Game 2: a timeout. Report this set by hand.' } }));
  render(<Stream />);
  expect(await screen.findByText(/Report this set by hand/)).toBeInTheDocument();
});

test('swaps sides', async () => {
  serve(page());
  render(<Stream />);
  const onStream = await screen.findByRole('region', { name: 'On stream' });
  await userEvent.click(within(onStream).getByRole('button', { name: /Swap sides/ }));
  await waitFor(() => expect(posts).toHaveLength(1));
  expect(posts[0]).toEqual({ path: '/api/stream/watchers/swap', body: { setId: 1, swapped: true } });
  expect(within(onStream).getByTitle('On the left of the screen')).toHaveTextContent('Bob');
});

const won = (...winners: (1 | 2)[]) => winners.map(winner => ({ winner, p1Char: '', p2Char: '' }));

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
  const row = within(add).getByText('Gus vs Hal').closest('li') as HTMLElement; // eslint-disable-line testing-library/no-node-access
  expect(within(row).getByText('neturtle')).toBeInTheDocument();
  expect(within(row).getByRole('button', { name: 'Move here' })).toBeInTheDocument();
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

import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { Stream } from './Stream';
import { StreamPage, StreamSet } from '../../types';

const set = (id: number, p1: string, p2: string, extra: Partial<StreamSet> = {}): StreamSet => ({
  id, entrant1: id * 10 + 1, entrant2: id * 10 + 2, state: 1, round: 'Winners Round 2', isRedemption: false,
  player1: { name: p1, id: id * 10 + 1 }, player2: { name: p2, id: id * 10 + 2 }, bestOf: 5, ...extra,
});

const streams = [{ id: 5, name: 'satellitesmash', twitch: true }, { id: 6, name: 'neturtle', twitch: true }];
const page = (change: Partial<StreamPage> = {}): StreamPage => ({
  streams, streamId: 5, current: set(1, 'Alice', 'Bob', { state: 2 }), swapped: false,
  queue: [set(2, 'Carol', 'Dan', { bestOf: 3 })], sets: [set(3, 'Erin', 'Frank'), set(4, 'Gus', 'Hal', { stream: streams[1] })],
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
    const body = answers.length > 1 ? answers.shift() : answers[0];
    return { ok: true, json: async () => body };
  });
  global.fetch = fetchMock as unknown as typeof fetch;
  return fetchMock;
}

beforeEach(() => localStorage.clear());

test('shows the set on stream, its sides, the queue and the chat', async () => {
  serve(page({ swapped: true, watcher: { streamId: 5, setId: 1, swapped: true, playing: true, stocks: [2, 3], games: [1] } }));
  render(<Stream />);
  const onStream = await screen.findByRole('region', { name: 'On stream' });
  expect(within(onStream).getByText('Playing')).toBeInTheDocument();
  expect(within(onStream).getByTitle('On the left of the screen')).toHaveTextContent('Bob');
  expect(within(onStream).getByTitle('On the right of the screen')).toHaveTextContent('Alice');
  // Alice, entrant 1, won game 1 from the right.
  expect(within(onStream).getByTitle(/Games won/)).toHaveTextContent('0 – 1');
  expect(within(onStream).getByText('Watching game 2: 2 – 3 stocks')).toBeInTheDocument();

  const queue = screen.getByRole('region', { name: 'Queue' });
  expect(within(queue).getByText('Carol vs Dan')).toBeInTheDocument();
  expect(within(queue).getByRole('button', { name: 'Bo3' })).toHaveAttribute('aria-pressed', 'true');

  const chat = screen.getByTitle('satellitesmash chat');
  expect(chat).toHaveAttribute('src', expect.stringContaining('twitch.tv/embed/satellitesmash/chat?parent=localhost'));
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

test('swaps sides and makes a set best of 3', async () => {
  serve(page());
  render(<Stream />);
  const onStream = await screen.findByRole('region', { name: 'On stream' });
  await userEvent.click(within(onStream).getByRole('button', { name: /Swap sides/ }));
  await userEvent.click(within(onStream).getByRole('button', { name: 'Bo3' }));
  await waitFor(() => expect(posts).toHaveLength(2));
  expect(posts).toEqual([
    { path: '/api/stream/watchers/swap', body: { setId: 1, swapped: true } },
    { path: '/api/stream/bestof', body: { setId: 1, bestOf: 3 } },
  ]);
  expect(within(onStream).getByTitle('On the left of the screen')).toHaveTextContent('Bob');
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

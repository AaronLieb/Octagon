import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { StreamWatchers } from './StreamWatchers';
import { Set } from '../../types';

const set = {
  id: 100, entrant1: 11, entrant2: 22, state: 2, round: 'Winners Final', isRedemption: false,
  player1: { name: 'Alice', id: 1 }, player2: { name: 'Bob', id: 2 },
} as Set;

const watching = (status: object) => ({ watchers: [{ streamId: 5, setId: 100, swapped: false, playing: false, stocks: [0, 0], games: [], ...status }] });

function answer(...bodies: object[]) {
  const fetchMock = jest.fn();
  for (const body of bodies) fetchMock.mockResolvedValueOnce({ ok: true, json: async () => body });
  fetchMock.mockResolvedValue({ ok: true, json: async () => bodies[bodies.length - 1] });
  global.fetch = fetchMock as unknown as typeof fetch;
  return fetchMock;
}

test('shows nothing while no watcher runs', async () => {
  const fetchMock = answer({ watchers: [] });
  const { container } = render(<StreamWatchers tournament="octagon" sets={[set]} streams={[]} />);
  await waitFor(() => expect(fetchMock).toHaveBeenCalled());
  expect(container).toBeEmptyDOMElement();
});

test('shows who is on which side, the score and the stocks', async () => {
  answer(watching({ swapped: true, playing: true, stocks: [2, 3], games: [1] }));
  render(<StreamWatchers tournament="octagon" sets={[set]} streams={[{ id: 5, name: 'satellitesmash' }]} />);
  expect(await screen.findByText('Watching satellitesmash')).toBeInTheDocument();
  expect(screen.getByTitle('On the left of the screen')).toHaveTextContent('Bob');
  expect(screen.getByTitle('On the right of the screen')).toHaveTextContent('Alice');
  // Alice, entrant 1, won game 1, from the right.
  expect(screen.getByTitle('Games won')).toHaveTextContent('0 – 1');
  expect(screen.getByText('Game 2: 2 – 3 stocks')).toBeInTheDocument();
});

test('swaps the sides', async () => {
  const fetchMock = answer(watching({}), { swapped: true }, watching({ swapped: true }));
  render(<StreamWatchers tournament="octagon" sets={[set]} streams={[]} />);
  await userEvent.click(await screen.findByRole('button', { name: /Swap sides/ }));
  await waitFor(() => expect(fetchMock).toHaveBeenCalledWith(expect.stringContaining('/api/stream/watchers/swap'), expect.anything()));
  const [, init] = fetchMock.mock.calls.find(([path]) => String(path).endsWith('/api/stream/watchers/swap'));
  expect(JSON.parse(init.body)).toEqual({ setId: 100, swapped: true });
});

test('says why it stopped', async () => {
  answer(watching({ problem: 'Game 2: the game ended with both players still in. Report this set by hand.' }));
  render(<StreamWatchers tournament="octagon" sets={[set]} streams={[]} />);
  expect(await screen.findByText(/Report this set by hand/)).toBeInTheDocument();
});

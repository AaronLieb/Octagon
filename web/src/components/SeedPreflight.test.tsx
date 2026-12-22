import { act, fireEvent, render, screen, within } from '@testing-library/react';
import { bracketShape, Preflight, SeedPreflight } from './SeedPreflight';

const originalFetch = global.fetch;
const check: Preflight = {
  entered: 31,
  checkedIn: 27,
  pools: 1,
  unrated: [{ id: '5', name: 'Pollen' }],
  absent: [{ id: '6', name: 'Brine' }, { id: '7', name: 'Sable' }],
  conflicts: [
    { id: 'a', players: [{ id: '1', name: 'Kestrel' }, { id: '2', name: 'Juniper' }], priority: 2, reason: 'Same crew', request: false },
    { id: 'b', players: [{ id: '3', name: 'Quill' }, { id: '4', name: 'Wick' }], priority: -1, reason: '', request: true, round: 'WR2' },
  ],
  biases: [{ id: '8', name: 'Moss', spr: 1, reason: 'Back from a break' }],
  skipped: 3,
};
let fetched: string[];

beforeEach(() => {
  fetched = [];
  global.fetch = jest.fn(async (url: any) => {
    fetched.push(String(url));
    return { ok: true, json: async () => check };
  }) as any;
});
afterEach(() => {
  global.fetch = originalFetch;
});

const card = (name: string) => within(screen.getByRole('region', { name }));

test('shows what to check before seeding', async () => {
  render(<SeedPreflight tournament="octagon" redemption={false} refresh={0} />);
  await act(async () => {});
  expect(fetched[0]).toContain('/api/seed/preflight?tournament=octagon');
  const figures = screen.getByRole('region', { name: 'Before you seed' });
  expect(figures).toHaveTextContent('Entered31');
  expect(figures).toHaveTextContent('Checked in274 not yet');
  expect(figures).toHaveTextContent('Bracket321 bye in round 1');
  expect(card('No rating').getByText('Pollen')).toBeInTheDocument();
  expect(card('Not checked in').getAllByRole('listitem').map(li => li.textContent)).toEqual(['Brine', 'Sable']);
  expect(card('Not checked in').getByRole('link', { name: /Check in on Attendees/ })).toHaveAttribute('href', '/attendees');
  const conflicts = card('Conflicts and set requests');
  expect(conflicts.getByText(/3 others don’t apply/)).toBeInTheDocument();
  expect(conflicts.getAllByRole('listitem')[0]).toHaveTextContent('Keep apartKestrelandJuniperSame crew');
  expect(conflicts.getAllByRole('listitem')[1]).toHaveTextContent('Must playQuillandWickin WR2');
  expect(card('Rating biases').getByRole('listitem')).toHaveTextContent('MossBack from a break+1');
});

test('says so when there is nothing to check', async () => {
  global.fetch = jest.fn(async () => ({
    ok: true,
    json: async () => ({ ...check, checkedIn: 31, unrated: [], absent: [], conflicts: [], biases: [], skipped: 0 }),
  })) as any;
  render(<SeedPreflight tournament="octagon" redemption refresh={0} />);
  await act(async () => {});
  expect(card('Not checked in').getByText('Everyone entered is checked in.')).toBeInTheDocument();
  expect(card('Not checked in').queryByRole('link')).not.toBeInTheDocument();
  expect(card('Rating biases').getByText('No one entered tonight has a bias.')).toBeInTheDocument();
  expect(screen.getByRole('region', { name: 'Before you seed' })).toHaveTextContent('Checked in31everyone');
});

test('is read again when asked, as after generating seeds', async () => {
  const { rerender } = render(<SeedPreflight tournament="octagon" redemption={false} refresh={0} />);
  await act(async () => {});
  rerender(<SeedPreflight tournament="octagon" redemption={false} refresh={1} />);
  await act(async () => {});
  expect(fetched).toHaveLength(2);
  rerender(<SeedPreflight tournament="octagon" redemption refresh={1} />);
  await act(async () => {});
  expect(fetched[2]).toContain('redemption=true');
});

test('bracketShape', () => {
  expect(bracketShape(31, 1)).toEqual({ value: '32', sub: '1 bye in round 1' });
  expect(bracketShape(16, 1)).toEqual({ value: '16', sub: 'no byes' });
  expect(bracketShape(12, 1)).toEqual({ value: '16', sub: '4 byes in round 1' });
  expect(bracketShape(20, 2)).toEqual({ value: '2 pools', sub: 'of 10' });
  expect(bracketShape(21, 2)).toEqual({ value: '2 pools', sub: 'of 11, 10' });
  expect(bracketShape(1, 1)).toEqual({ value: '1', sub: 'not enough to seed' });
});

test('a long list of players not checked in starts folded away', async () => {
  const absent = ['A', 'B', 'C', 'D', 'E', 'F'].map((name, i) => ({ id: String(i), name }));
  global.fetch = jest.fn(async () => ({ ok: true, json: async () => ({ ...check, absent }) })) as any;
  render(<SeedPreflight tournament="octagon" redemption={false} refresh={0} />);
  await act(async () => {});
  const fold = card('Not checked in').getByRole('button', { name: 'Not checked in' });
  expect(fold).toHaveAttribute('aria-expanded', 'false');
  expect(card('Not checked in').queryByRole('listitem')).not.toBeInTheDocument();
  expect(card('Not checked in').getByText('6')).toBeInTheDocument();
  fireEvent.click(fold);
  expect(fold).toHaveAttribute('aria-expanded', 'true');
  expect(card('Not checked in').getAllByRole('listitem')).toHaveLength(6);
});

test('five or fewer start open', async () => {
  render(<SeedPreflight tournament="octagon" redemption={false} refresh={0} />);
  await act(async () => {});
  expect(card('Not checked in').getByRole('button', { name: 'Not checked in' })).toHaveAttribute('aria-expanded', 'true');
  expect(card('Not checked in').getAllByRole('listitem')).toHaveLength(2);
});

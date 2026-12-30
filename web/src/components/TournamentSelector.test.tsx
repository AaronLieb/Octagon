import type { Mock } from 'vitest';
import { act, fireEvent, render, screen, within } from '@testing-library/react';
import { TournamentSelector, tournamentDate } from './TournamentSelector';

const originalFetch = global.fetch;
const known: Record<string, object> = {
  octagon: { name: 'Octagon #193', slug: 'octagon-193', startAt: '2026-12-23T03:00:00Z', timezone: 'America/Los_Angeles' },
  'octagon-192': { name: 'Octagon #192', slug: 'octagon-192', startAt: '2026-12-16T03:00:00Z', timezone: 'America/Los_Angeles' },
};
const settle = () => act(async () => {});
const button = () => screen.getByRole('button', { name: /^Tournament:/ });

beforeEach(() => {
  localStorage.clear();
  global.fetch = vi.fn(async (url: any) => {
    const slug = new URL(String(url), 'http://x').searchParams.get('tournament')!;
    const info = known[slug];
    return info
      ? { ok: true, status: 200, json: async () => info }
      : { ok: false, status: 404, json: async () => ({ error: `start.gg has no tournament called ${slug}` }) };
  }) as Mock;
});
afterEach(() => {
  global.fetch = originalFetch;
});

test('names the tournament, its night and its slug', async () => {
  render(<TournamentSelector />);
  // While it loads, the slug the pages use.
  expect(button()).toHaveTextContent('octagon');
  await settle();
  expect(button()).toHaveAccessibleName('Tournament: Octagon #193');
  // 03:00 UTC on the 23rd is the evening of the 22nd in Seattle.
  expect(button()).toHaveTextContent('Tue, Dec 22 · octagon-193');
});

test('switches tournament by slug, and offers ones used before', async () => {
  render(<TournamentSelector />);
  await settle();
  fireEvent.click(button());
  const menu = screen.getByRole('dialog', { name: 'Change tournament' });
  const field = within(menu).getByLabelText('Tournament');
  expect(field).toHaveFocus();
  fireEvent.change(field, { target: { value: 'octagon-192' } });
  fireEvent.submit(field);
  await settle();
  expect(localStorage.getItem('tournament')).toBe('octagon-192');
  expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
  expect(button()).toHaveTextContent('Octagon #192');

  // Back to this week's, then to #192 from the list.
  fireEvent.click(button());
  fireEvent.click(screen.getByRole('button', { name: /This week's Octagon/ }));
  await settle();
  expect(localStorage.getItem('tournament')).toBe('octagon');
  fireEvent.click(button());
  const recent = screen.getByRole('list', { name: 'Recent tournaments' });
  // Not the one on now.
  expect(within(recent).queryByText('Octagon #193')).not.toBeInTheDocument();
  fireEvent.click(within(recent).getByRole('button', { name: /Octagon #192/ }));
  await settle();
  expect(localStorage.getItem('tournament')).toBe('octagon-192');
});

test("links to the tournament's start.gg page, in a new tab", async () => {
  render(<TournamentSelector />);
  await settle();
  fireEvent.click(button());
  // This week's Octagon, by its own slug: next week the short one is another tournament.
  const link = within(screen.getByRole('dialog', { name: 'Change tournament' })).getByRole('link', { name: /Open on start.gg/ });
  expect(link).toHaveAttribute('href', 'https://www.start.gg/tournament/octagon-193');
  expect(link).toHaveAttribute('target', '_blank');
  expect(link).toHaveAttribute('rel', 'noopener noreferrer');
  expect(link).toHaveTextContent('Octagon #193');
});

test("has no start.gg link for a tournament start.gg doesn't have", async () => {
  localStorage.setItem('tournament', 'octgon-193');
  render(<TournamentSelector />);
  await settle();
  fireEvent.click(button());
  expect(screen.queryByRole('link', { name: /Open on start.gg/ })).not.toBeInTheDocument();
});

test("says when start.gg doesn't have the tournament", async () => {
  localStorage.setItem('tournament', 'octgon-193');
  render(<TournamentSelector />);
  await settle();
  expect(button()).toHaveTextContent('octgon-193');
  expect(button()).toHaveTextContent('Not found on start.gg');
});

test('Escape closes the menu without changing anything', async () => {
  render(<TournamentSelector />);
  await settle();
  fireEvent.click(button());
  fireEvent.change(screen.getByLabelText('Tournament'), { target: { value: 'something' } });
  fireEvent.keyDown(screen.getByLabelText('Tournament'), { key: 'Escape' });
  expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
  expect(button()).toHaveFocus();
  expect(localStorage.getItem('tournament')).toBeNull();
});

test('tournamentDate', () => {
  expect(tournamentDate({ name: '', slug: '', startAt: '2026-12-23T03:00:00Z', timezone: 'America/Los_Angeles' })).toBe('Tue, Dec 22');
  expect(tournamentDate({ name: '', slug: '' })).toBe('');
  expect(tournamentDate({ name: '', slug: '', startAt: 'soon' })).toBe('');
});

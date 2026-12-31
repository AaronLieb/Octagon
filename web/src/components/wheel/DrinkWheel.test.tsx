import React from 'react';
import { act, fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { DrinkWheel, REFRESH_MS, TITLE } from './DrinkWheel';
import { seat, SPIN_MS } from './SpinBottle';
import { Attendee } from '../../types';

const player = (id: string, gamerTag: string, setup: boolean): Attendee => ({
  id: `p${id}`, gamerTag, firstName: '', lastName: '', playerId: id, events: [], payment: '10', notes: '', setup,
});

const originalFetch = global.fetch;
const originalMatchMedia = window.matchMedia;
let attendees: Attendee[];
let fail: boolean;

const tick = (ms: number) => act(async () => { vi.advanceTimersByTime(ms); });
const click = (el: HTMLElement) => act(async () => { fireEvent.click(el); });
const spinButton = () => screen.getByRole('button', { name: 'Spin' });

const renderWheel = async (random?: () => number, path = '/wheel?tournament=octagon-7') => {
  render(<MemoryRouter initialEntries={[path]}><DrinkWheel random={random} /></MemoryRouter>);
  await tick(0);
};

const reduceMotion = (reduce: boolean) => {
  window.matchMedia = ((query: string) => ({ matches: reduce && query.includes('reduce') })) as unknown as typeof window.matchMedia;
};

beforeEach(() => {
  vi.useFakeTimers();
  localStorage.clear();
  fail = false;
  attendees = [player('1', 'Alice', true), player('2', 'Bob', false), player('3', 'Cat', true), player('4', 'Dan', true)];
  global.fetch = vi.fn(async (url: string) => {
    if (fail) return { ok: false, status: 502, json: async () => ({ error: 'start.gg is down' }) };
    expect(url).toContain('/api/attendees?tournament=octagon-7');
    return { ok: true, json: async () => ({ slug: 'tournament/octagon-7', tournament: 'Octagon 7', events: [], attendees }) };
  }) as any;
  // jsdom has no canvas: the table has nothing to draw on.
  vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue(null);
  reduceMotion(false);
});

afterEach(() => {
  vi.useRealTimers();
  global.fetch = originalFetch;
  window.matchMedia = originalMatchMedia;
});

test('the table seats only the players who brought a setup, and names its window', async () => {
  await renderWheel();
  expect(screen.getByRole('img', { name: 'Bottle among Alice, Cat, Dan' })).toBeInTheDocument();
  expect(document.title).toBe(TITLE);
});

test('spins to the player the random draw picks, then names them', async () => {
  // 0.5 of three players is the second, Cat.
  await renderWheel(() => 0.5);
  await click(spinButton());
  expect(spinButton()).toBeDisabled();
  expect(screen.queryByRole('status', { name: /wins a free drink/ })).not.toBeInTheDocument();

  await tick(SPIN_MS - 1);
  expect(screen.queryByRole('status', { name: /wins a free drink/ })).not.toBeInTheDocument();
  await tick(1);
  expect(screen.getByRole('status', { name: 'Cat wins a free drink' })).toHaveTextContent('Cat');
});

test('turns the bottle so its neck stops on the winner', async () => {
  await renderWheel(() => 0.5);
  await click(spinButton());
  // Six turns, then the middle of Cat's share of the table (120° to 240°).
  expect(screen.getByRole('img')).toHaveAttribute('data-heading', String(6 * 360 + 180));
});

test('keeps the names it spun while a refresh changes who brought a setup', async () => {
  await renderWheel(() => 0);
  await click(spinButton());
  attendees = [player('2', 'Bob', true)];
  await tick(REFRESH_MS);
  expect(screen.getByRole('img', { name: 'Bottle among Alice, Cat, Dan' })).toBeInTheDocument();
  await tick(SPIN_MS);
  expect(screen.getByRole('status', { name: 'Alice wins a free drink' })).toBeInTheDocument();

  await click(screen.getByRole('button', { name: 'Reset' }));
  expect(screen.queryByRole('status', { name: /wins a free drink/ })).not.toBeInTheDocument();
  expect(screen.getByRole('img', { name: 'Bottle among Bob' })).toBeInTheDocument();
});

test('spins again from the winner, with a new draw', async () => {
  const draws = [0, 0.5, 0.99, 0.5];
  await renderWheel(() => draws.shift()!);
  await click(spinButton());
  await tick(SPIN_MS);
  await click(spinButton());
  expect(screen.queryByRole('status', { name: /wins a free drink/ })).not.toBeInTheDocument();
  await tick(SPIN_MS);
  expect(screen.getByRole('status', { name: 'Dan wins a free drink' })).toBeInTheDocument();
});

test('with one player, they win', async () => {
  attendees = [player('1', 'Alice', true)];
  await renderWheel(() => 0.7);
  await click(spinButton());
  await tick(SPIN_MS);
  expect(screen.getByRole('status', { name: 'Alice wins a free drink' })).toBeInTheDocument();
});

test("with nobody, there's nothing to spin", async () => {
  attendees = [player('2', 'Bob', false)];
  await renderWheel();
  expect(spinButton()).toBeDisabled();
  expect(screen.getByRole('img', { name: 'Empty table' })).toBeInTheDocument();
});

test('with reduced motion, names the winner at once without turning', async () => {
  reduceMotion(true);
  await renderWheel(() => 0.5);
  await click(spinButton());
  await tick(0);
  expect(screen.getByRole('status', { name: 'Cat wins a free drink' })).toBeInTheDocument();
  expect(screen.getByRole('img')).toHaveAttribute('data-heading', String(6 * 360 + 180));
});

test('says when the players can not be loaded', async () => {
  fail = true;
  await renderWheel();
  expect(screen.getByRole('alert')).toHaveTextContent("Can't load the players");
  expect(screen.queryByRole('button', { name: 'Spin' })).not.toBeInTheDocument();
});

test('uses the tournament chosen in the app when the link names none', async () => {
  localStorage.setItem('tournament', 'octagon-7');
  await renderWheel(undefined, '/wheel');
  expect(screen.getByRole('img', { name: 'Bottle among Alice, Cat, Dan' })).toBeInTheDocument();
});

test('seats players counterclockwise from the top, the way a clockwise spin reaches them', () => {
  const [first, second, third, fourth] = [0, 1, 2, 3].map(i => seat(i, 4));
  const middle = 150;
  expect([first.x < middle, first.y < middle]).toEqual([true, true]);
  expect([second.x < middle, second.y > middle]).toEqual([true, true]);
  expect([third.x > middle, third.y > middle]).toEqual([true, true]);
  expect([fourth.x > middle, fourth.y < middle]).toEqual([true, true]);
});

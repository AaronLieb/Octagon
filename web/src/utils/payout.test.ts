import { Attendee, Payment } from '../types';
import { dollars, payout } from './payout';

const people = (n: number, payment: Payment, ...events: string[]): Attendee[] =>
  Array.from({ length: n }, (_, i) => ({
    id: String(i), gamerTag: '', firstName: '', lastName: '', playerId: String(i), payment, notes: '', setup: false,
    events: (events.length ? events : ['ultimate-singles']).map(slug => ({ slug, name: slug })),
  }));

test('splits the money', () => {
  const p = payout([
    ...people(10, '10'), ...people(8, '15'), ...people(2, 'free'), ...people(4, 'unpaid'),
    ...people(5, ''), // not checked in
  ]);
  expect(p).toMatchObject({ checkedIn: 24, entrants: 24, pot: 120, collected: 220, venue: 40, tos: 60, tosOncePaid: 100 });
  expect(p.places).toEqual([
    { percent: 50, amount: 60 }, { percent: 25, amount: 30 }, { percent: 15, amount: 18 }, { percent: 10, amount: 12 },
  ]);
});

test('only the main bracket adds to the pot', () => {
  const p = payout([...people(2, '10', 'redemption-bracket'), ...people(3, '15', 'ultimate-singles', 'redemption-bracket')]);
  expect(p).toMatchObject({ entrants: 3, pot: 15, collected: 65, venue: 15, tos: 35 });
});

test('$5 for redemption only is collected, but adds nothing to the pot', () => {
  const p = payout([...people(3, '10'), ...people(2, '5', 'redemption-bracket')]);
  expect(p).toMatchObject({ fives: 2, checkedIn: 5, entrants: 3, pot: 15, collected: 40, venue: 0, tos: 25 });
});

test.each([[1, 3], [19, 3], [20, 4], [21, 4], [40, 4]])('%d entrants pay out %d places', (n, places) => {
  const p = payout(people(n, '10'));
  expect(p.places).toHaveLength(places);
  expect(p.places.reduce((sum, x) => sum + x.amount, 0)).toBeCloseTo(p.pot);
});

test('the TOs are out of pocket until people pay', () => {
  expect(payout(people(3, 'unpaid'))).toMatchObject({ tos: -15, tosOncePaid: 15 });
  expect(payout([])).toMatchObject({ pot: 0, tos: 0 });
});

test.each([[0, '$0'], [60, '$60'], [17.25, '$17.25'], [57.5, '$57.50'], [-15, '-$15']])('formats %d as %s', (n, want) => {
  expect(dollars(n)).toBe(want);
});

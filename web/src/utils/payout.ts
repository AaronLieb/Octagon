import { Attendee } from '../types';

export const MAIN_EVENT = 'ultimate-singles';
const POT_PER_PLAYER = 5;
const VENUE_PER_FIFTEEN = 5;

// Percentages of the pot by placement.
const SPLIT = [50, 30, 20];
const LARGE_SPLIT = [50, 25, 15, 10]; // 20 entrants or more
const LARGE_BRACKET = 20;

/**
 * Work out where a tournament's money goes. Only checked-in players count, and
 * only those in the main bracket add to the pot. They do so however they paid,
 * so the TOs cover the share of anyone who got in free or hasn't paid yet.
 */
export function payout(attendees: Attendee[]) {
  const count = (payment: string) => attendees.filter(a => a.payment === payment).length;
  const tens = count('10');
  const fifteens = count('15');
  const free = count('free');
  const unpaid = count('unpaid');

  const entrants = attendees.filter(a => a.payment && a.events.some(e => e.slug === MAIN_EVENT)).length;
  const pot = entrants * POT_PER_PLAYER;
  const places = (entrants >= LARGE_BRACKET ? LARGE_SPLIT : SPLIT).map(percent => ({
    percent,
    amount: (pot * percent) / 100,
  }));

  const collected = tens * 10 + fifteens * 15;
  const venue = fifteens * VENUE_PER_FIFTEEN;
  const tos = collected - pot - venue;
  return {
    tens, fifteens, free, unpaid,
    checkedIn: tens + fifteens + free + unpaid,
    entrants, pot, places, collected, venue, tos,
    // $10 reaches the TOs whether someone pays $10 or $15, as the other $5 is the venue's.
    tosOncePaid: tos + unpaid * 10,
  };
}

/** Format dollars, with cents only when there are some. */
export function dollars(amount: number): string {
  const abs = Math.abs(amount);
  return `${amount < 0 ? '-' : ''}$${Number.isInteger(abs) ? abs : abs.toFixed(2)}`;
}

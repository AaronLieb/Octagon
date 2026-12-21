import { findPlayer, predictor, setsOf } from './predict';
import { fourPlayers, p, set } from './fixtures';

const byId = (id: string) => fourPlayers.find(s => s.id === id)!;

const name = (player?: { name: string; seed?: number }) => player && `${player.name} (${player.seed})`;

test('an empty slot expects the better seed of the set that decides it', () => {
  const predicted = predictor(fourPlayers);
  const wf = byId('wf');
  expect(predicted(wf, wf.slots[0])).toBeUndefined(); // already decided
  expect(name(predicted(wf, wf.slots[1]))).toBe('Bea (2)');
});

test('further on too, and a losers slot expects the set\'s expected loser', () => {
  const predicted = predictor(fourPlayers);
  const lf = byId('lf');
  // Ace (1) is expected to beat Bea (2) in winners finals, so Bea drops.
  expect(name(predicted(lf, lf.slots[0]))).toBe('Bea (2)');
  // Losers round 1: Dee (4) against the loser of Bea and Cal, Cal (3).
  expect(name(predicted(lf, lf.slots[1]))).toBe('Cal (3)');
  const gf = byId('gf');
  expect(name(predicted(gf, gf.slots[0]))).toBe('Ace (1)');
});

test('nobody is expected where start.gg says nothing yet', () => {
  const top = set('t', 1, 'WSF', [{ fromPool: 'Pool 2' }, p('Ace', 1)]);
  expect(predictor([top])(top, top.slots[0])).toBeUndefined();
});

test("a player's latest losers set comes first, then their latest winners set", () => {
  expect(setsOf(fourPlayers, 'Dee').map(s => s.id)).toEqual(['l1', 'w1']);
  expect(setsOf(fourPlayers, 'Ace').map(s => s.id)).toEqual(['wf']);
});

test('finds a player by exact tag first, then by the start of one', () => {
  const sets = [set('a', 1, 'WR1', [p('Bob', 1), p('Bobby', 2)])];
  expect(findPlayer(sets, 'bob')).toBe('Bob');
  expect(findPlayer(sets, 'BOBB')).toBe('Bobby');
  expect(findPlayer(sets, 'obb')).toBe('Bobby');
  expect(findPlayer(sets, 'zed')).toBeUndefined();
  expect(findPlayer(sets, '  ')).toBeUndefined();
});

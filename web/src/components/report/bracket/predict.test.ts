import { findPlayer, predictor, setsOf } from './predict';
import { fourPlayers, p, set } from './fixtures';

const byId = (id: string) => fourPlayers.find(s => s.id === id)!;

test('an empty slot names the two who could get there, once both are known', () => {
  const hint = predictor(fourPlayers);
  const wf = byId('wf');
  expect(hint(wf, wf.slots[0])).toBe(''); // already decided
  expect(hint(wf, wf.slots[1])).toBe('Bea (2) or Cal (3)');
});

test('further on, the better seed is expected to win', () => {
  const hint = predictor(fourPlayers);
  const lf = byId('lf');
  // Ace (1) is expected to beat Bea (2) in winners finals, so Bea drops.
  expect(hint(lf, lf.slots[0])).toBe('Likely Bea (2)');
  // Losers round 1: Dee (4) against the loser of Bea and Cal, Cal (3).
  expect(hint(lf, lf.slots[1])).toBe('Likely Cal (3)');
  const gf = byId('gf');
  expect(hint(gf, gf.slots[0])).toBe('Likely Ace (1)');
});

test('a top bracket slot says which pool its player comes from', () => {
  const top = set('t', 1, 'WSF', [{ fromPool: 'Pool 2' }, p('Ace', 1)]);
  expect(predictor([top])(top, top.slots[0])).toBe('From Pool 2');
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

import { knockedOut, tagSize } from './Bracket';
import { fourPlayers, p, set } from './fixtures';

test.each([
  ['Ace', ''],
  ['ElevenChars', ''],
  ['TwelveCharsX', 'long'],
  ['FifteenCharsXYZ', 'long'],
  ['SixteenCharsWXYZ', 'longer'],
])('tagSize(%s) is %j', (name, size) => {
  expect(tagSize(name)).toBe(size);
});

describe('knockedOut', () => {
  const lost = set('l1', -1, 'LR1', [{ ...p('Dee', 4), from: 'w1' }, { ...p('Cal', 3), from: 'w2' }], { state: 3, winner: 2 });
  const sets = fourPlayers.map(s => (s.id === 'l1' ? lost : s));
  const out = new Map([['4', 4]]);

  test('gives the slot and placement of a loser who goes no further', () => {
    expect(knockedOut(sets, lost, out)).toEqual([0, 4]);
  });

  test('is undefined for a loser who drops to losers', () => {
    expect(knockedOut(sets, sets[0], out)).toBeUndefined();
  });

  test('is undefined for a loser who is not out', () => {
    expect(knockedOut(sets, lost, new Map())).toBeUndefined();
  });

  test('is undefined for a set not finished', () => {
    expect(knockedOut(sets, { ...lost, state: 2, winner: undefined }, out)).toBeUndefined();
  });
});

describe('knockedOut, by round', () => {
  const out = new Map([['5', 9], ['1', 2], ['2', 3]]);

  test('follows a loser through a bye start.gg does not list', () => {
    const w1 = set('w1', 1, 'WR1', [p('Ace', 1), p('Eve', 5)], { state: 3, winner: 1 });
    const l1 = set('l1', -1, 'LR1', [p('Eve', 5), p('Dee', 4)], { state: 3, winner: 2 });
    expect(knockedOut([w1, l1], w1, out)).toBeUndefined();
    expect(knockedOut([w1, l1], l1, out)).toEqual([0, 9]);
  });

  test('takes grand finals from the winners side to the reset', () => {
    const gf = set('gf', 3, 'GF', [p('Ace', 1), p('Bea', 2)], { state: 3, winner: 2 });
    const gfr = set('gfr', 3, 'GFR', [p('Ace', 1), p('Bea', 2)], { state: 3, winner: 2 });
    expect(knockedOut([gf, gfr], gf, out)).toBeUndefined();
    expect(knockedOut([gf, gfr], gfr, out)).toEqual([0, 2]);
  });

  test('an unplayed reset does not follow grand finals', () => {
    const gf = set('gf', 3, 'GF', [p('Ace', 1), p('Bea', 2)], { state: 3, winner: 1 });
    const gfr = set('gfr', 3, 'GFR', [p('Ace', 1), p('Bea', 2)], { state: 1 });
    const lf = set('lf', -2, 'LF', [p('Bea', 2), p('Cal', 3)], { state: 3, winner: 1 });
    expect(knockedOut([lf, gf, gfr], gf, out)).toEqual([1, 3]);
  });

  test('a loss in pools is not the last for a player in the top bracket', () => {
    const pool = set('p', -2, 'LF', [p('Eve', 5), p('Dee', 4)], { state: 3, winner: 2, phase: 'Pools' });
    const top = set('t', -1, 'LR1', [{ ...p('Eve', 5), seedId: 's5', fromPool: 'Pool 1' }, p('Bea', 2)], { state: 3, winner: 2, phase: 'Top 16' });
    expect(knockedOut([pool, top], pool, out)).toBeUndefined();
    expect(knockedOut([pool, top], top, out)).toEqual([0, 9]);
  });
});

import { findPlayer, predictor, setsOf } from './predict';
import { bracketOrder } from './layout';
import { fourPlayers, from, p, pools, set } from './fixtures';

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

test("before the pools are done, a top bracket expects each pool's best, in turn", () => {
  // start.gg's seed IDs for the top bracket run Pool 1, Pool 2, Pool 1, Pool 2.
  const sets = pools().map(s => {
    if (s.id === 't1') return { ...s, slots: [{ seedId: '101' }, { seedId: '103' }] as typeof s.slots };
    if (s.id === 't2') return { ...s, slots: [{ seedId: '102' }, { seedId: '104' }] as typeof s.slots };
    return s;
  });
  const predicted = predictor(sets);
  const t1 = sets.find(s => s.id === 't1')!;
  const t2 = sets.find(s => s.id === 't2')!;
  // Pool 1 is 1, 4, 5, 8: 1 and 4 are expected through; Pool 2 is 2, 3, 6, 7.
  expect(t1.slots.map(slot => name(predicted(t1, slot)))).toEqual(['P1s1 (1)', 'P1s4 (4)']);
  expect(t2.slots.map(slot => name(predicted(t2, slot)))).toEqual(['P2s2 (2)', 'P2s3 (3)']);
});

test('a top bracket\'s losers side expects the rest of each pool, through the byes start.gg leaves out', () => {
  // Pools of four: two go through on winners, two more drop to the top
  // bracket's losers side, which starts with a bye each (unlisted).
  const sets = pools().map(s => {
    if (s.id === 't1') return { ...s, slots: [{ seedId: '101' }, { seedId: '103' }] as typeof s.slots };
    if (s.id === 't2') return { ...s, slots: [{ seedId: '102' }, { seedId: '104' }] as typeof s.slots };
    if (s.id.endsWith('l')) return { ...s, slots: [s.slots[0], { from: 'gone' }] as typeof s.slots }; // nobody is knocked out
    return s;
  });
  const losers = set('tl', -3, 'LR2', [from('bye1'), from('bye2')], { phase: 'Top 4' });
  const losers2 = set('tl2', -3, 'LR2', [from('bye3'), from('bye4')], { phase: 'Top 4' });
  const all = [...sets, losers, losers2];
  const predicted = predictor(all);
  // Seeds 5 to 8 of the top bracket, in bracket order with the worse first:
  // 8 v 5 (Pool 1's last and best left), then 7 v 6 (Pool 2's).
  expect(losers.slots.map(slot => name(predicted(losers, slot)))).toEqual(['P1s8 (8)', 'P1s5 (5)']);
  expect(losers2.slots.map(slot => name(predicted(losers2, slot)))).toEqual(['P2s7 (7)', 'P2s6 (6)']);
});

// Regression: #193, four players. start.gg leaves out the losers sets that
// hold each first-round loser and a bye, so LSF and LF showed no one.
test('a bracket without pools expects the losers start.gg passes on through unlisted byes', () => {
  const sets = [
    set('w1', 1, 'WR1', [p('Ace', 1), p('Dee', 4)]),
    set('w2', 1, 'WR1', [p('Bea', 2), p('Cal', 3)]),
    set('wf', 2, 'WF', [from('w1'), from('w2')]),
    set('lsf', -3, 'LSF', [from('bye1'), from('bye2')]),
    set('lf', -4, 'LF', [from('wf'), from('lsf')]),
  ];
  const predicted = predictor(sets);
  const names = (id: string) => sets.find(s => s.id === id)!.slots.map(slot => predicted(sets.find(s => s.id === id)!, slot)?.name);
  expect(names('lsf')).toEqual(['Dee', 'Cal']);
  expect(names('lf')).toEqual(['Bea', 'Cal']);
});

test('a winners round\'s losers spread over two losers rounds of byes go in bracket order', () => {
  // #193: 13 players, so seeds 1 to 3 have byes. Each first-round loser goes
  // to a set with a bye, then they meet in pairs; only Bread's and PlupFan's
  // sets' losers play each other in a set start.gg lists.
  const g = (id: string) => `preview_1_${id}`;
  const sets = [
    set(g('1_1'), 1, 'WR1', [p('Norf', 8), p('dchu', 9)]),
    set(g('1_2'), 1, 'WR1', [p('Bread', 4), p('Omni', 13)]),
    set(g('1_3'), 1, 'WR1', [p('Plup', 5), p('groink', 12)]),
    set(g('1_5'), 1, 'WR1', [p('Orni', 7), p('turtle', 10)]),
    set(g('1_7'), 1, 'WR1', [p('TV', 6), p('et', 11)]),
    set(g('2_0'), 2, 'WQF', [p('Clune', 1), from(g('1_1'))]),
    set(g('2_1'), 2, 'WQF', [from(g('1_2')), from(g('1_3'))]),
    set(g('2_2'), 2, 'WQF', [p('alieb', 2), from(g('1_5'))]),
    set(g('2_3'), 2, 'WQF', [p('dubois', 3), from(g('1_7'))]),
    set(g('-3_1'), -3, 'LR1', [from(g('-2_2')), from(g('-2_3'))]),
    set(g('-4_0'), -4, 'LR2', [from(g('2_3')), from(g('-3_0'))]),
    set(g('-4_1'), -4, 'LR2', [from(g('2_2')), from(g('-3_1'))]),
    set(g('-4_2'), -4, 'LR2', [from(g('2_1')), from(g('-3_2'))]),
    set(g('-4_3'), -4, 'LR2', [from(g('2_0')), from(g('-3_3'))]),
    set(g('-5_0'), -5, 'LR3', [from(g('-4_0')), from(g('-4_1'))]),
    set(g('-5_1'), -5, 'LR3', [from(g('-4_2')), from(g('-4_3'))]),
    set(g('5_0'), 5, 'GF', [from(g('2_0')), from(g('-5_0'))]),
    set(g('5_1'), 5, 'GFR', [from(g('5_0')), from(g('5_0'))]),
  ];
  const predicted = predictor(sets);
  const names = (id: string) => sets.find(s => s.id === g(id))!.slots.map(slot => predicted(sets.find(s => s.id === g(id))!, slot)?.name);
  expect(names('-3_1')).toEqual(['Omni', 'groink']);
  expect(names('-4_0')).toEqual(['TV', 'dchu']);
  expect(names('-4_1')).toEqual(['Orni', 'groink']);
  expect(names('-4_2')).toEqual(['Plup', 'turtle']);
  expect(names('-4_3')).toEqual(['Norf', 'et']);
});

test("a pool's losers sets expect the losers start.gg passes on through unlisted byes", () => {
  // Each losers round with byes takes a winners round's losers: in ID order,
  // then in reverse.
  const pool = { phase: 'Pools', pool: 'Pool 1' };
  const sets = [
    set('1', 1, 'WR1', [p('A', 1), p('B', 8)], pool),
    set('2', 1, 'WR1', [p('C', 4), p('D', 5)], pool),
    set('3', 2, 'WR2', [from('1'), from('2')], pool),
    set('4', 2, 'WR2', [p('E', 2), p('F', 3)], pool),
    set('9', 3, 'WF', [from('3'), from('4')], pool),
    set('5', -1, 'LR1', [from('bye1'), from('bye2')], pool),
    set('6', -2, 'LR2', [from('bye3'), from('5')], pool),
    set('7', -2, 'LR2', [from('bye4'), from('9')], pool),
    set('x', 1, 'WR1', [p('X', 20), p('Y', 21)], { phase: 'Pools', pool: 'Pool 2' }),
  ];
  const predicted = predictor(sets);
  const at = (id: string, i: number) => predicted(sets.find(s => s.id === id)!, sets.find(s => s.id === id)!.slots[i])?.name;
  expect([at('5', 0), at('5', 1)]).toEqual(['B', 'D']);
  // LR2 takes WR2's losers in reverse: set 4's (F), then set 3's (C, who lost to A).
  expect([at('6', 0), at('7', 0)]).toEqual(['F', 'C']);
});

test('bracket order', () => {
  expect(bracketOrder(8)).toEqual([1, 8, 4, 5, 2, 7, 3, 6]);
  expect(bracketOrder(2)).toEqual([1, 2]);
  expect(bracketOrder(6)).toBeUndefined();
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

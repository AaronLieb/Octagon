import { BracketSet, BracketSlot } from '../../../types';

/** A player in a slot, by tag and seed. */
export const p = (name: string, seed: number): BracketSlot => ({ player: { name, id: seed }, entrant: seed * 10, seed });
/** A slot waiting on another set. */
export const from = (id: string): BracketSlot => ({ from: id });

export const set = (id: string, round: number, roundText: string, slots: [BracketSlot, BracketSlot], more: Partial<BracketSet> = {}): BracketSet => ({
  id, round, roundText, phase: 'Bracket', state: 1, slots, ...more,
});

/** Four players, double elimination: 1 beat 4, 2 v 3 is going. */
export const fourPlayers: BracketSet[] = [
  set('w1', 1, 'WR1', [p('Ace', 1), p('Dee', 4)], { setId: 1, state: 3, winner: 1, scores: ['2', '0'] }),
  set('w2', 1, 'WR1', [p('Bea', 2), p('Cal', 3)], { setId: 2, state: 2, startedAt: '2026-12-21T20:00:00Z' }),
  set('wf', 2, 'WF', [{ ...p('Ace', 1), from: 'w1' }, from('w2')]),
  set('l1', -1, 'LR1', [{ ...p('Dee', 4), from: 'w1' }, from('w2')]),
  set('lf', -2, 'LF', [from('wf'), from('l1')]),
  set('gf', 3, 'GF', [from('wf'), from('lf')]),
  set('gfr', 3, 'GFR', [from('gf'), from('gf')]),
];

/** Two pools of four, then a top bracket of four that takes two from each. */
export function pools(): BracketSet[] {
  const pool = (n: number, seeds: number[]): BracketSet[] => {
    const [a, b, c, d] = seeds.map(s => p(`P${n}s${s}`, s));
    const in_ = { pool: `Pool ${n}`, phase: 'Pools' };
    return [
      set(`p${n}a`, 1, 'WR1', [a, d], { ...in_, setId: n * 10 + 1 }),
      set(`p${n}b`, 1, 'WR1', [b, c], { ...in_, setId: n * 10 + 2 }),
      set(`p${n}l`, -1, 'LR1', [from(`p${n}a`), from(`p${n}b`)], in_),
    ];
  };
  const top = { phase: 'Top 4' };
  return [
    ...pool(1, [1, 4, 5, 8]),
    ...pool(2, [2, 3, 6, 7]),
    set('t1', 1, 'WSF', [{ fromPool: 'Pool 1' }, { fromPool: 'Pool 1' }], top),
    set('t2', 1, 'WSF', [{ fromPool: 'Pool 2' }, { fromPool: 'Pool 2' }], top),
    set('tf', 2, 'WF', [from('t1'), from('t2')], top),
  ];
}

import { layoutBracket, Section, SET_H } from './layout';
import { fourPlayers, from, p, pools, set } from './fixtures';
import { predictor } from './predict';
import octagon200 from './octagon200.json';

const centre = (section: Section, id: string) => {
  const placed = section.sets.filter(p => p.set.id === id);
  expect(placed).toHaveLength(1); // each set drawn once
  return placed[0].y + SET_H / 2;
};
const column = (section: Section, id: string) => section.sets.find(p => p.set.id === id)!.x;
/** The lines that start at a box's right edge. */
const outOf = (section: Section, box: Section['boxes'][number]) =>
  section.lines.filter(l => l.x === box.x + box.w && l.y > box.y && l.y < box.y + box.h);

test('one bracket: winners and losers, each set between the sets that feed it, no boxes', () => {
  const [winners, losers] = layoutBracket(fourPlayers);
  expect(winners.side).toBe('winners');
  expect(losers.side).toBe('losers');
  expect(winners.boxes).toEqual([]);
  // Grand finals reset isn't drawn until it is played.
  expect(winners.headers.map(h => h.label)).toEqual(['WR1', 'WF', 'GF']);
  expect(centre(winners, 'wf')).toBe((centre(winners, 'w1') + centre(winners, 'w2')) / 2);
  // Losers: a set fed from winners only starts a line of its own.
  expect(centre(losers, 'lf')).toBe(centre(losers, 'l1'));
  expect(losers.lines.length).toBe(3);
});

// The player from losers won grand finals: Bea, who came from the losers final.
const reset = fourPlayers.map(s => (s.id === 'gf' ? { ...s, state: 3, winner: 2 as const } : s));

test('rounds go left to right in the order they are played', () => {
  const [winners] = layoutBracket([...reset].reverse());
  expect(winners.headers.map(h => h.label)).toEqual(['WR1', 'WF', 'GF', 'GFR']);
});

test('grand finals reset is drawn once it is played, once, beside grand finals', () => {
  const [winners] = layoutBracket(reset);
  // The reset takes both players from grand finals, so it is drawn once.
  expect(centre(winners, 'gfr')).toBe(centre(winners, 'gf'));
  expect(column(winners, 'gfr')).toBeGreaterThan(column(winners, 'gf'));
  // Not when the player from winners won grand finals, unless it was started anyway.
  const won = fourPlayers.map(s => (s.id === 'gf' ? { ...s, state: 3, winner: 1 as const } : s));
  expect(layoutBracket(won)[0].headers.map(h => h.label)).toEqual(['WR1', 'WF', 'GF']);
  const started = won.map(s => (s.id === 'gfr' ? { ...s, state: 2 } : s));
  expect(layoutBracket(started)[0].headers.map(h => h.label)).toContain('GFR');
});

test('pools: a named box each, in the same columns, and the top bracket joined to them', () => {
  const [winners] = layoutBracket(pools());
  expect(winners.boxes.map(b => b.label)).toEqual(['Pool 1', 'Pool 2']);
  const [one, two] = winners.boxes;
  expect(column(winners, 'p1a')).toBe(column(winners, 'p2a'));
  // Each pool's sets are inside its box.
  for (const [box, ids] of [[one, ['p1a', 'p1b']], [two, ['p2a', 'p2b']]] as const) {
    for (const id of ids) {
      const set = winners.sets.find(p => p.set.id === id)!;
      expect(set.y).toBeGreaterThan(box.y);
      expect(set.y + SET_H).toBeLessThan(box.y + box.h);
    }
  }
  // The top bracket is to the right of the boxes, each set beside its pool.
  expect(column(winners, 't1')).toBeGreaterThan(one.x + one.w);
  expect(centre(winners, 't1')).toBeLessThan(two.y);
  expect(centre(winners, 't2')).toBeGreaterThan(two.y);
  expect(centre(winners, 'tf')).toBeCloseTo((centre(winners, 't1') + centre(winners, 't2')) / 2, -1);
  // A line from each pool's box.
  expect(outOf(winners, one)).toHaveLength(1);
  expect(outOf(winners, two)).toHaveLength(1);
});

test('before start.gg says which pool feeds the top bracket, the top half is joined to Pool 1', () => {
  const sets = pools().map(s => (s.phase === 'Top 4' ? { ...s, slots: s.slots.map(slot => ({ ...slot, fromPool: undefined })) as typeof s.slots } : s));
  const [winners] = layoutBracket(sets);
  const [one, two] = winners.boxes;
  expect(outOf(winners, one)).toHaveLength(1);
  expect(outOf(winners, two)).toHaveLength(1);
});

test("a pool's last sets go in bracket order, each pair joined to the top bracket set they feed", () => {
  // A pool of eight, whose four last winners sets each send a player on.
  const pool = { phase: 'Pools', pool: 'Pool 1' };
  const other = { phase: 'Pools', pool: 'Pool 2' };
  const last = [1, 2, 3, 4].map(s => set(`q${s}`, 1, 'WR1', [p(`A${s}`, s), p(`B${s}`, 9 - s)], pool));
  const sets = [
    ...last,
    set('o1', 1, 'WR1', [p('X', 20), p('Y', 21)], other),
    set('t1', 1, 'WQF', [{ seedId: '1' }, { seedId: '2' }], { phase: 'Top 8' }),
    set('t2', 1, 'WQF', [{ seedId: '3' }, { seedId: '4' }], { phase: 'Top 8' }),
  ];
  // The top bracket's 1 v 4 is fed by the pool's sets of seeds 1 and 4, 2 v 3 by 2 and 3.
  const source: Record<string, string> = { 1: 'q1', 2: 'q4', 3: 'q2', 4: 'q3' };
  const [winners] = layoutBracket(sets, id => source[id]);
  const order = winners.sets.filter(s => s.set.pool === 'Pool 1').sort((a, b) => a.y - b.y).map(s => s.set.id);
  expect(order).toEqual(['q1', 'q4', 'q2', 'q3']);
  expect(centre(winners, 't1')).toBe((centre(winners, 'q1') + centre(winners, 'q4')) / 2);
  expect(centre(winners, 't2')).toBe((centre(winners, 'q2') + centre(winners, 'q3')) / 2);
});

test("a top bracket's losers sets sit between the pool sets their players leave from, through unlisted byes", () => {
  const pool = { phase: 'Pools', pool: 'Pool 1' };
  const sets = [
    set('l1', -1, 'LR1', [p('A', 5), p('B', 6)], pool),
    set('l2', -1, 'LR1', [p('C', 7), p('D', 8)], pool),
    set('l3', -1, 'LR1', [p('E', 9), p('F', 10)], pool),
    set('w', 1, 'WR1', [p('X', 1), p('Y', 2)], { phase: 'Pools', pool: 'Pool 2' }),
    // Each takes two players through byes start.gg doesn't list.
    set('t1', -3, 'LR2', [from('bye1'), from('bye2')], { phase: 'Top 8' }),
  ];
  const source: Record<string, string> = { bye1: 'l1', bye2: 'l3' };
  const [, losers] = layoutBracket(sets, id => source[id]);
  expect(centre(losers, 't1')).toBe((centre(losers, 'l1') + centre(losers, 'l3')) / 2);
  expect(losers.lines.filter(l => l.x === column(losers, 'l1') + 176)).toHaveLength(2);
});

// Regression: #200's Top 16 losers side starts with four LR2 sets, two fed
// from the pools and two that start.gg doesn't say the pools of. The two kinds
// were placed apart from each other, and overlapped, LR3 with them.
test("never puts a later phase's first sets on top of each other (#200)", () => {
  const sets = octagon200 as unknown as Parameters<typeof predictor>[0];
  const predicted = predictor(sets);
  for (const section of layoutBracket(sets, 'sourceOf' in predicted ? predicted.sourceOf : undefined)) {
    const columns = new Map<number, number[]>();
    section.sets.forEach(p => columns.set(p.x, [...(columns.get(p.x) ?? []), p.y]));
    columns.forEach(ys => {
      ys.sort((a, b) => a - b);
      ys.slice(1).forEach((y, i) => expect(y - ys[i]).toBeGreaterThanOrEqual(SET_H));
    });
    expect(Math.max(...section.sets.map(p => p.y + SET_H))).toBeLessThanOrEqual(section.height);
  }
});

// #200: each of the Top 16's first losers sets takes the winner of one pool
// losers set, as start.gg says (fromSet), and sits level with it, joined by a
// line straight across. Guessed, half were joined to two pool sets, half to none.
test("joins each of a Top 16's first losers sets to the one pool set it takes from (#200)", () => {
  const sets = octagon200 as unknown as Parameters<typeof predictor>[0];
  const predicted = predictor(sets);
  const losers = layoutBracket(sets, 'sourceOf' in predicted ? predicted.sourceOf : undefined).find(s => s.side === 'losers')!;
  const first = losers.sets.filter(p => p.set.phase === 'Top 16' && p.set.round === -3);
  expect(first).toHaveLength(4);
  for (const { set, x } of first) {
    const pool = set.slots.map(slot => slot.fromSet).filter(id => losers.sets.some(p => p.set.id === id));
    expect(pool).toHaveLength(1);
    const cy = centre(losers, set.id);
    expect(cy).toBe(centre(losers, pool[0]!));
    // One line in, flat.
    const into = losers.lines.filter(l => l.h === 1 && l.x + l.w === x && l.y === Math.round(cy));
    expect(into).toHaveLength(1);
    expect(losers.lines.filter(l => l.w === 1 && l.y + l.h > cy - SET_H / 2 && l.y < cy + SET_H / 2 && l.x < x && l.x > x - 40)
      .every(l => l.h === 1)).toBe(true);
  }
});

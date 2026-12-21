import { layoutBracket, Section, SET_H } from './layout';
import { fourPlayers, pools } from './fixtures';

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
  expect(winners.headers.map(h => h.label)).toEqual(['WR1', 'WF', 'GF', 'GFR']);
  expect(centre(winners, 'wf')).toBe((centre(winners, 'w1') + centre(winners, 'w2')) / 2);
  // The reset takes both players from grand finals, so it is drawn once, beside them.
  expect(centre(winners, 'gfr')).toBe(centre(winners, 'gf'));
  expect(column(winners, 'gfr')).toBeGreaterThan(column(winners, 'gf'));
  // Losers: a set fed from winners only starts a line of its own.
  expect(centre(losers, 'lf')).toBe(centre(losers, 'l1'));
  expect(losers.lines.length).toBe(3);
});

test('rounds go left to right in the order they are played', () => {
  const [winners] = layoutBracket([...fourPlayers].reverse());
  expect(winners.headers.map(h => h.label)).toEqual(['WR1', 'WF', 'GF', 'GFR']);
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

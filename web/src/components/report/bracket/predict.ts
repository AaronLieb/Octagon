import { BracketSet, BracketSlot, Player } from '../../../types';
import { sideOf } from './layout';

export type Seeded = Player & { seed?: number };

const seedOf = (p?: Seeded) => p?.seed || Infinity;

/**
 * Who is likely to play in a bracket's empty slots, by seed: the better seed
 * is expected to win each set. Returns the player expected in a slot that is
 * still empty, if anyone can be.
 */
export function predictor(sets: BracketSet[]) {
  const byId = new Map(sets.map(s => [s.id, s]));
  const memo = new Map<string, [Seeded | undefined, Seeded | undefined]>();

  const actual = (slot: BracketSlot): Seeded | undefined => slot.player && { ...slot.player, seed: slot.seed };

  // Whether a slot takes the loser of the set it comes from.
  const takesLoser = (set: BracketSet, from: BracketSet) =>
    (sideOf(set) === 'losers' && sideOf(from) === 'winners') || (set.roundText === 'GFR' && from.roundText === 'GF');

  const playerIn = (set: BracketSet, slot: BracketSlot): Seeded | undefined => {
    if (slot.player) return actual(slot);
    if (slot.seedId && fromPools().has(slot.seedId)) return fromPools().get(slot.seedId);
    const from = slot.from ? byId.get(slot.from) : undefined;
    if (!from) return undefined;
    const [winner, loser] = outcome(from);
    return takesLoser(set, from) ? loser : winner;
  };

  // Who a top bracket, like a Top 16, takes from the pools, by its seeds:
  // until the pools are done start.gg can't say, but its seeds' IDs run Pool 1,
  // Pool 2, Pool 1… best first. Each pool's best are the expected winners of
  // its last winners sets, best seed first.
  let pooled: Map<string, Seeded | undefined> | undefined;
  function fromPools() {
    if (pooled) return pooled;
    pooled = new Map();
    const pools = Array.from(new Set(sets.map(s => s.pool).filter((p): p is string => !!p)))
      .sort((a, b) => a.localeCompare(b, undefined, { numeric: true }));
    if (pools.length < 2) return pooled;
    const best = pools.map(pool => {
      const winners = sets.filter(s => s.pool === pool && sideOf(s) === 'winners');
      const fed = new Set(winners.flatMap(s => s.slots.map(slot => slot.from)));
      return winners
        .filter(s => !fed.has(s.id))
        .map(s => outcome(s)[0])
        .filter((p): p is Seeded => !!p)
        .sort((a, b) => seedOf(a) - seedOf(b));
    });
    const ids = Array.from(new Set(sets.filter(s => !s.pool).flatMap(s => s.slots.map(slot => slot.seedId))))
      .filter((id): id is string => !!id)
      .sort((a, b) => a.localeCompare(b, undefined, { numeric: true }));
    ids.forEach((id, k) => pooled!.set(id, best[k % pools.length][Math.floor(k / pools.length)]));
    return pooled;
  }

  // The set's winner and loser: as reported, or as expected by seed.
  function outcome(set: BracketSet): [Seeded | undefined, Seeded | undefined] {
    const known = memo.get(set.id);
    if (known) return known;
    memo.set(set.id, [undefined, undefined]); // no loops
    const [a, b] = set.slots.map(slot => playerIn(set, slot));
    let result: [Seeded | undefined, Seeded | undefined];
    if (set.winner) {
      result = set.winner === 1 ? [a, b] : [b, a];
    } else if (!a || !b) {
      result = [a ?? b, undefined];
    } else {
      result = seedOf(a) <= seedOf(b) ? [a, b] : [b, a];
    }
    memo.set(set.id, result);
    return result;
  }

  return (set: BracketSet, slot: BracketSlot): Seeded | undefined => (slot.player ? undefined : playerIn(set, slot));
}

/** The sets to show for a player, in turn: their latest losers set, then their latest winners set. */
export function setsOf(sets: BracketSet[], name: string): BracketSet[] {
  const order = phaseOrder(sets);
  const latest = (side: 'winners' | 'losers') =>
    sets
      .filter(s => sideOf(s) === side && s.slots.some(slot => slot.player?.name === name))
      .sort((a, b) => order(b) - order(a))[0];
  return [latest('losers'), latest('winners')].filter((s): s is BracketSet => !!s);
}

/** How late a set is in the bracket: later phases, then later rounds. */
function phaseOrder(sets: BracketSet[]) {
  // A phase fed by another's pools, like a Top 16, comes after it.
  const later = new Set(sets.filter(s => s.slots.some(slot => slot.fromPool)).map(s => s.phase));
  return (s: BracketSet) => (later.has(s.phase) ? 1000 : 0) + Math.abs(s.round) * 2 + (s.roundText === 'GFR' ? 1 : 0);
}

/** The player a search means: an exact tag first, then one starting with it, then one containing it. */
export function findPlayer(sets: BracketSet[], query: string): string | undefined {
  const q = query.trim().toLowerCase();
  if (!q) return undefined;
  const names = Array.from(new Set(sets.flatMap(s => s.slots.map(slot => slot.player?.name).filter((n): n is string => !!n))));
  return (
    names.find(n => n.toLowerCase() === q) ??
    names.find(n => n.toLowerCase().startsWith(q)) ??
    names.find(n => n.toLowerCase().includes(q))
  );
}

import { BracketSet, BracketSlot, Player } from '../../../types';
import { bracketOrder, sideOf } from './layout';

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
    if (!from) return slot.from ? fromPools().get(slot.from) : undefined;
    const [winner, loser] = outcome(from);
    return takesLoser(set, from) ? loser : winner;
  };

  // Who a top bracket, like a Top 16, takes from the pools, by its seeds or
  // by the bye sets start.gg doesn't list. Until the pools are done start.gg
  // can't say, but its seeds' IDs run Pool 1, Pool 2, Pool 1… best first (the
  // snake: seeds 1, 2, 3, 4 are from pools 1, 2, 2, 1). Each pool's best are the
  // expected winners of its last winners sets, then everyone else not
  // expected to be knocked out, best seed first.
  let pooled: Map<string, Seeded | undefined> | undefined;
  const sources = new Map<string, string>(); // seed ID → the pool set whose winner it is
  function fromPools() {
    if (pooled) return pooled;
    pooled = new Map();
    const pools = Array.from(new Set(sets.map(s => s.pool).filter((p): p is string => !!p)))
      .sort((a, b) => a.localeCompare(b, undefined, { numeric: true }));
    const n = pools.length;
    if (n < 2) return pooled;
    const bySeed = (a: Seeded, b: Seeded) => seedOf(a) - seedOf(b);
    const lastSets: string[][] = [];
    const qualifiers = pools.map(pool => {
      const ofPool = sets.filter(s => s.pool === pool);
      const winners = ofPool.filter(s => sideOf(s) === 'winners');
      const fed = new Set(winners.flatMap(s => s.slots.map(slot => slot.from)));
      // The sets that end the pool on winners, by who is expected to win them.
      const last = winners
        .filter(s => !fed.has(s.id))
        .map(s => ({ set: s, winner: outcome(s)[0] }))
        .filter((e): e is { set: BracketSet; winner: Seeded } => !!e.winner)
        .sort((a, b) => bySeed(a.winner, b.winner));
      lastSets.push(last.map(e => e.set.id));
      const through = last.map(e => e.winner);
      const out = new Set(ofPool.filter(s => sideOf(s) === 'losers').map(s => outcome(s)[1]?.name));
      const players = new Map<string, Seeded>();
      ofPool.forEach(s => s.slots.forEach(slot => slot.player && players.set(slot.player.name, actual(slot)!)));
      const done = new Set(through.map(p => p.name));
      const rest = Array.from(players.values()).filter(p => !done.has(p.name) && !out.has(p.name)).sort(bySeed);
      return [...through, ...rest];
    });
    // The pool and place of the top bracket's seed s, counting from 0.
    const fromSeed = (s: number) => {
      const round = Math.floor(s / n);
      const pool = round % 2 === 0 ? s % n : n - 1 - (s % n);
      return qualifiers[pool][round];
    };
    const numeric = (a: string, b: string) => a.localeCompare(b, undefined, { numeric: true });
    const top = sets.filter(s => !s.pool);
    const ids = Array.from(new Set(top.flatMap(s => s.slots.map(slot => slot.seedId))))
      .filter((id): id is string => !!id)
      .sort(numeric);
    ids.forEach((id, k) => {
      pooled!.set(id, qualifiers[k % n][Math.floor(k / n)]);
      const source = lastSets[k % n][Math.floor(k / n)];
      if (source) sources.set(id, source);
    });
    // The losers side starts with sets of a player and a bye, unlisted: in
    // bracket order of the seeds after the winners side's, the worse of each
    // pair first (on #100, seeds 16, 9, 13, 12, 15, 10, 14, 11).
    const listed = new Set(sets.map(s => s.id));
    const byes = Array.from(new Set(top.filter(s => sideOf(s) === 'losers').flatMap(s => s.slots.map(slot => slot.from))))
      .filter((id): id is string => !!id && !listed.has(id))
      .sort(numeric);
    const order = bracketOrder(byes.length);
    if (order) {
      byes.forEach((id, i) => {
        const [better, worse] = [order[i - (i % 2)], order[i - (i % 2) + 1]];
        pooled!.set(id, fromSeed(ids.length + (i % 2 === 0 ? worse : better) - 1));
      });
    }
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

  const predicted = (set: BracketSet, slot: BracketSlot): Seeded | undefined => (slot.player ? undefined : playerIn(set, slot));
  /** The pool set whose winner a top bracket's seed is. */
  const sourceOf = (seedId: string): string | undefined => {
    fromPools();
    return sources.get(seedId);
  };
  return Object.assign(predicted, { sourceOf });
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


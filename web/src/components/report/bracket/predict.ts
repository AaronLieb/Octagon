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
    // start.gg says which pool set's winner or loser plays here.
    const source = slot.fromSet ? byId.get(slot.fromSet) : undefined;
    if (source) return outcome(source)[slot.fromLoser ? 1 : 0];
    if (slot.seedId && fromPools().has(slot.seedId)) return fromPools().get(slot.seedId);
    const from = slot.from ? byId.get(slot.from) : undefined;
    if (!from) {
      if (!slot.from) return undefined;
      const dropped = byes().get(slot.from);
      if (dropped) return outcome(dropped)[1];
      return fromPools().get(slot.from);
    }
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
  const sources = new Map<string, string>(); // seed or bye ID → the pool set its player leaves from
  function fromPools() {
    if (pooled) return pooled;
    pooled = new Map();
    const pools = Array.from(new Set(sets.map(s => s.pool).filter((p): p is string => !!p)))
      .sort((a, b) => a.localeCompare(b, undefined, { numeric: true }));
    const n = pools.length;
    if (n < 2) return pooled;
    const bySeed = (a: Seeded, b: Seeded) => seedOf(a) - seedOf(b);
    const numeric = (a: string, b: string) => a.localeCompare(b, undefined, { numeric: true });
    const top = sets.filter(s => !s.pool);
    // Where start.gg says a slot's player comes from. The rest is guessed below.
    const known = new Set<string>();
    top.forEach(s => s.slots.forEach(slot => {
      const key = slot.seedId ?? slot.from;
      const source = slot.fromSet ? byId.get(slot.fromSet) : undefined;
      if (!key || !source) return;
      known.add(key);
      sources.set(key, source.id);
      pooled!.set(key, outcome(source)[slot.fromLoser ? 1 : 0]);
    }));
    const ids = Array.from(new Set(top.flatMap(s => s.slots.map(slot => slot.seedId))))
      .filter((id): id is string => !!id)
      .sort(numeric);
    // The losers side starts with sets of a player and a bye, unlisted: in
    // bracket order of the seeds after the winners side's, the worse of each
    // pair first (on #100, seeds 16, 9, 13, 12, 15, 10, 14, 11).
    const listed = new Set(sets.map(s => s.id));
    const byes = Array.from(new Set(top.filter(s => sideOf(s) === 'losers').flatMap(s => s.slots.map(slot => slot.from))))
      .filter((id): id is string => !!id && !listed.has(id))
      .sort(numeric);
    const dropping = byes.length % n === 0 ? byes.length / n : 0; // players each pool sends to its losers side

    // Each pool's players for the top bracket, best first, with the set each
    // leaves the pool from: its winners side's, then its losers side's.
    type Exit = { set: BracketSet; player: Seeded };
    const isExit = (e: { set: BracketSet; player?: Seeded }): e is Exit => !!e.player;
    const byPlayer = (a: Exit, b: Exit) => bySeed(a.player, b.player);
    const exits = pools.map(pool => {
      const ofPool = sets.filter(s => s.pool === pool);
      const winners = ofPool.filter(s => sideOf(s) === 'winners');
      const losers = ofPool.filter(s => sideOf(s) === 'losers');
      const fed = new Set(winners.flatMap(s => s.slots.map(slot => slot.from)));
      // The sets that end the pool on winners, by who is expected to win them.
      const lastWinners = winners.filter(s => !fed.has(s.id));
      const through = lastWinners.map(s => ({ set: s, player: outcome(s)[0] })).filter(isExit).sort(byPlayer);
      // On losers: the winners of its last losers sets, and the losers of its
      // last winners sets that go out through a bye start.gg doesn't list.
      const fedLosers = new Set(losers.flatMap(s => s.slots.map(slot => slot.from)));
      const out = losers.filter(s => !fedLosers.has(s.id)).map(s => ({ set: s, player: outcome(s)[0] })).filter(isExit);
      if (out.length < dropping) {
        out.push(...lastWinners.filter(s => !fedLosers.has(s.id)).map(s => ({ set: s, player: outcome(s)[1] })).filter(isExit));
      }
      if (out.length === dropping) return [...through, ...out.sort(byPlayer)];
      // Otherwise everyone not expected through on winners or knocked out, without the set they leave from.
      const knocked = new Set(losers.map(s => outcome(s)[1]?.name));
      const players = new Map<string, Seeded>();
      ofPool.forEach(s => s.slots.forEach(slot => slot.player && players.set(slot.player.name, actual(slot)!)));
      const done = new Set(through.map(e => e.player.name));
      const rest = Array.from(players.values()).filter(p => !done.has(p.name) && !knocked.has(p.name)).sort(bySeed);
      return [...through, ...rest.map(player => ({ set: undefined, player }))];
    });
    const take = (id: string, pool: number, place: number) => {
      if (known.has(id)) return;
      const exit = exits[pool][place];
      pooled!.set(id, exit?.player);
      if (exit?.set) sources.set(id, exit.set.id);
    };
    ids.forEach((id, k) => take(id, k % n, Math.floor(k / n)));
    const order = bracketOrder(byes.length);
    if (order) {
      byes.forEach((id, i) => {
        const [better, worse] = [order[i - (i % 2)], order[i - (i % 2) + 1]];
        // The pool and place of the top bracket's seed s, counting from 0: the snake.
        const s = ids.length + (i % 2 === 0 ? worse : better) - 1;
        const round = Math.floor(s / n);
        take(id, round % 2 === 0 ? s % n : n - 1 - (s % n), round);
      });
    }
    return pooled;
  }

  // Losers sets take some players through byes start.gg doesn't list: the
  // losers of winners sets that no listed set takes, in a pool or a bracket
  // without them (four players: both first-round losers). Each
  // losers round with byes takes the next winners round's losers, in ID order
  // and then in reverse, alternately (as on #100). Unlisted bye → winners set.
  let dropped: Map<string, BracketSet> | undefined;
  function byes() {
    if (dropped) return dropped;
    dropped = new Map();
    const numeric = (a: BracketSet | string, b: BracketSet | string) =>
      (typeof a === 'string' ? a : a.id).localeCompare(typeof b === 'string' ? b : b.id, undefined, { numeric: true });
    // Each pool, or each phase without them.
    const group = (s: BracketSet) => `${s.phase ?? ''}\u0000${s.pool ?? ''}`;
    new Set(sets.map(group)).forEach(key => {
      const ofPool = sets.filter(s => group(s) === key);
      const winners = ofPool.filter(s => sideOf(s) === 'winners');
      const losers = ofPool.filter(s => sideOf(s) === 'losers');
      const taken = new Set(losers.flatMap(s => s.slots.map(slot => slot.from)));
      const fed = new Set(winners.flatMap(s => s.slots.map(slot => slot.from)));
      // By round: winners sets whose losers go through an unlisted bye, and those byes.
      const dropping = new Map<number, BracketSet[]>();
      winners
        .filter(s => !taken.has(s.id) && fed.has(s.id) && s.roundText !== 'GF') // grand finals' loser goes to the reset
        .forEach(s => dropping.set(s.round, [...(dropping.get(s.round) ?? []), s]));
      const waiting = new Map<number, string[]>();
      losers.forEach(s => s.slots.forEach(slot => {
        if (slot.from && !byId.has(slot.from)) waiting.set(s.round, [...(waiting.get(s.round) ?? []), slot.from]);
      }));
      const from = Array.from(dropping.keys()).sort((a, b) => a - b);
      const into = Array.from(waiting.keys()).sort((a, b) => b - a); // -4, then -5
      const fits = into.every((round, i) => (dropping.get(from[i]) ?? []).length === waiting.get(round)!.length);
      if (fits) {
        into.forEach((round, i) => {
          const sources = (dropping.get(from[i]) ?? []).sort(numeric);
          const ids = waiting.get(round)!.sort(numeric);
          if (i % 2 === 1) sources.reverse();
          ids.forEach((id, j) => dropped!.set(id, sources[j]));
        });
        return;
      }
      // Otherwise a winners round's losers can go through byes for more than
      // one round: with 13 players (#193), first-round losers each get a bye,
      // then meet in pairs, and LR2 takes those of the pairs that are byes too.
      // They keep their order: the byes, down the losers bracket, take the
      // winners sets' losers in ID order.
      const sources = from.flatMap(round => dropping.get(round)!.sort(numeric));
      const ids = downTheBracket(losers);
      if (sources.length === ids.length) ids.forEach((id, j) => dropped!.set(id, sources[j]));
    });
    return dropped;
  }

  // The unlisted IDs losers sets take players from, in order down the
  // bracket: from its last set, each slot above the next.
  function downTheBracket(losers: BracketSet[]): string[] {
    const ids = new Set(losers.map(s => s.id));
    const fed = new Set(losers.flatMap(s => s.slots.map(slot => slot.from)));
    const out: string[] = [];
    const walk = (s: BracketSet) =>
      s.slots.forEach(slot => {
        if (!slot.from || slot.player) return;
        if (ids.has(slot.from)) walk(byId.get(slot.from)!);
        else if (!byId.has(slot.from)) out.push(slot.from);
      });
    losers.filter(s => !fed.has(s.id)).forEach(walk);
    return out;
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
  /** The pool set a top bracket's seed, or unlisted bye, takes its player from. */
  const sourceOf = (id: string): string | undefined => {
    fromPools();
    return sources.get(id);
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


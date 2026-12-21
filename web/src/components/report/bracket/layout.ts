import { BracketSet } from '../../../types';

// Sizes in pixels. A set is drawn SET_H tall in a column COL wide.
export const SET_H = 48;
const ROW = 62; // a set and the gap under it, in the first round
export const COL = 176;
const COL_GAP = 22;
const PHASE_GAP = 46; // between the pools and the top bracket
const HEAD = 24; // the round names
const PAD_TOP = 22; // inside a pool's box, above its sets
const PAD_BOTTOM = 12;
const BAND_GAP = 18; // between pools
const BOX_X = 14; // inside a pool's box, beside its sets

export type Side = 'winners' | 'losers';

export interface Placed {
  set: BracketSet;
  x: number;
  y: number; // top
}

export interface Line {
  x: number;
  y: number;
  w: number;
  h: number;
}

export interface Box {
  label: string;
  x: number;
  y: number;
  w: number;
  h: number;
}

/** One side of the bracket, winners or losers, with everything placed. */
export interface Section {
  side: Side;
  width: number;
  height: number;
  sets: Placed[];
  lines: Line[];
  boxes: Box[];
  headers: { label: string; x: number }[];
}

export const sideOf = (set: BracketSet): Side => (set.round < 0 ? 'losers' : 'winners');

/** Rounds in the order they're played: grand finals before their reset. */
const roundOrder = (set: BracketSet) => Math.abs(set.round) * 2 + (set.roundText === 'GFR' ? 1 : 0);

const bestSeed = (set: BracketSet) =>
  Math.min(...set.slots.map(s => (s.player && s.seed ? s.seed : Infinity)));

/**
 * Lays out a bracket as one: each column a round, and each set midway between
 * the sets that feed it, joined to them by lines. A phase split into pools
 * draws each pool as a band of the same columns, in a box; the next phase,
 * like a Top 16, carries on to the right, each set joined to the pool its
 * players come from.
 */
export function layoutBracket(sets: BracketSet[]): Section[] {
  // Phases in order: one fed by another's pools comes after it.
  const phases: string[] = [];
  sets.forEach(s => phases.includes(s.phase) || phases.push(s.phase));
  const fed = (phase: string) => sets.some(s => s.phase === phase && s.slots.some(slot => slot.fromPool));
  phases.sort((a, b) => Number(fed(a)) - Number(fed(b)));
  const byId = new Map(sets.map(s => [s.id, s]));

  return (['winners', 'losers'] as Side[]).flatMap(side => {
    const inSide = sets.filter(s => sideOf(s) === side);
    if (!inSide.length) return [];
    const placed: Placed[] = [];
    const lines: Line[] = [];
    const boxes: Box[] = [];
    const headers: Section['headers'] = [];
    const centre = new Map<string, { x: number; cy: number }>();
    // A later phase's first sets, in order down the page.
    const firsts: BracketSet[] = [];
    const poolBands = new Map<string, { right: number; top: number; bottom: number }>();
    let x0 = 0;
    let height = 0;

    phases.forEach((phase, pi) => {
      const ofPhase = inSide.filter(s => s.phase === phase);
      if (!ofPhase.length) return;
      const pools: string[] = [];
      ofPhase.forEach(s => pools.includes(s.pool ?? '') || pools.push(s.pool ?? ''));
      const boxed = pools.length > 1 || pools[0] !== '';
      // Columns: the phase's rounds, the same in each pool.
      const orders = Array.from(new Set(ofPhase.map(roundOrder))).sort((a, b) => a - b);
      const startX = x0 + (boxed ? BOX_X + 2 : 0);
      const colX = (s: BracketSet) => startX + orders.indexOf(roundOrder(s)) * (COL + COL_GAP);
      orders.forEach(order => {
        const first = ofPhase.find(s => roundOrder(s) === order)!;
        headers.push({ label: first.roundText, x: colX(first) });
      });
      const width = orders.length * COL + (orders.length - 1) * COL_GAP;

      // Each pool's sets, as trees: a set's children are the sets on this side
      // of the same pool whose winners play in it.
      const trees = pools.map(pool => {
        const group = ofPhase.filter(s => (s.pool ?? '') === pool);
        const ids = new Set(group.map(s => s.id));
        // A grand final reset takes both its players from the grand final: one child.
        const children = (s: BracketSet) =>
          Array.from(new Set(s.slots.map(slot => slot.from).filter((id): id is string => !!id && ids.has(id)))).map(id => byId.get(id)!);
        const isChild = new Set(group.flatMap(s => children(s).map(c => c.id)));
        const best = new Map<string, number>();
        const subtreeBest = (s: BracketSet): number => {
          if (!best.has(s.id)) best.set(s.id, Math.min(bestSeed(s), ...children(s).map(subtreeBest)));
          return best.get(s.id)!;
        };
        const roots = group.filter(s => !isChild.has(s.id)).sort((a, b) => subtreeBest(a) - subtreeBest(b));
        const leaves = (s: BracketSet): number => children(s).reduce((n, c) => n + leaves(c), 0) || 1;
        return { pool, roots, children, count: roots.reduce((n, r) => n + leaves(r), 0) };
      });

      // The first phase sets the height; a later one spreads over it.
      const spread = pi > 0 && height > 0 && !boxed;
      let y = HEAD;
      trees.forEach(tree => {
        const spacing = spread ? Math.max(ROW, height / tree.count) : ROW;
        const bandH = spacing * tree.count;
        const top = spread ? HEAD + Math.max(0, (height - bandH) / 2) : y + (boxed ? PAD_TOP : 0);
        let leaf = 0;
        const place = (s: BracketSet): number => {
          const kids = tree.children(s);
          if (!kids.length && spread) firsts.push(s);
          const cy = kids.length
            ? kids.map(place).reduce((a, b) => a + b, 0) / kids.length
            : top + (leaf++ + 0.5) * spacing;
          centre.set(s.id, { x: colX(s), cy });
          placed.push({ set: s, x: colX(s), y: Math.round(cy - SET_H / 2) });
          return cy;
        };
        tree.roots.forEach(place);
        if (boxed) {
          const box = { label: tree.pool || phase, x: x0, y, w: width + 2 * (BOX_X + 2), h: bandH + PAD_TOP + PAD_BOTTOM };
          boxes.push(box);
          poolBands.set(tree.pool || phase, { right: box.x + box.w, top: box.y + PAD_TOP, bottom: box.y + box.h - PAD_BOTTOM });
          y += box.h + BAND_GAP;
        } else {
          y = top + bandH;
        }
      });
      height = Math.max(height, (boxed ? y - BAND_GAP : y) - HEAD);
      x0 = startX + width + (boxed ? BOX_X + 2 : 0) + PHASE_GAP;
    });

    // Lines: out of each set that feeds another, along, up or down, and in.
    const elbow = (fromX: number, fromY: number, toX: number, toY: number) => {
      const mid = Math.round((fromX + toX) / 2);
      lines.push({ x: fromX, y: Math.round(fromY), w: mid - fromX, h: 1 });
      lines.push({ x: mid, y: Math.round(Math.min(fromY, toY)), w: 1, h: Math.round(Math.abs(toY - fromY)) + 1 });
      lines.push({ x: mid, y: Math.round(toY), w: toX - mid, h: 1 });
    };
    placed.forEach(({ set, x }) => {
      const cy = centre.get(set.id)!.cy;
      Array.from(new Set(set.slots.map(slot => slot.from))).forEach(id => {
        const from = id && byId.get(id);
        if (from && sideOf(from) === side && from.phase === set.phase && (from.pool ?? '') === (set.pool ?? '')) {
          const f = centre.get(from.id)!;
          elbow(f.x + COL, f.cy, x, cy);
        }
      });
      // A top bracket's set, from the pool its players come from. Until start.gg
      // says, as while the pools are played, it is the pool beside it: start.gg
      // snakes the top bracket's seeds, so the top half comes from Pool 1.
      let from = Array.from(new Set(set.slots.map(s => s.fromPool).filter((p): p is string => !!p)));
      const i = firsts.indexOf(set);
      if (!from.length && i >= 0 && boxes.length > 1) from = [boxes[Math.floor((i * boxes.length) / firsts.length)].label];
      from.forEach(pool => {
        const band = poolBands.get(pool);
        if (band) elbow(band.right, Math.min(Math.max(cy, band.top + 12), band.bottom - 12), x, cy);
      });
    });

    const width = Math.max(...placed.map(p => p.x + COL)) + 2;
    return [{ side, width, height: HEAD + height + 4, sets: placed, lines, boxes, headers }];
  });
}

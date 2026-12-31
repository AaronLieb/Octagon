/** A random number in [0, 1), like Math.random. */
export type Random = () => number;

export const TURNS = 6;
/** How far from a segment's middle the wheel may stop, as a share of the segment. */
const JITTER = 0.7;

const mod = (a: number, n: number) => ((a % n) + n) % n;

/** The segment under the pointer at the top when the wheel is turned `rotation` degrees clockwise. */
export function segmentAt(rotation: number, segments: number): number {
  const size = 360 / segments;
  return Math.floor(mod(-rotation, 360) / size) % segments;
}

/**
 * Picks a winner and the rotation, in degrees clockwise and more than TURNS full
 * turns past `from`, that leaves the winner's segment under the pointer.
 */
export function spin(segments: number, from: number, random: Random): { winner: number; rotation: number } {
  const winner = Math.min(Math.floor(random() * segments), segments - 1);
  const size = 360 / segments;
  const stop = (winner + 0.5 + (random() - 0.5) * JITTER) * size;
  return { winner, rotation: from + TURNS * 360 + mod(-stop - from, 360) };
}

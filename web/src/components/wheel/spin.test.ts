import { segmentAt, spin, TURNS } from './spin';

const sequence = (...values: number[]) => () => values.shift() ?? 0;

test.each([
  [1, 0, [0.99, 0.5], 0],
  [4, 0, [0, 0.5], 0],
  [4, 0, [0.5, 0], 2],
  [4, 123, [0.99, 0.99], 3],
  [7, -720, [0.3, 0.2], 2],
  [24, 5000, [0.75, 0.9], 18],
])('with %i players from %i°, a draw of %j wins segment %i, and the wheel stops on it', (segments, from, draws, winner) => {
  const result = spin(segments, from, sequence(...draws));
  expect(result.winner).toBe(winner);
  expect(segmentAt(result.rotation, segments)).toBe(winner);
  expect(result.rotation - from).toBeGreaterThanOrEqual(TURNS * 360);
  expect(result.rotation - from).toBeLessThan((TURNS + 1) * 360);
});

test('stops in the middle of the segment when the jitter draw is even', () => {
  expect(spin(4, 0, sequence(0.25, 0.5)).rotation).toBe(TURNS * 360 + 225);
});

test('a random source that returns 1 still picks the last player', () => {
  expect(spin(3, 0, () => 1).winner).toBe(2);
});

test('the segment under the pointer moves backwards as the wheel turns clockwise', () => {
  expect([0, 1, 89, 90, 180, 270, 359, 360].map(r => segmentAt(r, 4))).toEqual([0, 3, 3, 3, 2, 1, 0, 0]);
});

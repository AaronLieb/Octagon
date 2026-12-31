/** The bottle, as pixel art pointing up: its neck is what picks the winner. */

const SPRITE = [
  '...ooooo...',
  '...oCcco...',
  '...occco...',
  '...ooooo...',
  '...ohgdo...',
  '...ohgdo...',
  '...ohgdo...',
  '...ohgdo...',
  '...ohgdo...',
  '...ohgdo...',
  '...ohgdo...',
  '..ohhgddo..',
  '..ohhgddo..',
  '.ohhgggddo.',
  'ohhggggggdo',
  'ohhggggggdo',
  'ohhggggggdo',
  'ohllllllldo',
  'ohllllllldo',
  'ohlrrrrrldo',
  'ohlrrrrrldo',
  'ohllllllldo',
  'ohlllsllldo',
  'ohllllllldo',
  'ohhggggggdo',
  'ohhggggggdo',
  'ohhggggggdo',
  'ohhggggggdo',
  'ohhggggggdo',
  'ohhggggggdo',
  '.ohggggddo.',
  '..ooooooo..',
];

const COLORS: Record<string, string> = {
  o: '#0d2412',
  g: '#2c6b35',
  d: '#1c4824',
  h: '#6fae6a',
  l: '#cdbb8e',
  r: '#8a2c25',
  s: '#5a3a22',
  c: '#9a7a35',
  C: '#d8bc6a',
};

/** The row the bottle spins around: the middle of its body, not of the sprite. */
const PIVOT = 19;

export const BOTTLE_WIDTH = SPRITE[0].length;
export const BOTTLE_HEIGHT = SPRITE.length;

/** Paints the sprite, or its silhouette in `shadow`, one canvas pixel per sprite pixel. */
export function paintBottle(ctx: CanvasRenderingContext2D, shadow?: string): void {
  SPRITE.forEach((row, y) => {
    [...row].forEach((key, x) => {
      if (key === '.') return;
      ctx.fillStyle = shadow ?? COLORS[key];
      ctx.fillRect(x, y, 1, 1);
    });
  });
}

/** Draws `sprite` (from paintBottle) turned `degrees` clockwise around (x, y), `scale` canvas pixels per sprite pixel. */
export function drawBottle(ctx: CanvasRenderingContext2D, sprite: CanvasImageSource, x: number, y: number, degrees: number, scale: number): void {
  ctx.save();
  ctx.imageSmoothingEnabled = false;
  ctx.translate(x, y);
  ctx.rotate((degrees * Math.PI) / 180);
  ctx.drawImage(sprite, (-BOTTLE_WIDTH / 2) * scale, -PIVOT * scale, BOTTLE_WIDTH * scale, BOTTLE_HEIGHT * scale);
  ctx.restore();
}

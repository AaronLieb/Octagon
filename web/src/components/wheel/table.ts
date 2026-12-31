/** The bar table under the bottle, drawn once as pixel art at `size`×`size`. */

type RGB = [number, number, number];

const PLANKS: RGB[] = [[74, 45, 28], [66, 40, 24], [80, 50, 30], [70, 42, 27]];
const SEAM: RGB = [28, 16, 10];
const STAIN: RGB = [40, 26, 20];
const SCRATCH: RGB = [120, 86, 58];
const BAYER = [0, 8, 2, 10, 12, 4, 14, 6, 3, 11, 1, 9, 15, 7, 13, 5];
const SHADES = 7;

/** A seeded random source, so the table looks the same every time it's drawn. */
export function seeded(seed: number): () => number {
  let a = seed >>> 0;
  return () => {
    a = (a + 0x6d2b79f5) >>> 0;
    let t = a;
    t = Math.imul(t ^ (t >>> 15), t | 1);
    t ^= t + Math.imul(t ^ (t >>> 7), t | 61);
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

interface Mark { x: number; y: number; r: number; gap: number; width: number }

export function drawTable(ctx: CanvasRenderingContext2D, size: number, seed = 7): void {
  const random = seeded(seed);
  const plank = Math.round(size / 9);
  const ends = Array.from({ length: Math.ceil(size / plank) }, () => Math.floor(random() * size));
  const phase = ends.map(() => random() * 100);
  const rings: Mark[] = Array.from({ length: 3 }, () => ({
    x: size * (0.2 + random() * 0.6), y: size * (0.2 + random() * 0.6),
    r: size * (0.045 + random() * 0.02), gap: random() * Math.PI * 2, width: random() < 0.5 ? 1 : 1.6,
  }));
  const spots = Array.from({ length: 6 }, () => [Math.floor(random() * size), Math.floor(random() * size)]);
  const scratches = Array.from({ length: 5 }, () => ({
    x: random() * size, y: random() * size, dx: (random() - 0.5) * 2, len: 6 + random() * 10,
  }));

  const image = ctx.createImageData(size, size);
  const c = size / 2;
  for (let y = 0; y < size; y++) {
    const row = Math.floor(y / plank);
    const base = PLANKS[row % PLANKS.length];
    for (let x = 0; x < size; x++) {
      const seam = y % plank === 0 || x === ends[row];
      const grain = Math.sin((y + 2.5 * Math.sin(x / 17 + phase[row])) * 1.7 + phase[row]);
      let color: RGB = seam ? SEAM : base.map(v => v + grain * 7) as RGB;

      for (const ring of rings) {
        const d = Math.hypot(x - ring.x, y - ring.y);
        const a = Math.atan2(y - ring.y, x - ring.x) - ring.gap;
        const inGap = ((a % (Math.PI * 2)) + Math.PI * 2) % (Math.PI * 2) < 1.1;
        if (Math.abs(d - ring.r) < ring.width && !inGap) color = mix(color, STAIN, 0.55);
      }

      const light = Math.max(0.18, 1 - 0.85 * ((x - c) ** 2 + (y - c * 0.92) ** 2) / (c * c));
      const lit = color.map((v, i) => v * light * (i === 0 ? 1.12 : i === 1 ? 1.0 : 0.85)) as RGB;
      const threshold = (BAYER[(y % 4) * 4 + (x % 4)] + 0.5) / 16;
      const at = (y * size + x) * 4;
      for (let i = 0; i < 3; i++) image.data[at + i] = quantize(lit[i], threshold);
      image.data[at + 3] = 255;
    }
  }
  ctx.putImageData(image, 0, 0);

  ctx.fillStyle = rgb(SEAM);
  for (const [x, y] of spots) ctx.fillRect(x, y, 1, 1);
  ctx.fillStyle = `rgba(${SCRATCH.join(',')}, 0.35)`;
  for (const s of scratches) {
    for (let i = 0; i < s.len; i++) ctx.fillRect(Math.round(s.x + i), Math.round(s.y + i * s.dx * 0.4), 1, 1);
  }
}

const mix = (a: RGB, b: RGB, t: number): RGB => a.map((v, i) => v + (b[i] - v) * t) as RGB;
const rgb = (c: RGB) => `rgb(${c.join(',')})`;

function quantize(value: number, threshold: number): number {
  const step = 255 / (SHADES * 4);
  return Math.min(255, Math.floor(value / step + threshold) * step);
}

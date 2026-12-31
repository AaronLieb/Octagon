import { Top8Response } from '../../types';
import { draw } from './draw';
import { grade, shapeOf } from './grade';
import { FONTS, Hit, Palette, Shape, gradedKey, hits, layout, sources } from './layout';

const VARIABLES: Record<keyof Palette, string> = {
  bg: '--bg-primary',
  bgTertiary: '--bg-tertiary',
  text: '--text-primary',
  textSecondary: '--text-secondary',
  accent: '--accent',
  onAccent: '--on-accent',
  redemption: '--redemption',
};

function readPalette(): Palette {
  const style = getComputedStyle(document.documentElement);
  const entries = Object.entries(VARIABLES).map(([name, variable]) => [name, style.getPropertyValue(variable).trim()]);
  return Object.fromEntries(entries);
}

/** Measures where a text's ink is by drawing it, as the browser's own measure is of all its height. */
function inkMeasure() {
  const scratch = document.createElement('canvas');
  const ctx = scratch.getContext('2d', { willReadFrequently: true });
  const known = new Map<string, { left: number; right: number }>();
  return (text: string, face: string, from: number, to: number) => {
    const key = [text, face, from, to].join('|');
    const found = known.get(key);
    if (found) return found;
    if (!ctx) return { left: 0, right: 0 };
    ctx.font = face;
    const advance = ctx.measureText(text).width;
    const pad = Math.ceil(advance), rows = Math.max(1, Math.round(to - from));
    scratch.width = Math.ceil(advance) + 2 * pad;
    scratch.height = rows;
    ctx.font = face;
    ctx.fillStyle = '#000';
    ctx.fillText(text, pad, to);
    const { data, width } = ctx.getImageData(0, 0, scratch.width, rows);
    let left = Infinity, right = -Infinity;
    for (let i = 3; i < data.length; i += 4) {
      if (data[i] < 96) continue;
      const x = ((i - 3) / 4) % width;
      left = Math.min(left, x);
      right = Math.max(right, x + 1);
    }
    const ink = right < left ? { left: 0, right: advance } : { left: left - pad, right: right - pad };
    known.set(key, ink);
    return ink;
  };
}

function loadImage(src: string): Promise<[string, HTMLImageElement] | null> {
  return new Promise(resolve => {
    const image = new Image();
    image.onload = () => resolve([src, image]);
    image.onerror = () => resolve(null);
    image.src = src;
  });
}

/** Draws the graphic on a canvas, once its fonts and images have loaded, and says where its characters are. */
export async function paint(canvas: HTMLCanvasElement, data: Top8Response): Promise<Hit[]> {
  const ctx = canvas.getContext('2d');
  if (!ctx) throw new Error("This browser can't draw the graphic");
  // The canvas draws a fallback font, without saying so, for a face that hasn't loaded.
  await Promise.all(FONTS.map(face => document.fonts.load(face)));
  const loaded = await Promise.all(sources(data).map(loadImage));
  const images = new Map<string, CanvasImageSource>();
  const shapes = new Map<string, Shape>();
  for (const [src, image] of loaded.filter(found => found !== null)) {
    images.set(src, image);
    shapes.set(src, shapeOf(image));
  }
  const measure = (text: string, face: string, spacing = 0) => {
    ctx.font = face;
    ctx.letterSpacing = `${spacing}px`;
    return ctx.measureText(text).width;
  };
  const palette = readPalette();
  const ops = layout(data, { palette, shape: src => shapes.get(src), measure, ink: inkMeasure() });
  for (const op of ops) {
    const image = images.get(op.kind === 'image' ? op.src : '');
    if (op.kind !== 'image' || !op.grade || !(image instanceof HTMLImageElement)) continue;
    const key = gradedKey(op.src, op.grade);
    if (!images.has(key)) images.set(key, grade(image, op.grade, palette.bg));
  }
  draw(ctx, ops, images);
  return hits(ops);
}

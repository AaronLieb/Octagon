import { Top8Response } from '../../types';
import { draw } from './draw';
import { grade, shapeOf } from './grade';
import { FONTS, Palette, Shape, gradedKey, layout, sources } from './layout';

const VARIABLES: Record<keyof Palette, string> = {
  bg: '--bg-primary',
  bgTertiary: '--bg-tertiary',
  text: '--text-primary',
  textSecondary: '--text-secondary',
  accent: '--accent',
  onAccent: '--on-accent',
  gold: '--warn',
  redemption: '--redemption',
};

function readPalette(): Palette {
  const style = getComputedStyle(document.documentElement);
  const entries = Object.entries(VARIABLES).map(([name, variable]) => [name, style.getPropertyValue(variable).trim()]);
  return Object.fromEntries(entries);
}

function loadImage(src: string): Promise<[string, HTMLImageElement] | null> {
  return new Promise(resolve => {
    const image = new Image();
    image.onload = () => resolve([src, image]);
    image.onerror = () => resolve(null);
    image.src = src;
  });
}

/** Draws the graphic on a canvas, once its fonts and images have loaded. */
export async function paint(canvas: HTMLCanvasElement, data: Top8Response) {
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
  const ops = layout(data, { palette, shape: src => shapes.get(src), measure });
  for (const op of ops) {
    const image = images.get(op.kind === 'image' ? op.src : '');
    if (op.kind !== 'image' || !op.grade || !(image instanceof HTMLImageElement)) continue;
    const key = gradedKey(op.src, op.grade);
    if (!images.has(key)) images.set(key, grade(image, op.grade, palette.bg));
  }
  draw(ctx, ops, images);
}

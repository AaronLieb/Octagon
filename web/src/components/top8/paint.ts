import { Top8Response } from '../../types';
import { draw } from './draw';
import { FONTS, Palette, layout, sources } from './layout';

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
  const images = new Map(loaded.filter(found => found !== null));
  const measure = (text: string, face: string, spacing = 0) => {
    ctx.font = face;
    ctx.letterSpacing = `${spacing}px`;
    return ctx.measureText(text).width;
  };
  const size = (src: string) => {
    const image = images.get(src);
    return image && { w: image.naturalWidth, h: image.naturalHeight };
  };
  draw(ctx, layout(data, { palette: readPalette(), size, measure }), images);
}

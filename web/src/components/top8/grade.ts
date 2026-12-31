import { Shape, alpha } from './layout';

function canvasOf(width: number, height: number) {
  const canvas = document.createElement('canvas');
  canvas.width = width;
  canvas.height = height;
  const ctx = canvas.getContext('2d');
  if (!ctx) throw new Error("This browser can't draw the graphic");
  return { canvas, ctx };
}

const SAMPLE = 96;

/** Measures where an image's picture is, from a small copy of it. */
export function shapeOf(image: HTMLImageElement): Shape {
  const { ctx } = canvasOf(SAMPLE, SAMPLE);
  ctx.drawImage(image, 0, 0, SAMPLE, SAMPLE);
  const { data } = ctx.getImageData(0, 0, SAMPLE, SAMPLE);
  let total = 0, x = 0, y = 0;
  for (let i = 0; i < SAMPLE * SAMPLE; i++) {
    const a = data[i * 4 + 3] / 255;
    total += a;
    x += a * ((i % SAMPLE) + 0.5);
    y += a * (Math.floor(i / SAMPLE) + 0.5);
  }
  const shape = { w: image.naturalWidth, h: image.naturalHeight };
  if (total === 0) return { ...shape, fill: 1, cx: 0.5, cy: 0.5 };
  return { ...shape, fill: total / (SAMPLE * SAMPLE), cx: x / total / SAMPLE, cy: y / total / SAMPLE };
}

/**
 * A render lit as if it stood in the graphic: a little dimmer and of less colour, the
 * card's colour washed over it, its darks deepened, a light from the top left with
 * shadow opposite, and its feet sunk into the dark of the background.
 */
export function grade(image: HTMLImageElement, color: string, dark: string): HTMLCanvasElement {
  const w = image.naturalWidth, h = image.naturalHeight;
  const { canvas, ctx } = canvasOf(w, h);
  ctx.drawImage(image, 0, 0);
  const wash = (mode: GlobalCompositeOperation, fill: string | CanvasGradient, opacity = 1) => {
    ctx.globalCompositeOperation = mode;
    ctx.globalAlpha = opacity;
    ctx.fillStyle = fill;
    ctx.fillRect(0, 0, w, h);
  };
  wash('multiply', '#dcdcdc');
  wash('saturation', '#808080', 0.30);
  wash('soft-light', color, 0.2);
  wash('color', color, 0.04);

  const light = ctx.createLinearGradient(0, 0, w * 0.7, h * 0.7);
  light.addColorStop(0, 'rgba(255, 255, 255, 0.5)');
  light.addColorStop(0.45, 'rgba(255, 255, 255, 0.12)');
  light.addColorStop(1, 'rgba(255, 255, 255, 0)');
  wash('soft-light', light);

  // Over itself, a picture's darks get darker and its lights lighter.
  ctx.globalCompositeOperation = 'overlay';
  ctx.globalAlpha = 0.5;
  ctx.drawImage(canvas, 0, 0);

  const shadow = ctx.createLinearGradient(w * 0.3, h * 0.15, w, h * 0.9);
  shadow.addColorStop(0, alpha(dark, 0));
  shadow.addColorStop(0.5, alpha(dark, 0.4));
  shadow.addColorStop(1, alpha(dark, 0.85));
  wash('multiply', shadow);

  const ground = ctx.createLinearGradient(0, h * 0.5, 0, h);
  ground.addColorStop(0, alpha(dark, 0));
  ground.addColorStop(1, alpha(dark, 0.35));
  wash('multiply', ground);
  wash('source-over', ground, 0.2);

  // The washes also coloured the see-through pixels: cut the picture back out.
  ctx.globalCompositeOperation = 'destination-in';
  ctx.globalAlpha = 1;
  ctx.drawImage(image, 0, 0);
  return canvas;
}

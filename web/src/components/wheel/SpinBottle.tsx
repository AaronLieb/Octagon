import React, { useCallback, useEffect, useRef, useState } from 'react';
import { BOTTLE_HEIGHT, BOTTLE_WIDTH, drawBottle, paintBottle } from './bottle';
import { Random, spin } from './spin';
import { drawTable } from './table';

/** How long a spin takes. */
export const SPIN_MS = 6000;

/** The canvas's own pixels; CSS scales them up without smoothing. */
const SIZE = 300;
/** The table and bottle are drawn at half the canvas's resolution, for bigger pixels than the names'. */
const CHUNK = 2;
const NAMES_AT = 116;
const MARGIN = 4;
const FONT = '8px Silkscreen';

const reducedMotion = () => window.matchMedia?.('(prefers-reduced-motion: reduce)').matches ?? false;
const easeOut = (t: number) => 1 - (1 - t) ** 4;

/** Where name `index` of `count` sits, counterclockwise from the top, so a clockwise spin reaches them in order of segmentAt. */
export function seat(index: number, count: number): { x: number; y: number } {
  const radians = (-(index + 0.5) * (360 / count) * Math.PI) / 180;
  return { x: Math.round(SIZE / 2 + NAMES_AT * Math.sin(radians)), y: Math.round(SIZE / 2 - NAMES_AT * Math.cos(radians)) };
}

function offscreen(width: number, height: number): HTMLCanvasElement {
  const canvas = document.createElement('canvas');
  canvas.width = width;
  canvas.height = height;
  return canvas;
}

interface Art { table: HTMLCanvasElement; bottle: HTMLCanvasElement; shadow: HTMLCanvasElement; layer: HTMLCanvasElement }

function makeArt(): Art | null {
  const table = offscreen(SIZE / CHUNK, SIZE / CHUNK);
  const bottle = offscreen(BOTTLE_WIDTH, BOTTLE_HEIGHT);
  const shadow = offscreen(BOTTLE_WIDTH, BOTTLE_HEIGHT);
  const contexts = [table, bottle, shadow].map(c => c.getContext('2d'));
  if (contexts.some(c => !c)) return null;
  drawTable(contexts[0]!, SIZE / CHUNK);
  paintBottle(contexts[1]!);
  paintBottle(contexts[2]!, 'rgba(8, 4, 2, 0.55)');
  return { table, bottle, shadow, layer: offscreen(SIZE / CHUNK, SIZE / CHUNK) };
}

function paint(ctx: CanvasRenderingContext2D, art: Art, names: string[], degrees: number, winner: number | null) {
  ctx.imageSmoothingEnabled = false;
  ctx.drawImage(art.table, 0, 0, SIZE, SIZE);

  ctx.font = FONT;
  ctx.textBaseline = 'top';
  names.forEach((name, i) => {
    const { x, y } = seat(i, names.length);
    const width = Math.ceil(ctx.measureText(name).width);
    const left = Math.min(SIZE - MARGIN - width - 3, Math.max(MARGIN + 3, Math.round(x - width / 2)));
    ctx.fillStyle = i === winner ? '#e0a83c' : 'rgba(14, 8, 4, 0.72)';
    ctx.fillRect(left - 3, y - 6, width + 6, 12);
    ctx.fillStyle = i === winner ? '#1a0e06' : '#e6d8b8';
    ctx.fillText(name, left, y - 4);
  });

  const layer = art.layer.getContext('2d');
  if (!layer) return;
  const middle = SIZE / CHUNK / 2;
  layer.clearRect(0, 0, art.layer.width, art.layer.height);
  drawBottle(layer, art.shadow, middle + 3, middle + 4, degrees, CHUNK);
  drawBottle(layer, art.bottle, middle, middle, degrees, CHUNK);
  ctx.drawImage(art.layer, 0, 0, SIZE, SIZE);
}

interface SpinBottleProps {
  names: string[];
  random?: Random;
}

/** A bottle spun on a bar table among `names`; where its neck stops is the winner. */
export function SpinBottle({ names: live, random = Math.random }: SpinBottleProps) {
  const [heading, setHeading] = useState(0);
  const [spinning, setSpinning] = useState<string[] | null>(null);
  const [winner, setWinner] = useState<number | null>(null);
  // The names stay as they were spun until the table is reset, whatever a refresh brings.
  const names = spinning ?? live;
  const canvas = useRef<HTMLCanvasElement>(null);
  const art = useRef<Art | null>(null);
  const shown = useRef(0);
  const timer = useRef<number | undefined>(undefined);
  const frame = useRef<number | undefined>(undefined);
  // The animation outlives renders, so it draws with whatever the latest names and winner are.
  const latestDraw = useRef<() => void>(() => {});

  const draw = useCallback(() => {
    const ctx = canvas.current?.getContext('2d');
    if (!ctx) return;
    art.current ??= makeArt();
    if (art.current) paint(ctx, art.current, names, shown.current, winner);
  }, [names, winner]);

  useEffect(() => {
    latestDraw.current = draw;
    draw();
    document.fonts?.load(FONT).then(draw, () => {});
  }, [draw]);

  useEffect(() => () => {
    window.clearTimeout(timer.current);
    if (frame.current !== undefined) cancelAnimationFrame(frame.current);
  }, []);

  const turning = spinning !== null && winner === null;

  const start = () => {
    if (live.length === 0 || turning) return;
    const entries = [...live];
    const still = reducedMotion();
    const result = spin(entries.length, heading, random);
    const from = shown.current;
    setSpinning(entries);
    setWinner(null);
    setHeading(result.rotation);
    if (still) {
      shown.current = result.rotation;
    } else {
      const began = performance.now();
      const step = (now: number) => {
        const t = Math.min(1, (now - began) / SPIN_MS);
        shown.current = from + (result.rotation - from) * easeOut(t);
        latestDraw.current();
        if (t < 1) frame.current = requestAnimationFrame(step);
      };
      frame.current = requestAnimationFrame(step);
    }
    timer.current = window.setTimeout(() => {
      shown.current = result.rotation;
      setWinner(result.winner);
    }, still ? 0 : SPIN_MS);
  };

  const reset = () => {
    setWinner(null);
    setSpinning(null);
  };

  return (
    <div className="bottle-area">
      <div className="bottle-stage">
        <canvas
          ref={canvas}
          width={SIZE}
          height={SIZE}
          className="bottle-table"
          data-heading={heading}
          role="img"
          aria-label={names.length ? `Bottle among ${names.join(', ')}` : 'Empty table'}
        />
        <button type="button" className="bottle-spin" aria-label="Spin" disabled={names.length === 0 || turning} onClick={start} />
      </div>
      <p className="bottle-winner" role={winner !== null ? 'status' : undefined}
        aria-label={winner !== null ? `${names[winner]} wins a free drink` : undefined}>
        {winner !== null ? names[winner] : ''}
      </p>
      {winner !== null && <button type="button" className="bottle-reset" onClick={reset}>Reset</button>}
    </div>
  );
}

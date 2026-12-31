import { Random } from './spin';

interface Piece {
  x: number;
  y: number;
  vx: number;
  vy: number;
  angle: number;
  spin: number;
  wobble: number;
  size: number;
  color: string;
}

const PIECES = 220;
const GRAVITY = 0.12;
const DRAG = 0.985;
const DURATION_MS = 5000;

/**
 * Throws confetti from both bottom corners of `canvas` toward the middle.
 * Returns a function that stops it and clears the canvas.
 */
export function confetti(canvas: HTMLCanvasElement, colors: string[], random: Random = Math.random): () => void {
  const context = canvas.getContext('2d');
  if (!context || colors.length === 0) return () => {};
  const scale = window.devicePixelRatio || 1;
  const width = canvas.clientWidth;
  const height = canvas.clientHeight;
  canvas.width = width * scale;
  canvas.height = height * scale;
  context.scale(scale, scale);

  const pieces: Piece[] = Array.from({ length: PIECES }, (_, i) => {
    const left = i % 2 === 0;
    const speed = 9 + random() * 9;
    const angle = (left ? -1 : -2.1) + (random() - 0.5) * 0.7;
    return {
      x: left ? 0 : width,
      y: height,
      vx: Math.cos(angle) * speed * (width / 900),
      vy: Math.sin(angle) * speed * (height / 700),
      angle: random() * Math.PI * 2,
      spin: (random() - 0.5) * 0.3,
      wobble: random() * Math.PI * 2,
      size: 7 + random() * 7,
      color: colors[Math.floor(random() * colors.length) % colors.length],
    };
  });

  const start = performance.now();
  let frame = 0;
  const draw = (now: number) => {
    const fade = Math.max(0, 1 - Math.max(0, now - start - DURATION_MS * 0.6) / (DURATION_MS * 0.4));
    context.clearRect(0, 0, width, height);
    context.globalAlpha = fade;
    for (const p of pieces) {
      p.vx *= DRAG;
      p.vy = p.vy * DRAG + GRAVITY;
      p.wobble += 0.1;
      p.x += p.vx + Math.sin(p.wobble) * 0.6;
      p.y += p.vy;
      p.angle += p.spin;
      context.save();
      context.translate(p.x, p.y);
      context.rotate(p.angle);
      context.scale(1, Math.cos(p.wobble));
      context.fillStyle = p.color;
      context.fillRect(-p.size / 2, -p.size / 4, p.size, p.size / 2);
      context.restore();
    }
    if (fade > 0) frame = requestAnimationFrame(draw);
    else context.clearRect(0, 0, width, height);
  };
  frame = requestAnimationFrame(draw);

  return () => {
    cancelAnimationFrame(frame);
    context.setTransform(1, 0, 0, 1, 0, 0);
    context.clearRect(0, 0, canvas.width, canvas.height);
  };
}

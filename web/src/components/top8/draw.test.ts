import { draw } from './draw';
import { Op, gradedKey } from './layout';

/** A canvas context that writes down what is drawn on it. */
function recorder() {
  const calls: string[] = [];
  const state: Record<string, unknown> = {};
  const ctx = new Proxy({}, {
    get: (_, name: string) => {
      if (name === 'createLinearGradient' || name === 'createRadialGradient') {
        return (...args: number[]) => ({ gradient: args, addColorStop: (at: number, color: string) => calls.push(`stop ${at} ${color}`) });
      }
      return name in state ? state[name] : (...args: unknown[]) => calls.push(`${name} ${args.map(a => (typeof a === 'object' ? 'image' : a)).join(' ')}`.trim());
    },
    set: (_, name: string, value) => {
      if (['save', 'restore'].includes(name)) return false;
      state[name] = value;
      calls.push(`${name} = ${typeof value === 'object' ? JSON.stringify(value) : value}`);
      return true;
    },
  });
  return { ctx: ctx as unknown as CanvasRenderingContext2D, calls };
}

test('draws rectangles, shapes, lines, text and images in order, each with its own settings', () => {
  const { ctx, calls } = recorder();
  const image = {} as CanvasImageSource;
  const ops: Op[] = [
    { kind: 'rect', x: 0, y: 0, w: 10, h: 20, fill: '#111111' },
    { kind: 'rect', x: 0, y: 0, w: 10, h: 20, fill: { from: [0, 0], to: [0, 20], stops: [[0, '#000000'], [1, '#ffffff']] }, stroke: '#222222', lineWidth: 2 },
    { kind: 'poly', points: [[0, 0], [4, 0], [2, 3]], fill: '#555555', stroke: '#666666', lineWidth: 4 },
    { kind: 'lines', lines: [[0, 0, 5, 5]], color: '#333333' },
    { kind: 'text', text: '1st', x: 5, y: 6, font: 'italic 900 20px "Barlow Condensed", sans-serif', color: '#444444', align: 'center', spacing: 2 },
    { kind: 'image', src: '/a.webp', x: 1, y: 2, w: 3, h: 4, clip: { x: 0, y: 0, w: 2, h: 2 }, shadow: 10 },
    { kind: 'image', src: '/missing.webp', x: 1, y: 2, w: 3, h: 4, shadow: 0 },
    { kind: 'image', src: '/a.webp', x: 5, y: 6, w: 7, h: 8, shadow: 0, grade: '#a78bfa' },
  ];
  draw(ctx, ops, new Map([['/a.webp', image], [gradedKey('/a.webp', '#a78bfa'), image]]));

  expect(calls).toEqual([
    'clearRect 0 0 1920 1080',
    'save', 'fillStyle = #111111', 'fillRect 0 0 10 20', 'restore',
    'save', 'stop 0 #000000', 'stop 1 #ffffff', 'fillStyle = {"gradient":[0,0,0,20]}', 'fillRect 0 0 10 20',
    'strokeStyle = #222222', 'lineWidth = 2', 'strokeRect 1 1 8 18', 'restore',
    'save', 'beginPath', 'moveTo 0 0', 'lineTo 4 0', 'lineTo 2 3', 'closePath',
    'strokeStyle = #666666', 'lineWidth = 4', 'stroke', 'fillStyle = #555555', 'fill', 'restore',
    'save', 'strokeStyle = #333333', 'lineWidth = 1', 'beginPath', 'moveTo 0 0', 'lineTo 5 5', 'stroke', 'restore',
    'save', 'font = italic 900 20px "Barlow Condensed", sans-serif', 'fillStyle = #444444', 'textAlign = center',
    'textBaseline = alphabetic', 'letterSpacing = 2px', 'fillText 1st 5 6', 'restore',
    'save', 'beginPath', 'rect 0 0 2 2', 'clip', 'shadowColor = rgba(0, 0, 0, 0.6)', 'shadowBlur = 10', 'shadowOffsetY = 7',
    'drawImage image 1 2 3 4', 'restore',
    'save', 'restore',
    'save', 'drawImage image 5 6 7 8', 'restore',
  ]);
});

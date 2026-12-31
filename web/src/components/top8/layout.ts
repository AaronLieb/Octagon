import { Top8Character, Top8Player, Top8Response } from '../../types';
import { ordinal } from '../../utils/ordinal';

export const WIDTH = 1920;
export const HEIGHT = 1080;

/** start.gg's ID for Random, which has no render. */
const RANDOM = 1746;

export const LOGO = '/octagon-logo.png';

/** The app's colours, as hex codes: the canvas can't read CSS variables. */
export interface Palette {
  bg: string;
  bgTertiary: string;
  text: string;
  textSecondary: string;
  accent: string;
  onAccent: string;
  gold: string;
  redemption: string;
}

export interface Rect { x: number; y: number; w: number; h: number }
export interface Size { w: number; h: number }

type Stops = [at: number, color: string][];
export type Fill =
  | string
  | { from: [number, number]; to: [number, number]; stops: Stops }
  | { center: [number, number]; radius: number; stops: Stops };

export type Op =
  | ({ kind: 'rect'; fill?: Fill; stroke?: string; lineWidth?: number } & Rect)
  | { kind: 'lines'; lines: [number, number, number, number][]; color: string }
  | { kind: 'text'; text: string; x: number; y: number; font: string; color: string; align?: 'center'; spacing?: number }
  | ({ kind: 'image'; src: string; clip?: Rect; shadow: number } & Rect);

export interface Tools {
  palette: Palette;
  /** An image's own size, if it loaded. */
  size: (src: string) => Size | undefined;
  measure: (text: string, font: string, spacing?: number) => number;
}

const channels = (hex: string) => [1, 3, 5].map(i => parseInt(hex.slice(i, i + 2), 16));

export function alpha(hex: string, a: number) {
  return `rgba(${channels(hex).join(', ')}, ${a})`;
}

/** `t` of the way from one colour to another. */
export function mix(from: string, to: string, t: number) {
  const a = channels(from), b = channels(to);
  return `#${a.map((c, i) => Math.round(c + (b[i] - c) * t).toString(16).padStart(2, '0')).join('')}`;
}

export const font = (weight: 600 | 700 | 800 | 900, size: number) =>
  `${weight === 600 ? '' : 'italic '}${weight} ${size}px "Barlow Condensed", sans-serif`;

/** The faces the graphic is drawn in, to load before drawing. */
export const FONTS = [font(900, 100), font(800, 100), font(700, 100), font(600, 100)];

export const renderOf = (c: Top8Character) => (c.id === RANDOM ? `/characters/${c.id}.webp` : `/renders/${c.id}.webp`);

/** Every image the graphic draws. */
export function sources(data: Top8Response): string[] {
  const players = [...data.top8, ...data.redemption.map(p => ({ ...p, characters: p.characters.slice(0, 1) }))];
  return [LOGO, ...new Set(players.flatMap(p => p.characters.map(renderOf)))];
}

/** A secondary's size beside the main: by its share of the games, between 40% and 62%. */
export function secondaryScale(games: number, mainGames: number) {
  return Math.max(0.4, Math.min(0.62, Math.sqrt(games / mainGames) * 0.75));
}

/** The tournament's day where it was held, like "October 5, 2026". */
export function dateText(startAt: string | undefined) {
  if (!startAt) return '';
  const [y, m, d] = startAt.slice(0, 10).split('-').map(Number);
  return new Date(Date.UTC(y, m - 1, d)).toLocaleDateString('en-US', { timeZone: 'UTC', month: 'long', day: 'numeric', year: 'numeric' });
}

const ELLIPSIS = '…';

interface Name { ops: Op[]; size: number; text: string }

/** A sponsor and tag on one line, shrunk to fit, and cut short if it is still too long at the smallest size. */
function nameOps(p: Top8Player, box: Rect, size: number, min: number, colors: { tag: string; sponsor: string }, t: Tools): Name {
  const sponsor = p.sponsor ?? '';
  const width = (tag: string, s: number) =>
    t.measure(tag, font(800, s)) + (sponsor ? t.measure(sponsor, font(700, s)) + s * 0.28 : 0);
  let s = size;
  while (s > min && width(p.tag, s) > box.w) s -= 1;
  let tag = p.tag;
  while (tag.length > 1 && width(tag === p.tag ? tag : tag + ELLIPSIS, s) > box.w) tag = tag.slice(0, -1).trimEnd();
  const text = tag === p.tag ? tag : tag + ELLIPSIS;
  const y = box.y + box.h / 2 + s * 0.35;
  const ops: Op[] = [];
  let x = box.x;
  if (sponsor) {
    ops.push({ kind: 'text', text: sponsor, x, y, font: font(700, s), color: colors.sponsor });
    x += t.measure(sponsor, font(700, s)) + s * 0.28;
  }
  ops.push({ kind: 'text', text, x, y, font: font(800, s), color: colors.tag });
  return { ops, size: s, text };
}

/** A player's characters in a card's art: the main biggest, the others in front of it at the bottom right. */
function artOps(p: Top8Player, art: Rect, t: Tools): Op[] {
  const [main, ...others] = p.characters.map(c => ({ ...c, src: renderOf(c), size: t.size(renderOf(c)) }));
  const ops: Op[] = [];
  if (main?.size) {
    const k = Math.min((art.w * (others.length ? 0.9 : 0.96)) / main.size.w, (art.h * 1.15) / main.size.h);
    const w = main.size.w * k, h = main.size.h * k;
    const left = others.length ? Math.max(-art.w * 0.04, (art.w * 0.84 - w) / 2) : (art.w - w) / 2;
    // Heads stay in the card: a tall render is cut at the feet, a short one stands on the name.
    const top = h > art.h ? 6 : art.h - h;
    ops.push({ kind: 'image', src: main.src, x: art.x + left, y: art.y + top, w, h, clip: art, shadow: 14 });
  }
  let right = art.x + art.w - 6;
  const secondaries: Op[] = [];
  for (const c of others) {
    if (!c.size) continue;
    const s = secondaryScale(c.games, main.games);
    const k = Math.min((art.h * s * 0.8) / c.size.h, (art.w * s * 0.95) / c.size.w);
    const w = c.size.w * k, h = c.size.h * k;
    secondaries.unshift({ kind: 'image', src: c.src, x: right - w, y: art.y + art.h - h, w, h, clip: art, shadow: 10 });
    right -= w * 0.7;
  }
  return [...ops, ...secondaries];
}

function cardOps(p: Top8Player, card: Rect, barH: number, t: Tools): Op[] {
  const { palette: c } = t;
  const color = p.placement === 1 ? c.gold : c.accent;
  const bar = { x: card.x, y: card.y + card.h - barH, w: card.w, h: barH };
  const placeSize = barH * 0.62, placeW = placeSize * 1.9, tagSize = Math.round(barH * 0.66);
  return [
    {
      kind: 'rect', ...card,
      fill: { from: [0, card.y], to: [0, card.y + card.h], stops: [[0, alpha(color, 0.22)], [0.6, alpha(c.bgTertiary, 0.55)], [1, alpha(c.bg, 0.2)]] },
    },
    { kind: 'text', text: String(p.placement), x: card.x + 10, y: card.y + card.h * 0.4, font: font(900, card.h * 0.5), color: alpha(c.text, 0.08) },
    ...artOps(p, { x: card.x, y: card.y + 10, w: card.w, h: card.h - barH - 10 }, t),
    { kind: 'rect', ...bar, fill: c.text },
    { kind: 'rect', ...bar, w: placeW, fill: color },
    { kind: 'text', text: ordinal(p.placement), x: bar.x + placeW / 2, y: bar.y + barH / 2 + placeSize * 0.35, font: font(900, placeSize), color: c.onAccent, align: 'center' },
    ...nameOps(p, { ...bar, x: bar.x + placeW + 12, w: bar.w - placeW - 24 }, tagSize, 24, { tag: c.onAccent, sponsor: mix(c.accent, c.onAccent, 0.55) }, t).ops,
    { kind: 'rect', ...card, stroke: p.placement === 1 ? c.gold : alpha(c.accent, 0.3), lineWidth: 2 },
  ];
}

const SIDE = 440;
const PAD = 36;

function backgroundOps({ palette: c }: Tools): Op[] {
  const lines: [number, number, number, number][] = [];
  for (let x = -HEIGHT; x < WIDTH; x += 62) {
    lines.push([x, 0, x + HEIGHT, HEIGHT], [x + HEIGHT, 0, x, HEIGHT]);
  }
  return [
    { kind: 'rect', x: 0, y: 0, w: WIDTH, h: HEIGHT, fill: c.bg },
    { kind: 'rect', x: 0, y: 0, w: WIDTH, h: HEIGHT, fill: { center: [WIDTH * 0.62, HEIGHT * 0.4], radius: 1100, stops: [[0, alpha(c.bgTertiary, 0.75)], [1, alpha(c.bgTertiary, 0)]] } },
    { kind: 'lines', lines, color: alpha(c.accent, 0.035) },
  ];
}

function sidebarOps(data: Top8Response, t: Tools): Op[] {
  const { palette: c } = t;
  const inner = SIDE - 2 * PAD;
  const ops: Op[] = [
    { kind: 'rect', x: 0, y: 0, w: SIDE, h: HEIGHT, fill: { from: [0, 0], to: [0, HEIGHT], stops: [[0, mix(c.bg, c.accent, 0.22)], [0.6, mix(c.bg, c.accent, 0.05)], [1, c.bg]] } },
    { kind: 'rect', x: SIDE - 4, y: 0, w: 4, h: HEIGHT, fill: c.accent },
    { kind: 'image', src: LOGO, x: (SIDE - 330) / 2, y: 12, w: 330, h: 330, shadow: 20 },
    { kind: 'text', text: 'TOP', x: PAD + 4, y: 432, font: font(900, 150), color: c.text },
    { kind: 'text', text: '8', x: PAD + 4 + t.measure('TOP ', font(900, 150)), y: 432, font: font(900, 150), color: c.accent },
  ];

  // "The Octagon #104": the number stands out.
  const [, before, number] = /^(.*?)\s*(#\d+)\s*$/.exec(data.name) ?? [undefined, data.name, ''];
  const title = before.toUpperCase();
  let size = 50;
  const titleWidth = (s: number) => t.measure(title, font(800, s)) + (number ? t.measure(` ${number}`, font(800, s)) : 0);
  while (size > 24 && titleWidth(size) > inner) size -= 1;
  ops.push({ kind: 'text', text: title, x: PAD + 4, y: 496, font: font(800, size), color: c.text });
  if (number) ops.push({ kind: 'text', text: number, x: PAD + 4 + t.measure(`${title} `, font(800, size)), y: 496, font: font(800, size), color: c.accent });

  ops.push({ kind: 'text', text: 'ULTIMATE SINGLES', x: PAD, y: 538, font: font(600, 28), color: c.textSecondary, spacing: 4 });
  ops.push({ kind: 'text', text: dateText(data.startAt).toUpperCase(), x: PAD, y: 578, font: font(600, 28), color: c.textSecondary, spacing: 4 });

  const rule = alpha(c.text, 0.12);
  const entrants = String(data.entrants);
  ops.push(
    { kind: 'rect', x: PAD, y: 604, w: inner, h: 2, fill: rule },
    { kind: 'text', text: entrants, x: PAD, y: 682, font: font(900, 78), color: c.text },
    { kind: 'text', text: 'ENTRANTS', x: PAD + t.measure(entrants, font(900, 78)) + 16, y: 682, font: font(800, 36), color: c.accent, spacing: 2 },
    { kind: 'rect', x: PAD, y: 700, w: inner, h: 2, fill: rule },
  );

  if (data.redemption.length > 0) {
    const CHIP = 64, GAP = 10;
    const top = HEIGHT - PAD + 2 - data.redemption.length * (CHIP + GAP);
    const heading = t.measure('REDEMPTION', font(900, 38), 1);
    ops.push(
      { kind: 'text', text: 'REDEMPTION', x: PAD, y: top - 6, font: font(900, 38), color: c.redemption, spacing: 1 },
      { kind: 'rect', x: PAD + heading + 14, y: top - 20, w: inner - heading - 14, h: 3, fill: alpha(c.redemption, 0.5) },
    );
    data.redemption.forEach((p, i) => {
      const y = top + GAP + i * (CHIP + GAP);
      const main = p.characters[0];
      const size = main && t.size(renderOf(main));
      ops.push(
        { kind: 'rect', x: PAD, y, w: inner, h: CHIP, fill: c.text },
        { kind: 'rect', x: PAD, y, w: 74, h: CHIP, fill: c.redemption },
        { kind: 'text', text: ordinal(p.placement), x: PAD + 37, y: y + CHIP / 2 + 12, font: font(900, 34), color: c.onAccent, align: 'center' },
        ...nameOps(p, { x: PAD + 86, y, w: inner - 86 - CHIP - 10, h: CHIP }, 34, 20, { tag: c.onAccent, sponsor: mix(c.accent, c.onAccent, 0.55) }, t).ops,
        { kind: 'rect', x: PAD + inner - CHIP, y, w: CHIP, h: CHIP, fill: c.bgTertiary },
      );
      if (main && size) {
        const k = Math.min((CHIP - 4) / size.w, (CHIP - 4) / size.h);
        const w = size.w * k, h = size.h * k;
        ops.push({ kind: 'image', src: renderOf(main), x: PAD + inner - CHIP / 2 - w / 2, y: y + CHIP - h, w, h, shadow: 0 });
      }
    });
  }
  return ops;
}

const GRID = { x: SIDE + 44, y: 44, gap: 20, top: 540, columns: 4 };

/** Where the top 8's cards go: four across, the best four in the taller row. */
export function cards(count: number): Rect[] {
  const w = (WIDTH - GRID.x - 44 - (GRID.columns - 1) * GRID.gap) / GRID.columns;
  const bottom = HEIGHT - 2 * GRID.y - GRID.top - GRID.gap;
  return Array.from({ length: Math.min(count, 8) }, (_, i) => {
    const row = Math.floor(i / GRID.columns);
    return { x: GRID.x + (i % GRID.columns) * (w + GRID.gap), y: GRID.y + row * (GRID.top + GRID.gap), w, h: row ? bottom : GRID.top };
  });
}

/** Everything the graphic draws, back to front. */
export function layout(data: Top8Response, t: Tools): Op[] {
  const boxes = cards(data.top8.length);
  return [
    ...backgroundOps(t),
    ...boxes.flatMap((box, i) => cardOps(data.top8[i], box, i < GRID.columns ? 70 : 60, t)),
    ...sidebarOps(data, t),
  ];
}

/** The players whose characters nobody reported, whom the graphic can't show. */
export function withoutCharacters(data: Top8Response): Top8Player[] {
  return [...data.top8, ...data.redemption].filter(p => p.characters.length === 0);
}

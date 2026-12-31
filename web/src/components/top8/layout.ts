import { Top8Character, Top8Player, Top8Response } from '../../types';
import { ordinal } from '../../utils/ordinal';
import { FACES, Face } from './faces';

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

/** An image's size, and where its picture is within it. */
export interface Shape extends Size {
  /** The share of its pixels that aren't see-through. */
  fill: number;
  /** The middle of those pixels, from 0 at the left and top to 1. */
  cx: number;
  cy: number;
}

type Stops = [at: number, color: string][];
export type Fill =
  | string
  | { from: [number, number]; to: [number, number]; stops: Stops }
  | { center: [number, number]; radius: number; stops: Stops };

export type Op =
  | ({ kind: 'rect'; fill?: Fill; stroke?: string; lineWidth?: number } & Rect)
  | { kind: 'lines'; lines: [number, number, number, number][]; color: string }
  | { kind: 'poly'; points: [number, number][]; fill?: Fill; stroke?: string; lineWidth?: number }
  | { kind: 'text'; text: string; x: number; y: number; font: string; color: string; align?: 'center'; spacing?: number }
  | ({ kind: 'image'; src: string; clip?: Rect; shadow: number; grade?: string } & Rect);

export interface Tools {
  palette: Palette;
  /** An image's shape, if it loaded. */
  shape: (src: string) => Shape | undefined;
  measure: (text: string, font: string, spacing?: number) => number;
  /** Where a text's ink starts and ends, from where it is drawn, looking only between two heights above its baseline. */
  ink: (text: string, font: string, from: number, to: number) => { left: number; right: number };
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

export const iconOf = (c: Top8Character) => `/characters/${c.id}.webp`;
export const renderOf = (c: Top8Character) => (c.id === RANDOM ? iconOf(c) : `/renders/${c.id}.webp`);

/** What an image is kept under once drawn in a colour's light. */
export const gradedKey = (src: string, grade: string) => `${src} ${grade}`;

/** Every image the graphic draws: a main is a render, the others stock icons. */
export function sources(data: Top8Response): string[] {
  const mains = [...data.top8, ...data.redemption].flatMap(p => p.characters.slice(0, 1).map(renderOf));
  const others = data.top8.flatMap(p => p.characters.slice(1).map(iconOf));
  return [LOGO, ...new Set([...mains, ...others])];
}

/** A secondary's size beside the main: by its share of the games, between 40% and 62%. */
export function secondaryScale(games: number, mainGames: number) {
  return Math.max(0.4, Math.min(0.62, Math.sqrt(games / mainGames) * 0.75));
}

/** The stock icons are 64 px: drawn much bigger, they blur. */
const ICON = 128;

/** Random's stock icon, the one main that isn't a render, blurs if drawn much bigger. */
const MAX_SCALE = 2.5;

/** The smallest a face is drawn, as a share of its box's height, and the most a render is enlarged to reach it. */
const FACE = { size: 0.17, closer: 1.6 };

/**
 * Where a render goes in a box so that every character reads as the same size: its
 * picture covers the same share of the box whatever the render's own outline, one
 * with a small face is enlarged, and what overflows is cut off, at the sides and at
 * the feet but never at the face, which also stays above `covered`, where a name starts.
 */
export function zoom(shape: Shape, box: Rect, floor: number, cover: number, face?: Face, covered = floor): Rect {
  const area = shape.w * shape.h * shape.fill;
  const even = Math.min(Math.sqrt((box.w * box.h * cover) / area), (box.h * 1.45) / shape.h, (box.w * 2.1) / shape.w, MAX_SCALE);
  const k = face ? Math.max(even, Math.min(even * FACE.closer, (FACE.size * box.h) / (face.size * shape.h))) : even;
  const w = shape.w * k, h = shape.h * k;
  const top = box.y + box.h * 0.06;
  const between = (value: number, low: number, high: number) => Math.max(low, Math.min(high, value));
  let x = box.x + (box.w - w) / 2;
  let y = Math.max(top, floor - h);
  if (w > box.w) x = between(box.x + box.w / 2 - (face ? (shape.cx + face.x) / 2 : shape.cx) * w, box.x + box.w - w, box.x);
  if (face) {
    const half = (face.size * h) / 2, margin = 8;
    // Half a face is narrower than it is tall.
    const reach = Math.min(half * 0.8, box.w / 2 - margin);
    x = between(x, box.x + margin + reach - face.x * w, box.x + box.w - margin - reach - face.x * w);
    // What is above the head (a raised sword, wings) goes before the head sinks towards the name.
    if (h > floor - top) y = Math.min(y, Math.max(floor - h, box.y + box.h * 0.3 - face.y * h));
    y = Math.max(Math.min(y, covered - margin - half - face.y * h), box.y + margin + half - face.y * h);
  }
  return { x, y, w, h };
}

/** Where a render goes in a row's box to show its whole width, cut off above and below its face. */
export function across(shape: Shape, box: Rect, face?: Face): Rect {
  const h = (shape.h * box.w) / shape.w;
  const y = h <= box.h ? box.y + box.h - h : Math.max(box.y + box.h - h, Math.min(box.y, box.y + box.h / 2 - (face?.y ?? 0.25) * h));
  return { x: box.x, y, w: box.w, h };
}

/** The tournament's day where it was held, like "October 5, 2026". */
export function dateText(startAt: string | undefined) {
  if (!startAt) return '';
  const [y, m, d] = startAt.slice(0, 10).split('-').map(Number);
  return new Date(Date.UTC(y, m - 1, d)).toLocaleDateString('en-US', { timeZone: 'UTC', month: 'long', day: 'numeric', year: 'numeric' });
}

const ELLIPSIS = '…';

interface Name { ops: Op[]; size: number; text: string }

/** A sponsor's size beside a tag's. */
const SPONSOR = 0.72;

/** A tag with its sponsor before it. Too long, the sponsor goes, then the tag shrinks, then it is cut short. */
function nameOps(p: Top8Player, box: Rect, size: number, min: number, colors: { tag: string; sponsor: string }, t: Tools): Name {
  const sponsorFont = font(700, Math.round(size * SPONSOR));
  const lead = p.sponsor ? t.measure(p.sponsor, sponsorFont) + size * 0.24 : 0;
  const width = (tag: string, s: number) => t.measure(tag, font(800, s));
  if (p.sponsor && lead + width(p.tag, size) <= box.w) {
    const y = box.y + box.h / 2 + size * 0.35;
    return {
      ops: [
        { kind: 'text', text: p.sponsor, x: box.x, y, font: sponsorFont, color: colors.sponsor },
        { kind: 'text', text: p.tag, x: box.x + lead, y, font: font(800, size), color: colors.tag },
      ],
      size, text: p.tag,
    };
  }
  let s = size;
  while (s > min && width(p.tag, s) > box.w) s -= 1;
  let tag = p.tag;
  while (tag.length > 1 && width(tag === p.tag ? tag : tag + ELLIPSIS, s) > box.w) tag = tag.slice(0, -1).trimEnd();
  const text = tag === p.tag ? tag : tag + ELLIPSIS;
  return { ops: [{ kind: 'text', text, x: box.x, y: box.y + box.h / 2 + s * 0.35, font: font(800, s), color: colors.tag }], size: s, text };
}

/** A placement as a slanted block rising from the foot of `box`, at its left: a big numeral with its ending small beside it. Returns its width. */
function badgeOps(placement: number, box: Rect, color: string, t: Tools): { ops: Op[]; w: number } {
  const numeral = String(placement), ending = ordinal(placement).slice(numeral.length).toUpperCase();
  const big = box.h * 0.72, small = big * 0.36;
  const x = box.x + 12, baseline = box.y + box.h * 0.79, lift = big * 0.4;
  // A numeral's own width leaves a different gap after each: 4 ends well short of its width up where the ending sits.
  const numeralInk = t.ink(numeral, font(900, big), lift, lift + small * 0.75);
  const endingInk = t.ink(ending, font(900, small), 0, small * 0.75);
  const endingX = x + numeralInk.right + big * 0.01 - endingInk.left;
  const slant = box.h * 0.2, w = endingX + endingInk.right - box.x + 6 + slant;
  const bottom = box.y + box.h;
  return {
    w,
    ops: [
      { kind: 'poly', points: [[box.x, box.y], [box.x + w, box.y], [box.x + w - slant, bottom], [box.x, bottom]], fill: color },
      { kind: 'text', text: numeral, x, y: baseline, font: font(900, big), color: t.palette.onAccent },
      { kind: 'text', text: ending, x: endingX, y: baseline - lift, font: font(900, small), color: t.palette.onAccent },
    ],
  };
}

/** How far a card's placement stands above its name's bar, as a share of the bar's height. */
const BADGE_RISE = 0.36;

/** A player's name on a dark bar along the foot of their card, with their placement rising out of it. */
function plateOps(p: Top8Player, bar: Rect, color: string, t: Tools): Op[] {
  const { palette: c } = t;
  const rise = bar.h * BADGE_RISE;
  const badge = badgeOps(p.placement, { x: bar.x, y: bar.y - rise, w: 0, h: bar.h + rise }, color, t);
  return [
    { kind: 'rect', ...bar, fill: alpha(c.bg, 0.8) },
    { kind: 'rect', x: bar.x, y: bar.y, w: bar.w, h: 3, fill: color },
    ...badge.ops,
    ...nameOps(p, { ...bar, x: bar.x + badge.w + 4, w: bar.w - badge.w - 14 }, Math.round(bar.h * 0.6), 20, { tag: c.text, sponsor: color }, t).ops,
  ];
}

/** A player's placement and name in a row of the sidebar. */
function rowOps(p: Top8Player, row: Rect, color: string, t: Tools): Op[] {
  const badge = badgeOps(p.placement, row, color, t);
  return [
    ...badge.ops,
    ...nameOps(p, { ...row, x: row.x + badge.w + 4, w: row.w - badge.w - 12 }, 36, 20, { tag: t.palette.text, sponsor: color }, t).ops,
  ];
}

/** A player's other characters, as stock icons down the card's top right, the more played the bigger. */
function secondaryOps(p: Top8Player, card: Rect, color: string, t: Tools): Op[] {
  const [main, ...others] = p.characters;
  const ops: Op[] = [];
  let y = card.y + 12;
  for (const c of others) {
    if (!t.shape(iconOf(c))) continue;
    const size = Math.round(ICON * secondaryScale(c.games, main.games));
    const x = card.x + card.w - 12 - size;
    ops.push(
      { kind: 'rect', x, y, w: size, h: size, fill: alpha(t.palette.bg, 0.72), stroke: alpha(color, 0.7), lineWidth: 2 },
      { kind: 'image', src: iconOf(c), x: x + 5, y: y + 5, w: size - 10, h: size - 10, shadow: 0 },
    );
    y += size + 8;
  }
  return ops;
}

/** A player's card: their main behind their placement and name, in the card's colour. */
function cardOps(p: Top8Player, card: Rect, barH: number, color: string, border: string, t: Tools): Op[] {
  const { palette: c } = t;
  const bar = { x: card.x, y: card.y + card.h - barH, w: card.w, h: barH };
  const main = p.characters[0];
  const shape = main && t.shape(renderOf(main));
  const ops: Op[] = [
    {
      kind: 'rect', ...card,
      fill: { from: [0, card.y], to: [0, card.y + card.h], stops: [[0, alpha(color, 0.22)], [0.6, alpha(c.bgTertiary, 0.55)], [1, alpha(c.bg, 0.2)]] },
    },
    {
      kind: 'rect', ...card,
      fill: { center: [card.x + card.w / 2, card.y + card.h * 0.42], radius: card.w * 0.75, stops: [[0, alpha(color, 0.26)], [1, alpha(color, 0)]] },
    },
    { kind: 'text', text: String(p.placement), x: card.x + 10, y: card.y + card.h * 0.4, font: font(900, card.h * 0.5), color: alpha(c.text, 0.08) },
  ];
  if (shape) {
    // The name lies over the render's legs.
    ops.push({ kind: 'image', src: renderOf(main), ...zoom(shape, card, card.y + card.h, 0.4, FACES[main.id], bar.y), clip: card, shadow: 18, grade: color });
  }
  const shade = card.h * 0.36;
  ops.push(
    {
      kind: 'rect', x: card.x, y: bar.y - shade, w: card.w, h: shade,
      fill: { from: [0, bar.y - shade], to: [0, bar.y], stops: [[0, alpha(c.bg, 0)], [1, alpha(c.bg, 0.8)]] },
    },
    ...secondaryOps(p, card, color, t),
    ...plateOps(p, bar, color, t),
    { kind: 'rect', ...card, stroke: border, lineWidth: 2 },
  );
  return ops;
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

/** Where the tournament is found, as players type it. */
export const LINK = 'start.gg/octagon';

/** The sidebar's sizes: smaller when redemption's results share it. */
const HEAD = {
  roomy: { logo: 368, title: 54, date: 30, entrants: 84, label: 38 },
  compact: { logo: 262, title: 50, date: 26, entrants: 60, label: 30 },
};

/** The logo, "TOP 8", the tournament, its day and its entrants, from `top` down, and where they end. */
function headOps(data: Top8Response, top: number, m: typeof HEAD.roomy, t: Tools): { ops: Op[]; bottom: number } {
  const { palette: c } = t;
  const inner = SIDE - 2 * PAD;
  const ops: Op[] = [{ kind: 'image', src: LOGO, x: (SIDE - m.logo) / 2, y: top, w: m.logo, h: m.logo, shadow: 20 }];
  // The logo's picture stops short of its bottom edge.
  let y = top + m.logo * 0.93;
  // A line of capitals starting at y: its baseline, with y moved below it.
  const line = (size: number, gap: number) => {
    const baseline = y + size * 0.7;
    y = baseline + gap;
    return baseline;
  };

  // "The Octagon #104": the number stands out.
  const [, before, number] = /^(.*?)\s*(#\d+)\s*$/.exec(data.name) ?? [undefined, data.name, ''];
  const title = before.toUpperCase();
  let size = m.title;
  const titleWidth = (s: number) => t.measure(title, font(800, s)) + (number ? t.measure(` ${number}`, font(800, s)) : 0);
  while (size > 24 && titleWidth(size) > inner) size -= 1;

  const heading = line(size, size * 0.3);
  ops.push(
    { kind: 'text', text: 'TOP', x: PAD + 2, y: heading, font: font(900, size), color: c.text },
    { kind: 'text', text: '8', x: PAD + 2 + t.measure('TOP ', font(900, size)), y: heading, font: font(900, size), color: c.accent },
  );
  const named = line(size, m.title * 0.34);
  ops.push({ kind: 'text', text: title, x: PAD + 2, y: named, font: font(800, size), color: c.text });
  if (number) ops.push({ kind: 'text', text: number, x: PAD + 2 + t.measure(`${title} `, font(800, size)), y: named, font: font(800, size), color: c.accent });

  ops.push({ kind: 'text', text: dateText(data.startAt).toUpperCase(), x: PAD, y: line(m.date, m.date * 0.4), font: font(600, m.date), color: c.textSecondary, spacing: 4 });
  ops.push({ kind: 'text', text: LINK.toUpperCase(), x: PAD, y: line(m.date, m.date * 0.7), font: font(600, m.date), color: mix(c.textSecondary, c.accent, 0.6), spacing: 4 });

  const rule = alpha(c.text, 0.12);
  const entrants = String(data.entrants);
  ops.push({ kind: 'rect', x: PAD, y, w: inner, h: 2, fill: rule });
  y += m.entrants * 0.26;
  const count = line(m.entrants, m.entrants * 0.26);
  ops.push(
    { kind: 'text', text: entrants, x: PAD, y: count, font: font(900, m.entrants), color: c.text },
    { kind: 'text', text: 'ENTRANTS', x: PAD + t.measure(entrants, font(900, m.entrants)) + 14, y: count, font: font(800, m.label), color: c.accent, spacing: 2 },
    { kind: 'rect', x: PAD, y, w: inner, h: 2, fill: rule },
  );
  return { ops, bottom: y + 2 };
}

const REDEMPTION = { heading: 50, height: 542, row: 78, icon: 100, gap: 10 };

/** Redemption's results at the sidebar's foot: its winner in a card, which takes the room of any row missing below it. Returns where they start. */
function redemptionOps(players: Top8Player[], t: Tools): { ops: Op[]; top: number } {
  const { palette: c } = t;
  const inner = SIDE - 2 * PAD;
  const [winner, ...rest] = players;
  const R = REDEMPTION;
  const top = HEIGHT - PAD + 2 - R.height;
  const winnerHeight = R.height - R.heading - rest.length * (R.row + R.gap);
  const heading = t.measure('REDEMPTION', font(900, 38), 1);
  const card = { x: PAD, y: top + R.heading, w: inner, h: winnerHeight };
  const ops: Op[] = [
    { kind: 'text', text: 'REDEMPTION', x: PAD, y: top + 32, font: font(900, 38), color: c.redemption, spacing: 1 },
    { kind: 'rect', x: PAD + heading + 14, y: top + 18, w: inner - heading - 14, h: 3, fill: alpha(c.redemption, 0.5) },
    ...cardOps({ ...winner, characters: winner.characters.slice(0, 1) }, card, 64, c.redemption, alpha(c.redemption, 0.6), t),
  ];
  rest.forEach((p, i) => {
    const y = card.y + card.h + R.gap + i * (R.row + R.gap);
    const main = p.characters[0];
    const shape = main && t.shape(renderOf(main));
    const icon = { x: PAD + inner - R.icon, y, w: R.icon, h: R.row };
    ops.push(
      { kind: 'rect', x: PAD, y, w: inner, h: R.row, fill: { from: [0, y], to: [0, y + R.row], stops: [[0, mix(c.bgTertiary, c.redemption, 0.22)], [1, mix(c.bg, c.redemption, 0.06)]] } },
    );
    if (shape) ops.push({ kind: 'image', src: renderOf(main), ...across(shape, icon, FACES[main.id]), clip: icon, shadow: 0, grade: c.redemption });
    ops.push(...rowOps(p, { x: PAD, y, w: inner - R.icon, h: R.row }, c.redemption, t));
  });
  return { ops, top };
}

function sidebarOps(data: Top8Response, t: Tools): Op[] {
  const { palette: c } = t;
  const panel: Op[] = [
    { kind: 'rect', x: 0, y: 0, w: SIDE, h: HEIGHT, fill: { from: [0, 0], to: [0, HEIGHT], stops: [[0, mix(c.bg, c.accent, 0.22)], [0.6, mix(c.bg, c.accent, 0.05)], [1, c.bg]] } },
    { kind: 'rect', x: SIDE - 4, y: 0, w: 4, h: HEIGHT, fill: c.accent },
  ];
  // Without redemption the rest takes the sidebar, bigger and in its middle.
  if (data.redemption.length === 0) {
    const height = headOps(data, 0, HEAD.roomy, t).bottom;
    return [...panel, ...headOps(data, (HEIGHT - height) / 2 - 10, HEAD.roomy, t).ops];
  }
  const redemption = redemptionOps(data.redemption, t);
  const height = headOps(data, 0, HEAD.compact, t).bottom;
  return [...panel, ...headOps(data, Math.max(6, (redemption.top - height) / 2), HEAD.compact, t).ops, ...redemption.ops];
}

const GRID = { x: SIDE + 44, columns: 4, gap: 20, top: 500, between: 44, bottom: 410 };

/** Where the top 8's cards go: four across, the best four in the taller row, the two rows in the picture's middle. */
export function cards(count: number): Rect[] {
  const w = (WIDTH - GRID.x - 44 - (GRID.columns - 1) * GRID.gap) / GRID.columns;
  const y = (HEIGHT - GRID.top - GRID.between - GRID.bottom) / 2;
  return Array.from({ length: Math.min(count, 8) }, (_, i) => {
    const second = i >= GRID.columns;
    return { x: GRID.x + (i % GRID.columns) * (w + GRID.gap), y: second ? y + GRID.top + GRID.between : y, w, h: second ? GRID.bottom : GRID.top };
  });
}

/** Everything the graphic draws, back to front. */
export function layout(data: Top8Response, t: Tools): Op[] {
  const { palette: c } = t;
  const boxes = cards(data.top8.length);
  return [
    ...backgroundOps(t),
    ...boxes.flatMap((box, i) => {
      const first = data.top8[i].placement === 1;
      return cardOps(data.top8[i], box, i < GRID.columns ? 70 : 60, first ? c.gold : c.accent, first ? c.gold : alpha(c.accent, 0.3), t);
    }),
    ...sidebarOps(data, t),
  ];
}

/** The players whose characters nobody reported, whom the graphic can't show. */
export function withoutCharacters(data: Top8Response): Top8Player[] {
  return [...data.top8, ...data.redemption].filter(p => p.characters.length === 0);
}

import { Top8Character, Top8Player, Top8Response } from '../../types';
import { ordinal } from '../../utils/ordinal';
import { Face, faceOf } from './faces';

export const WIDTH = 1920;
export const HEIGHT = 1080;

/** start.gg's ID for Random, which has no render. */
const RANDOM = 1746;

/** The Miis' costumes are made by each player, and Random is no one: they have one each. */
const ONE_COSTUME = new Set([1311, 1414, 1415, RANDOM]);

/** How many costumes a character has to choose from. */
export const costumes = (id: number) => (ONE_COSTUME.has(id) ? 1 : 8);

export const LOGO = '/octagon-logo.png';

/** The app's colours, as hex codes: the canvas can't read CSS variables. */
export interface Palette {
  bg: string;
  bgTertiary: string;
  text: string;
  textSecondary: string;
  accent: string;
  onAccent: string;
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
  | ({ kind: 'image'; src: string; clip?: Rect; shadow: number; grade?: string } & Rect)
  | ({ kind: 'hit' } & Hit);

/** Where a player's character is drawn, for the TO to click and choose its costume. Nothing is drawn for it. */
export interface Hit extends Rect {
  player: string;
  character: number;
  costume: number;
}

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

type Weight = 600 | 700 | 800 | 900;
type Type = (weight: Weight, size: number) => string;

/** The sidebar's type. */
export const upright: Type = (weight, size) => `${weight} ${size}px "Barlow Condensed", sans-serif`;

/** The cards' type. */
export const font: Type = (weight, size) => `italic ${upright(weight, size)}`;

/** The faces the graphic is drawn in, to load before drawing. */
export const FONTS = [font(900, 100), font(800, 100), font(700, 100), upright(900, 100), upright(800, 100), upright(700, 100), upright(600, 100)];

export const iconOf = (c: Pick<Top8Character, 'id' | 'costume'>) => (c.id === RANDOM ? `/characters/${c.id}.webp` : `/characters/${c.id}/${c.costume}.webp`);
export const renderOf = (c: Top8Character) => (c.id === RANDOM ? iconOf(c) : `/renders/${c.id}/${c.costume}.webp`);

/** What an image is kept under once drawn in a colour's light. */
export const gradedKey = (src: string, grade: string) => `${src} ${grade}`;

/** Every image the graphic draws: a top 8 main is a render, the others stock icons. */
export function sources(data: Top8Response): string[] {
  const mains = data.top8.flatMap(p => p.characters.slice(0, 1).map(renderOf));
  const others = [...data.top8.flatMap(p => p.characters.slice(1)), ...data.redemption.flatMap(p => p.characters.slice(0, 1))].map(iconOf);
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

/** The least of its box's height a render stands, and the most of its width it may then take. */
const STAND = { height: 0.8, width: 1.35 };

/** The smallest a face is drawn, as a share of its box's height, and the most a render is enlarged to reach it. */
const FACE = { size: 0.17, closer: 2.4 };

/**
 * Where a render goes in a box so that every character reads as the same size: its
 * picture covers the same share of the box whatever the render's own outline, a
 * short one or one with a small face is enlarged, and what overflows is cut off, at the sides and at
 * the feet but never at the face, which also stays above `covered`, where a name starts.
 */
export function zoom(shape: Shape, box: Rect, floor: number, cover: number, face?: Face, covered = floor): Rect {
  const area = shape.w * shape.h * shape.fill;
  const filling = Math.min(Math.sqrt((box.w * box.h * cover) / area), (box.h * 1.45) / shape.h, (box.w * 2.1) / shape.w);
  // A broad, solid character would stand short by its area alone: it stands at least this tall, its sides cut.
  const standing = Math.min((box.h * STAND.height) / shape.h, (box.w * STAND.width) / shape.w);
  const even = Math.min(Math.max(filling, standing), MAX_SCALE);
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
    const reach = Math.min(face.span ? (face.span * w) / 2 : half * 0.8, box.w / 2 - margin);
    x = between(x, box.x + margin + reach - face.x * w, box.x + box.w - margin - reach - face.x * w);
    // What is above the head (a raised sword, wings) goes before the head sinks towards the name.
    if (h > floor - top) y = Math.min(y, Math.max(floor - h, box.y + box.h * 0.3 - face.y * h));
    y = Math.max(Math.min(y, covered - margin - half - face.y * h), box.y + margin + half - face.y * h);
  }
  return { x, y, w, h };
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
function nameOps(p: Top8Player, box: Rect, size: number, min: number, colors: { tag: string; sponsor: string }, t: Tools, type = font): Name {
  const sponsorFont = type(700, Math.round(size * SPONSOR));
  const lead = p.sponsor ? t.measure(p.sponsor, sponsorFont) + size * 0.24 : 0;
  const width = (tag: string, s: number) => t.measure(tag, type(800, s));
  if (p.sponsor && lead + width(p.tag, size) <= box.w) {
    const y = box.y + box.h / 2 + size * 0.35;
    return {
      ops: [
        { kind: 'text', text: p.sponsor, x: box.x, y, font: sponsorFont, color: colors.sponsor },
        { kind: 'text', text: p.tag, x: box.x + lead, y, font: type(800, size), color: colors.tag },
      ],
      size, text: p.tag,
    };
  }
  let s = size;
  while (s > min && width(p.tag, s) > box.w) s -= 1;
  let tag = p.tag;
  while (tag.length > 1 && width(tag === p.tag ? tag : tag + ELLIPSIS, s) > box.w) tag = tag.slice(0, -1).trimEnd();
  const text = tag === p.tag ? tag : tag + ELLIPSIS;
  return { ops: [{ kind: 'text', text, x: box.x, y: box.y + box.h / 2 + s * 0.35, font: type(800, s), color: colors.tag }], size: s, text };
}

/** A placement as a block rising from the foot of `box`, at its left, slanted with the cards' type and as wide as the placement unless given a width: a big numeral with its ending small beside it. Returns its width. */
function badgeOps(placement: number, box: Rect, color: string, t: Tools, type = font, width?: number): { ops: Op[]; w: number } {
  const numeral = String(placement), ending = ordinal(placement).slice(numeral.length).toUpperCase();
  const big = box.h * 0.72, small = big * 0.36;
  const baseline = box.y + box.h * 0.79, lift = big * 0.4;
  // A numeral's own width leaves a different gap after each: 4 ends well short of its width up where the ending sits.
  const numeralInk = t.ink(numeral, type(900, big), lift, lift + small * 0.75);
  const endingInk = t.ink(ending, type(900, small), 0, small * 0.75);
  const gap = big * (type === font ? 0.01 : 0.04);
  const inked = numeralInk.right + gap - endingInk.left + endingInk.right;
  const slant = type === font ? box.h * 0.2 : 0, w = width ?? 12 + inked + 6 + slant;
  // In a block of a set width, the placement is in its middle.
  const x = box.x + (width ? (width - inked) / 2 : 12);
  const endingX = x + numeralInk.right + gap - endingInk.left;
  const bottom = box.y + box.h;
  return {
    w,
    ops: [
      { kind: 'poly', points: [[box.x, box.y], [box.x + w, box.y], [box.x + w - slant, bottom], [box.x, bottom]], fill: color },
      { kind: 'text', text: numeral, x, y: baseline, font: type(900, big), color: t.palette.onAccent },
      { kind: 'text', text: ending, x: endingX, y: baseline - lift, font: type(900, small), color: t.palette.onAccent },
    ],
  };
}

/** How far a card's placement stands above its name's bar, as a share of the bar's height. */
const BADGE_RISE = 0.36;

/** A player's name on a dark bar along the foot of their card, with their placement rising out of it. */
function plateOps(p: Top8Player, bar: Rect, t: Tools): Op[] {
  const { palette: c } = t;
  const color = c.accent;
  const rise = bar.h * BADGE_RISE;
  const badge = badgeOps(p.placement, { x: bar.x, y: bar.y - rise, w: 0, h: bar.h + rise }, color, t);
  return [
    { kind: 'rect', ...bar, fill: alpha(c.bg, 0.8) },
    { kind: 'rect', x: bar.x, y: bar.y, w: bar.w, h: 3, fill: color },
    ...badge.ops,
    ...nameOps(p, { ...bar, x: bar.x + badge.w + 4, w: bar.w - badge.w - 14 }, Math.round(bar.h * 0.6), 20, { tag: c.text, sponsor: color }, t).ops,
  ];
}

/** Where a character is drawn, to choose its costume, if it has more than one. */
function hitOps(p: Top8Player, c: Top8Character, area: Rect): Op[] {
  return costumes(c.id) > 1 ? [{ kind: 'hit', player: p.id, character: c.id, costume: c.costume, ...area }] : [];
}

/** A player's other characters, as stock icons down the card's top right, the more played the bigger. */
function secondaryOps(p: Top8Player, card: Rect, t: Tools): Op[] {
  const [main, ...others] = p.characters;
  const ops: Op[] = [];
  let y = card.y + 12;
  for (const c of others) {
    if (!t.shape(iconOf(c))) continue;
    const size = Math.round(ICON * secondaryScale(c.games, main.games));
    const x = card.x + card.w - 12 - size;
    ops.push(
      { kind: 'rect', x, y, w: size, h: size, fill: alpha(t.palette.bg, 0.72), stroke: alpha(t.palette.accent, 0.7), lineWidth: 2 },
      { kind: 'image', src: iconOf(c), x: x + 5, y: y + 5, w: size - 10, h: size - 10, shadow: 0 },
      ...hitOps(p, c, { x, y, w: size, h: size }),
    );
    y += size + 8;
  }
  return ops;
}

/** A player's card: their main behind their placement and name. */
function cardOps(p: Top8Player, card: Rect, barH: number, t: Tools): Op[] {
  const { palette: c } = t;
  const color = c.accent;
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
    ops.push({ kind: 'image', src: renderOf(main), ...zoom(shape, card, card.y + card.h, 0.4, faceOf(main.id, main.costume), bar.y), clip: card, shadow: 30, grade: color });
  }
  // The card is the main's: the secondaries' own, after it, are over it.
  if (shape) ops.push(...hitOps(p, main, card));
  const shade = card.h * 0.36;
  ops.push(
    {
      kind: 'rect', x: card.x, y: bar.y - shade, w: card.w, h: shade,
      fill: { from: [0, bar.y - shade], to: [0, bar.y], stops: [[0, alpha(c.bg, 0)], [1, alpha(c.bg, 0.8)]] },
    },
    ...secondaryOps(p, card, t),
    ...plateOps(p, bar, t),
    { kind: 'rect', ...card, stroke: alpha(color, 0.3), lineWidth: 2 },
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

/** Where the tournament is held. */
export const PLACE = 'Octopus Bar, Seattle';

/** The sidebar's sizes: smaller when redemption's results share it. */
const HEAD = {
  roomy: { logo: 400, title: 60, line: 40, entrants: 84, label: 38 },
  compact: { logo: 372, title: 60, line: 38, entrants: 62, label: 31 },
};

const linkColor = (c: Palette) => mix(c.textSecondary, c.accent, 0.6);

/**
 * The logo, the tournament, its day, its place and its entrants, from `top` down, and where they end.
 * With a `floor`, the entrants are in the middle of the room between the link and it.
 */
function headOps(data: Top8Response, top: number, m: typeof HEAD.roomy, t: Tools, floor?: number): { ops: Op[]; bottom: number } {
  const { palette: c } = t;
  const inner = SIDE - 2 * PAD;
  const ops: Op[] = [{ kind: 'image', src: LOGO, x: (SIDE - m.logo) / 2, y: top, w: m.logo, h: m.logo, shadow: 20 }];
  // The logo's picture stops short of its bottom edge.
  let y = top + m.logo * 0.95;
  // A line of capitals starting at y: its baseline, with y moved below it.
  const line = (size: number, gap: number) => {
    const baseline = y + size * 0.7;
    y = baseline + gap;
    return baseline;
  };

  // "The Octagon #104": the number stands out, without its sign.
  const [, before, number] = /^(.*?)\s*#(\d+)\s*$/.exec(data.name) ?? [undefined, data.name, ''];
  const title = before.toUpperCase();
  let size = m.title;
  const titleWidth = (s: number) => t.measure(number ? `${title} ${number}` : title, upright(800, s));
  while (size > 24 && titleWidth(size) > inner) size -= 1;
  const named = line(size, size * 0.4);
  ops.push({ kind: 'text', text: title, x: PAD, y: named, font: upright(800, size), color: c.text });
  if (number) ops.push({ kind: 'text', text: number, x: PAD + t.measure(`${title} `, upright(800, size)), y: named, font: upright(800, size), color: c.accent });

  const lines: [string, string][] = [[dateText(data.startAt), c.textSecondary], [PLACE, c.textSecondary], [LINK, linkColor(c)]];
  let linked = y;
  lines.forEach(([text, color], i) => {
    // The link stands a little apart from the day and the place.
    linked = line(m.line, m.line * [0.42, 0.72, 0.75][i]);
    ops.push({ kind: 'text', text: text.toUpperCase(), x: PAD, y: linked, font: upright(600, m.line), color, spacing: 2 });
  });

  const rule = alpha(c.text, 0.12);
  const entrants = String(data.entrants);
  if (floor !== undefined) y = Math.max(y, linked + (floor - linked - (4 + m.entrants * 1.22)) / 2);
  ops.push({ kind: 'rect', x: PAD, y, w: inner, h: 2, fill: rule });
  y += m.entrants * 0.26;
  const count = line(m.entrants, m.entrants * 0.26);
  ops.push(
    { kind: 'text', text: entrants, x: PAD, y: count, font: upright(900, m.entrants), color: c.text },
    { kind: 'text', text: 'ENTRANTS', x: PAD + t.measure(entrants, upright(900, m.entrants)) + 14, y: count, font: upright(800, m.label), color: c.accent, spacing: 2 },
    { kind: 'rect', x: PAD, y, w: inner, h: 2, fill: rule },
  );
  return { ops, bottom: y + 2 };
}

/** The stock icons are 64 px: this is as big as they stay sharp beside the names. */
const REDEMPTION = { heading: 50, row: 84, icon: 72, badge: 84, gap: 10 };

/** Where redemption's heading starts, above this many rows. */
const redemptionTop = (rows: number) => HEIGHT - PAD + 2 - REDEMPTION.heading - rows * (REDEMPTION.row + REDEMPTION.gap) + REDEMPTION.gap;

/** Redemption's top three as rows at the sidebar's foot, each with its main's stock icon. */
function redemptionOps(players: Top8Player[], t: Tools): Op[] {
  const { palette: c } = t;
  const inner = SIDE - 2 * PAD;
  const R = REDEMPTION;
  const top = redemptionTop(players.length);
  const heading = t.measure('REDEMPTION', upright(900, 36), 1);
  const ops: Op[] = [
    { kind: 'text', text: 'REDEMPTION', x: PAD, y: top + 30, font: upright(900, 36), color: c.redemption, spacing: 1 },
    { kind: 'rect', x: PAD + heading + 14, y: top + 17, w: inner - heading - 14, h: 3, fill: alpha(c.redemption, 0.5) },
  ];
  players.forEach((p, i) => {
    const y = top + R.heading + i * (R.row + R.gap);
    const row = { x: PAD, y, w: inner, h: R.row };
    const main = p.characters[0];
    const inset = (R.row - R.icon) / 2;
    const badge = badgeOps(p.placement, row, c.redemption, t, upright, R.badge);
    ops.push(
      { kind: 'rect', ...row, fill: { from: [0, y], to: [0, y + R.row], stops: [[0, mix(c.bgTertiary, c.redemption, 0.22)], [1, mix(c.bg, c.redemption, 0.06)]] } },
      ...badge.ops,
      ...nameOps(p, { ...row, x: row.x + badge.w + 12, w: inner - badge.w - 12 - R.icon - 2 * inset }, 36, 20, { tag: c.text, sponsor: c.redemption }, t, upright).ops,
    );
    if (main && t.shape(iconOf(main))) {
      const icon = { x: PAD + inner - R.icon - inset, y: y + inset, w: R.icon, h: R.icon };
      ops.push({ kind: 'image', src: iconOf(main), ...icon, shadow: 0 }, ...hitOps(p, main, icon));
    }
  });
  return ops;
}

function sidebarOps(data: Top8Response, t: Tools): Op[] {
  const { palette: c } = t;
  const panel: Op[] = [
    { kind: 'rect', x: 0, y: 0, w: SIDE, h: HEIGHT, fill: { from: [0, 0], to: [0, HEIGHT], stops: [[0, mix(c.bg, c.accent, 0.22)], [0.6, mix(c.bg, c.accent, 0.05)], [1, c.bg]] } },
    { kind: 'rect', x: SIDE - 4, y: 0, w: 4, h: HEIGHT, fill: c.accent },
  ];
  // Without redemption the rest takes the sidebar, bigger and above its middle.
  if (data.redemption.length === 0) {
    const height = headOps(data, 0, HEAD.roomy, t).bottom;
    return [...panel, ...headOps(data, (HEIGHT - height) * 0.3, HEAD.roomy, t).ops];
  }
  // The logo's picture starts a little below its top edge.
  // Redemption's heading has its capitals a little below where it starts.
  return [...panel, ...headOps(data, -10, HEAD.compact, t, redemptionTop(data.redemption.length) + 5).ops, ...redemptionOps(data.redemption, t)];
}

/** The margin under the cards holds the link. */
const GRID = { x: SIDE + 44, y: 56, columns: 4, gap: 20, top: 480, between: 44, bottom: 392 };

/** Where the top 8's cards go: four across, the best four in the taller row. */
export function cards(count: number): Rect[] {
  const w = (WIDTH - GRID.x - 44 - (GRID.columns - 1) * GRID.gap) / GRID.columns;
  return Array.from({ length: Math.min(count, 8) }, (_, i) => {
    const second = i >= GRID.columns;
    return { x: GRID.x + (i % GRID.columns) * (w + GRID.gap), y: second ? GRID.y + GRID.top + GRID.between : GRID.y, w, h: second ? GRID.bottom : GRID.top };
  });
}

/** Everything the graphic draws, back to front. */
export function layout(data: Top8Response, t: Tools): Op[] {
  const { palette: c } = t;
  const link = { text: LINK.toUpperCase(), font: upright(600, 38), spacing: 3 };
  return [
    ...backgroundOps(t),
    ...cards(data.top8.length).flatMap((box, i) => cardOps(data.top8[i], box, i < GRID.columns ? 70 : 60, t)),
    { kind: 'text', ...link, x: WIDTH - 44 - t.measure(link.text, link.font, link.spacing), y: HEIGHT - 30, color: linkColor(c) },
    ...sidebarOps(data, t),
  ];
}

/** Where the TO can choose a costume, back to front. */
export function hits(ops: Op[]): Hit[] {
  return ops.flatMap(op => (op.kind === 'hit' ? [{ player: op.player, character: op.character, costume: op.costume, x: op.x, y: op.y, w: op.w, h: op.h }] : []));
}

/** The graphic with a player's costume for a character changed, wherever it is drawn. */
export function withCostume(data: Top8Response, player: string, character: number, costume: number): Top8Response {
  const change = (p: Top8Player) => (p.id !== player ? p : { ...p, characters: p.characters.map(c => (c.id === character ? { ...c, costume } : c)) });
  return { ...data, top8: data.top8.map(change), redemption: data.redemption.map(change) };
}

/** The players whose characters nobody reported, whom the graphic can't show. */
export function withoutCharacters(data: Top8Response): Top8Player[] {
  return [...data.top8, ...data.redemption].filter(p => p.characters.length === 0);
}

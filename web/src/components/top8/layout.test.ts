import { Top8Player, Top8Response } from '../../types';
import { HEIGHT, Op, across, Palette, Shape, Tools, WIDTH, alpha, cards, dateText, gradedKey, layout, mix, secondaryScale, sources, withoutCharacters, zoom } from './layout';
import { readdirSync } from 'node:fs';
import { FACES } from './faces';

const palette: Palette = {
  bg: '#000000', bgTertiary: '#222222', text: '#ffffff', textSecondary: '#aaaaaa',
  accent: '#a78bfa', onAccent: '#111111', gold: '#fbbf24', redemption: '#7dd3fc',
};

/** Every character is 0.36 of its font size wide, about Barlow Condensed's. */
const measure = (text: string, font: string) => text.length * Number(/(\d+(\.\d+)?)px/.exec(font)![1]) * 0.36;
/** Ink as wide as the text's own width, unless a test says otherwise. */
const ink: Tools['ink'] = (text, font) => ({ left: 0, right: measure(text, font) });
const tools = (shapes: Record<string, Shape> = {}, more: Partial<Tools> = {}): Tools => ({ palette, measure, ink, shape: src => shapes[src], ...more });
/** An image whose picture fills `fill` of it, around its middle unless said. */
const shape = (w: number, h: number, fill = 0.5, cx = 0.5): Shape => ({ w, h, fill, cx, cy: 0.5 });

const player = (placement: number, tag: string, characters: [number, number][] = [[1302, 5]], sponsor?: string): Top8Player => ({
  id: tag, placement, tag, sponsor, characters: characters.map(([id, games]) => ({ id, games })),
});

const data = (more: Partial<Top8Response> = {}): Top8Response => ({
  name: 'The Octagon #104', slug: 'octagon-104', startAt: '2026-12-29T18:30:00-08:00', entrants: 47, finished: true,
  top8: [1, 2, 3, 4, 5, 5, 7, 7].map((place, i) => player(place, `P${i + 1}`)),
  redemption: [],
  ...more,
});

type Kind<K extends Op['kind']> = Extract<Op, { kind: K }>;
const texts = (ops: Op[]) => ops.filter((op): op is Kind<'text'> => op.kind === 'text');
const images = (ops: Op[]) => ops.filter((op): op is Kind<'image'> => op.kind === 'image');
const text = (ops: Op[], value: string) => texts(ops).find(op => op.text === value);
const fontSize = (op: Kind<'text'>) => Number(/(\d+(\.\d+)?)px/.exec(op.font)![1]);

test('the cards are four across in two rows apart, in the picture’s middle, the top row taller', () => {
  const boxes = cards(8);
  expect(boxes).toHaveLength(8);
  expect(boxes.slice(0, 4).map(b => b.y)).toEqual([63, 63, 63, 63]);
  expect(new Set(boxes.slice(4).map(b => b.y)).size).toBe(1);
  expect([boxes[0].h, boxes[4].h]).toEqual([500, 410]);
  expect(boxes[4].y - (boxes[0].y + boxes[0].h)).toBe(44);
  expect(HEIGHT - (boxes[4].y + boxes[4].h)).toBe(boxes[0].y);
  expect(boxes[0].h).toBeGreaterThan(boxes[4].h);
  expect(boxes[4].x).toBe(boxes[0].x);
  for (const b of boxes) {
    expect(b.x).toBeGreaterThanOrEqual(440);
    expect(b.x + b.w).toBeLessThanOrEqual(WIDTH - 44);
    expect(b.y + b.h).toBeLessThanOrEqual(HEIGHT - 44);
  }
  expect(cards(3)).toHaveLength(3);
  expect(cards(11)).toHaveLength(8);
});

test('tied places share an ordinal, and the winner is gold', () => {
  const ops = layout(data(), tools());
  const all = texts(ops);
  const ordinals = all.filter(op => /^(ST|ND|RD|TH)$/.test(op.text)).map(op => all[all.indexOf(op) - 1].text + op.text);
  expect(ordinals).toEqual(['1ST', '2ND', '3RD', '4TH', '5TH', '5TH', '7TH', '7TH']);
  const boxes = cards(8);
  const border = (i: number) => ops.find(op => op.kind === 'rect' && op.stroke && op.x === boxes[i].x && op.y === boxes[i].y) as Kind<'rect'>;
  expect(border(0).stroke).toBe(palette.gold);
  expect(border(1).stroke).toBe(alpha(palette.accent, 0.3));
});

test('the sidebar names the tournament, its day and its entrants, and no longer the event', () => {
  const ops = layout(data(), tools());
  expect(text(ops, 'THE OCTAGON')?.color).toBe(palette.text);
  expect(text(ops, '#104')?.color).toBe(palette.accent);
  expect(text(ops, 'DECEMBER 29, 2026')).toBeTruthy();
  expect(text(ops, '47')).toBeTruthy();
  expect(text(ops, 'ENTRANTS')).toBeTruthy();
  expect(text(ops, 'ULTIMATE SINGLES')).toBeUndefined();
  expect(text(ops, 'REDEMPTION')).toBeUndefined();
});

test('“TOP 8” is as big as the tournament’s name, shrunk with it', () => {
  for (const d of [data(), data({ redemption: [player(1, 'Mossy')] }), data({ name: 'Emerald City Regional' })]) {
    const ops = layout(d, tools());
    const title = texts(ops).find(op => op.text === 'THE OCTAGON' || op.text === 'EMERALD CITY REGIONAL')!;
    expect(fontSize(text(ops, 'TOP')!)).toBe(fontSize(title));
    expect(fontSize(text(ops, '8')!)).toBe(fontSize(title));
  }
});

test('without redemption the sidebar’s items are bigger and sit in its middle; with it they are smaller, above it', () => {
  const sidebar = (d: Top8Response) => {
    const ops = layout(d, tools());
    const logo = images(ops).find(op => op.src === '/octagon-logo.png')!;
    const rules = ops.filter((op): op is Kind<'rect'> => op.kind === 'rect' && op.h === 2 && op.x === 36);
    return { ops, logo, top8: fontSize(text(ops, 'TOP')!), bottom: Math.max(...rules.map(op => op.y + op.h)) };
  };
  const alone = sidebar(data());
  expect(alone.top8).toBe(54);
  expect(alone.logo.w).toBe(368);
  expect(text(alone.ops, 'START.GG/OCTAGON')).toBeTruthy();
  // As much room above the logo's picture as below the last rule.
  expect(alone.logo.y + 10).toBeCloseTo(HEIGHT - alone.bottom - 10, 5);

  const shared = sidebar(data({ redemption: [player(1, 'Mossy'), player(2, 'Pete'), player(3, 'Troll')] }));
  expect(shared.top8).toBeLessThan(alone.top8);
  expect(shared.logo.w).toBeLessThan(alone.logo.w);
  expect(shared.logo.y).toBeGreaterThanOrEqual(6);
  expect(text(shared.ops, 'START.GG/OCTAGON')).toBeTruthy();
  const heading = text(shared.ops, 'REDEMPTION')!;
  expect(shared.bottom).toBeLessThan(heading.y - 38);
});

test('a tournament named without a number is shown whole, shrunk to the sidebar', () => {
  const ops = layout(data({ name: 'Emerald City Regional' }), tools());
  const title = text(ops, 'EMERALD CITY REGIONAL')!;
  expect(fontSize(title)).toBeLessThan(50);
  expect(measure(title.text, title.font)).toBeLessThanOrEqual(368);
});

test('the day is the tournament’s own, whatever the time zone here', () => {
  expect(dateText('2026-10-05T23:30:00-07:00')).toBe('October 5, 2026');
  expect(dateText('2026-01-01T00:15:00+09:00')).toBe('January 1, 2026');
  expect(dateText(undefined)).toBe('');
});

/** How wide a placement's block is in a box this tall, with the test's measure. */
const badgeWidth = (h: number) => 12 + 0.36 * h * 0.72 + h * 0.72 * 0.01 + 2 * 0.36 * h * 0.72 * 0.36 + 6 + h * 0.2;

test('a sponsor is smaller than its tag, on its line; a long tag shrinks to fit, and is cut short only at the smallest size', () => {
  const long = 'TheLegendOfBallardLocks';
  const tooLong = 'x'.repeat(60);
  const ops = layout(data({ top8: [player(1, 'Tofu', undefined, 'SEA'), player(2, long), player(3, tooLong)] }), tools());
  const boxes = cards(3);
  const badge = badgeWidth(70 * 1.36);
  const room = boxes[0].w - badge - 14;

  const short = text(ops, 'Tofu')!;
  const sponsor = text(ops, 'SEA')!;
  expect(fontSize(short)).toBe(42);
  expect(fontSize(sponsor)).toBe(30);
  expect(sponsor.y).toBe(short.y);
  expect(sponsor.x).toBeCloseTo(boxes[0].x + badge + 4, 5);
  expect(short.x).toBeCloseTo(sponsor.x + measure('SEA', sponsor.font) + 42 * 0.24, 5);

  const tag = text(ops, long)!;
  expect(fontSize(tag)).toBeLessThan(42);
  expect(fontSize(tag)).toBeGreaterThanOrEqual(20);
  expect(measure(long, tag.font)).toBeLessThanOrEqual(room);
  expect(measure(long, tag.font.replace(/\d+px/, `${fontSize(tag) + 1}px`))).toBeGreaterThan(room);

  const cut = texts(ops).find(op => op.text.endsWith('…'))!;
  expect(fontSize(cut)).toBe(20);
  expect(cut.text.length).toBeLessThan(tooLong.length);
  expect(measure(cut.text, cut.font)).toBeLessThanOrEqual(room);
  expect(measure(cut.text + 'x', cut.font)).toBeGreaterThan(room);
});

test('a sponsor that doesn’t fit beside its tag is left out, before the tag is shrunk', () => {
  const fits = 'x'.repeat(15), over = 'x'.repeat(17);
  const ops = layout(data({ top8: [player(1, fits, undefined, 'SEA'), player(2, over, undefined, 'PNW'), player(3, 'Tofu', undefined, 'UW')] }), tools());
  const [box] = cards(3);
  expect(text(ops, 'SEA')).toBeUndefined();
  expect(fontSize(text(ops, fits)!)).toBe(42);
  expect(text(ops, fits)!.x).toBeCloseTo(box.x + badgeWidth(70 * 1.36) + 4, 5);
  expect(text(ops, 'PNW')).toBeUndefined();
  expect(fontSize(text(ops, over)!)).toBeLessThan(42);
  expect(text(ops, 'UW')).toBeTruthy();
});

test('a secondary is sized by its share of the games, between 40% and 62% of the main', () => {
  expect(secondaryScale(1, 20)).toBe(0.4);
  expect(secondaryScale(5, 10)).toBeCloseTo(0.53, 2);
  expect(secondaryScale(10, 10)).toBe(0.62);
  expect(secondaryScale(6, 10)).toBeGreaterThan(secondaryScale(3, 10));
});

test('every main covers the same share of its card, whatever its render’s outline', () => {
  const box = { x: 100, y: 50, w: 300, h: 500 };
  const covered = (sh: Shape) => {
    const r = zoom(sh, box, 480, 0.4);
    return r.w * r.h * sh.fill;
  };
  // A wide render with empty corners, a compact one and a small one.
  expect(covered(shape(768, 500, 0.3))).toBeCloseTo(300 * 500 * 0.4, 5);
  expect(covered(shape(600, 600, 0.75))).toBeCloseTo(300 * 500 * 0.4, 5);
  expect(covered(shape(256, 300, 0.6))).toBeCloseTo(300 * 500 * 0.4, 5);
});

test('a wide render is cut at the sides, around the middle of its picture', () => {
  const box = { x: 100, y: 50, w: 300, h: 500 };
  const middle = zoom(shape(768, 500, 0.3), box, 480, 0.4);
  expect(middle.w).toBeGreaterThan(box.w);
  expect(middle.x + middle.w / 2).toBeCloseTo(box.x + box.w / 2, 5);
  expect(middle.w / middle.h).toBeCloseTo(768 / 500, 5);

  const left = zoom(shape(768, 500, 0.3, 0.3), box, 480, 0.4);
  expect(left.x + 0.3 * left.w).toBeCloseTo(box.x + box.w / 2, 5);
  // The picture is never pulled so far that the card shows past its edge.
  expect(zoom(shape(768, 500, 0.3, 0.05), box, 480, 0.4).x).toBe(box.x);
  expect(zoom(shape(768, 500, 0.3, 0.95), box, 480, 0.4).x + middle.w).toBeCloseTo(box.x + box.w, 5);
});

test('a tall render is cut at the feet, never the head, and a short one stands on the floor', () => {
  const box = { x: 100, y: 50, w: 300, h: 500 };
  const tall = zoom(shape(250, 768, 0.3), box, 480, 0.4);
  expect(tall.y).toBe(box.y + 30);
  expect(tall.y + tall.h).toBeGreaterThan(box.y + box.h);
  expect(tall.h).toBeLessThanOrEqual(box.h * 1.45 + 0.001);
  expect(tall.x + tall.w / 2).toBeCloseTo(box.x + box.w / 2, 5);

  const short = zoom(shape(500, 400, 0.9), box, 480, 0.4);
  expect(short.y + short.h).toBeCloseTo(480, 5);
  expect(short.w).toBeLessThanOrEqual(box.w);
});

test('a render with a small face is enlarged until the face is big enough, but only so far', () => {
  const box = { x: 100, y: 50, w: 300, h: 500 };
  const sh = shape(600, 768, 0.3);
  const even = zoom(sh, box, 550, 0.4);
  const closer = zoom(sh, box, 550, 0.4, { x: 0.5, y: 0.12, size: 0.12 });
  expect(closer.h * 0.12).toBeCloseTo(0.17 * box.h, 5);
  expect(closer.w / closer.h).toBeCloseTo(600 / 768, 5);
  expect(zoom(sh, box, 550, 0.4, { x: 0.5, y: 0.1, size: 0.05 }).h).toBeCloseTo(even.h * 1.6, 5);
  // A face that is big already changes nothing.
  expect(zoom(sh, box, 550, 0.4, { x: 0.5, y: 0.3, size: 0.4 }).h).toBe(even.h);
});

test('a face is never cut off: not at the sides, not at the top, and not under the name', () => {
  const box = { x: 100, y: 50, w: 300, h: 500 };
  const bar = 480;
  for (const face of [{ x: 0.05, y: 0.1, size: 0.1 }, { x: 0.95, y: 0.1, size: 0.1 }, { x: 0.5, y: 0.03, size: 0.06 }, { x: 0.5, y: 0.7, size: 0.3 }, { x: 0.3, y: 0.45, size: 0.12 }]) {
    for (const sh of [shape(768, 500, 0.3), shape(400, 768, 0.4), shape(768, 768, 0.6)]) {
      const r = zoom(sh, box, 550, 0.4, face, bar);
      const half = (face.size * r.h) / 2, x = r.x + face.x * r.w, y = r.y + face.y * r.h;
      expect(x - half * 0.8).toBeGreaterThanOrEqual(box.x);
      expect(x + half * 0.8).toBeLessThanOrEqual(box.x + box.w);
      expect(y - half).toBeGreaterThanOrEqual(box.y);
      expect(y + half).toBeLessThanOrEqual(bar);
    }
  }
});

test('what is above a face is cut before the face sinks down the card', () => {
  const box = { x: 100, y: 50, w: 300, h: 500 };
  const r = zoom(shape(600, 768, 0.3), box, 550, 0.4, { x: 0.5, y: 0.3, size: 0.1 });
  expect(r.y).toBeLessThan(box.y);
  expect(r.y + 0.3 * r.h).toBeCloseTo(box.y + 0.3 * box.h, 5);
});

test('every render has a face', () => {
  const renders = readdirSync('public/renders').map(name => Number(name.replace('.webp', ''))).sort();
  expect(renders.length).toBeGreaterThan(80);
  expect(Object.keys(FACES).map(Number).sort()).toEqual(renders);
  for (const { x, y, size } of Object.values(FACES)) {
    expect(Math.min(x, y, size)).toBeGreaterThan(0);
    expect(Math.max(x, y, size)).toBeLessThan(1);
  }
});

test('a row shows a render’s whole width, cut above and below around its face', () => {
  const box = { x: 300, y: 880, w: 100, h: 78 };
  const tall = across(shape(500, 768), box, { x: 0.5, y: 0.5, size: 0.2 });
  expect([tall.x, tall.w]).toEqual([box.x, box.w]);
  expect(tall.h).toBeCloseTo(153.6, 5);
  expect(tall.y + 0.5 * tall.h).toBeCloseTo(box.y + box.h / 2, 5);
  // A face near the top or the foot leaves no gap in the row.
  expect(across(shape(500, 768), box, { x: 0.5, y: 0.1, size: 0.1 }).y).toBe(box.y);
  const low = across(shape(500, 768), box, { x: 0.5, y: 0.95, size: 0.1 });
  expect(low.y + low.h).toBeCloseTo(box.y + box.h, 5);
  const wide = across(shape(768, 400), box);
  expect(wide.y + wide.h).toBeCloseTo(box.y + box.h, 5);
});

test('every placement’s ending is as far from its numeral’s ink, however wide the numeral’s own space', () => {
  // A 4 whose ink stops short of its width up where the ending sits, and an ending whose ink starts late.
  const uneven: Tools['ink'] = (text, font) => {
    const w = measure(text, font);
    if (text === '4') return { left: 0, right: w * 0.6 };
    return /^\d$/.test(text) ? { left: 0, right: w * 1.1 } : { left: 3, right: w - 1 };
  };
  const ops = layout(data(), tools({}, { ink: uneven }));
  const all = texts(ops);
  const gaps = all.filter(op => /^(ST|ND|RD|TH)$/.test(op.text)).map(ending => {
    const numeral = all[all.indexOf(ending) - 1];
    const gap = ending.x + uneven(ending.text, ending.font, 0, 0).left - (numeral.x + uneven(numeral.text, numeral.font, 0, 0).right);
    return gap / fontSize(numeral);
  });
  expect(gaps).toHaveLength(8);
  for (const gap of gaps) expect(gap).toBeCloseTo(0.01, 5);
});

test('a small picture is never drawn over two and a half times its size', () => {
  const r = zoom(shape(64, 64, 0.6), { x: 0, y: 0, w: 333, h: 540 }, 500, 0.4);
  expect([r.w, r.h]).toEqual([160, 160]);
});

test('a placement is a slanted block in the card’s colour that rises out of the name’s bar, over the render', () => {
  const d = data({ top8: [player(1, 'Ann', [[1, 14]], 'SEA'), player(2, 'Bo', [[1, 5]])] });
  const ops = layout(d, tools({ '/renders/1.webp': shape(400, 700) }));
  const [box] = cards(2);
  const bar = box.y + box.h - 70;
  const badges = ops.filter((op): op is Kind<'poly'> => op.kind === 'poly');
  expect(badges.map(op => op.fill)).toEqual([palette.gold, palette.accent]);
  const [badge] = badges;
  const width = badgeWidth(70 * 1.36);
  const [topLeft, topRight, bottomRight, bottomLeft] = badge.points;
  expect(topLeft).toEqual([box.x, bar - 70 * 0.36]);
  expect(bottomLeft).toEqual([box.x, box.y + box.h]);
  expect(topRight[0]).toBeCloseTo(box.x + width, 5);
  expect(topRight[1]).toBe(topLeft[1]);
  expect(bottomRight[0]).toBeLessThan(topRight[0]);
  expect(bottomRight[1]).toBe(bottomLeft[1]);
  expect(ops.indexOf(badge)).toBeGreaterThan(ops.indexOf(images(ops)[0]));

  const numeral = ops[ops.indexOf(badge) + 1] as Kind<'text'>, ending = ops[ops.indexOf(badge) + 2] as Kind<'text'>;
  expect([numeral.text, ending.text]).toEqual(['1', 'ST']);
  expect([numeral.color, ending.color]).toEqual([palette.onAccent, palette.onAccent]);
  expect(fontSize(ending)).toBeLessThan(fontSize(numeral));
  expect(numeral.x).toBeGreaterThan(box.x);
  expect(ending.x + measure('ST', ending.font)).toBeLessThan(bottomRight[0]);
  // The sponsor is in the card's colour, on the dark bar.
  expect(text(ops, 'SEA')?.color).toBe(palette.gold);
  expect(text(ops, 'SEA')!.x).toBeGreaterThan(topRight[0]);
});

test('a card’s main is a render in the card’s light, behind the name, and the others are stock icons, the more played the bigger', () => {
  const shapes = { '/renders/1.webp': shape(400, 700), '/characters/2.webp': shape(64, 64), '/characters/3.webp': shape(64, 64) };
  const d = data({ top8: [player(1, 'Ann', [[1, 14], [2, 6], [3, 2]]), player(2, 'Bo', [[1, 5]])] });
  const ops = layout(d, tools(shapes));
  const [box, second] = cards(2);
  const bar = box.y + box.h - 70;

  const mains = images(ops).filter(op => op.src === '/renders/1.webp');
  expect(mains.map(op => op.grade)).toEqual([palette.gold, palette.accent]);
  expect(mains[0]).toMatchObject({ clip: box, ...zoom(shapes['/renders/1.webp'], box, box.y + box.h, 0.4) });
  expect(mains[0].y + mains[0].h).toBeGreaterThan(bar);
  expect(mains[1].clip).toEqual(second);
  const nameBar = ops.findIndex(op => op.kind === 'rect' && op.fill === alpha(palette.bg, 0.8) && op.y === bar);
  expect(ops.indexOf(mains[0])).toBeLessThan(nameBar);
  expect(text(ops, 'Ann')?.color).toBe(palette.text);

  const icons = images(ops).filter(op => op.src.startsWith('/characters/'));
  expect(icons.map(op => op.src)).toEqual(['/characters/2.webp', '/characters/3.webp']);
  expect(icons.every(op => op.grade === undefined && op.w === op.h)).toBe(true);
  const [more, less] = icons;
  expect(more.w).toBe(Math.round(128 * secondaryScale(6, 14)) - 10);
  expect(less.w).toBe(Math.round(128 * secondaryScale(2, 14)) - 10);
  expect(more.w).toBeGreaterThan(less.w);
  // Never much over the icons' own 64 px, down the top right corner.
  expect(more.w).toBeLessThanOrEqual(72);
  expect(more.x + more.w).toBe(box.x + box.w - 17);
  expect(less.x + less.w).toBe(box.x + box.w - 17);
  expect(less.y).toBeGreaterThan(more.y + more.h);
  expect(less.y + less.h).toBeLessThan(bar);
});

test('Random is drawn from its stock icon, and an image that didn’t load is left out', () => {
  const d = data({ top8: [player(1, 'Ann', [[1746, 3], [1302, 1]])] });
  expect(sources(d)).toEqual(['/octagon-logo.png', '/characters/1746.webp', '/characters/1302.webp']);
  const ops = layout(d, tools({ '/characters/1746.webp': shape(64, 64) }));
  expect(images(ops).map(op => op.src)).toEqual(['/characters/1746.webp', '/octagon-logo.png']);
});

test('an image drawn in a colour’s light is kept apart from the plain one', () => {
  expect(gradedKey('/renders/1.webp', '#a78bfa')).not.toBe(gradedKey('/renders/1.webp', '#fbbf24'));
  expect(gradedKey('/renders/1.webp', '#a78bfa')).not.toBe('/renders/1.webp');
});

test('redemption’s winner has a near-square card in its blue, and 2nd and 3rd are rows below it', () => {
  const redemption = [player(1, 'Mossy', [[1338, 4], [1295, 1]]), player(2, 'Pete', [[1315, 2]], 'KEXP'), player(3, 'Troll', [[1406, 2]])];
  const d = data({ redemption });
  expect(sources(d)).toEqual(['/octagon-logo.png', '/renders/1302.webp', '/renders/1338.webp', '/renders/1315.webp', '/renders/1406.webp']);
  const shapes = { '/renders/1338.webp': shape(300, 600), '/renders/1315.webp': shape(300, 600), '/characters/1295.webp': shape(64, 64) };
  const ops = layout(d, tools(shapes));
  expect(text(ops, 'REDEMPTION')?.color).toBe(palette.redemption);

  const card = ops.find((op): op is Kind<'rect'> => op.kind === 'rect' && op.stroke === alpha(palette.redemption, 0.6))!;
  expect(card).toMatchObject({ x: 36, w: 368, h: 316 });
  const [winner] = images(ops).filter(op => op.src === '/renders/1338.webp');
  expect(winner).toMatchObject({ grade: palette.redemption, clip: { x: card.x, y: card.y, w: card.w, h: card.h } });
  const bar = card.y + card.h - 64;
  expect(winner.y + winner.h).toBeGreaterThan(bar);
  const name = text(ops, 'Mossy')!;
  expect(name.y).toBeGreaterThan(bar);
  expect(name.y).toBeLessThan(card.y + card.h);
  // Only its main: the sidebar has no room for the others' icons.
  expect(images(ops).some(op => op.src === '/characters/1295.webp')).toBe(false);

  const badges = ops.filter((op): op is Kind<'poly'> => op.kind === 'poly' && op.fill === palette.redemption);
  expect(badges).toHaveLength(3);
  expect(Math.min(...badges[0].points.map(([, y]) => y))).toBeLessThan(bar);
  expect(Math.min(...badges[1].points.map(([, y]) => y))).toBe(card.y + card.h + 10);
  const rows = ['Pete', 'Troll'].map(tag => text(ops, tag)!);
  expect(rows[0].y).toBeGreaterThan(card.y + card.h);
  expect(rows[1].y - rows[0].y).toBe(88);
  expect(text(ops, 'KEXP')?.color).toBe(palette.redemption);
  const [icon] = images(ops).filter(op => op.src === '/renders/1315.webp');
  expect(icon.grade).toBe(palette.redemption);
  expect(icon.clip).toMatchObject({ w: 100, h: 78, x: 440 - 36 - 100, y: card.y + card.h + 10 });
  expect([icon.x, icon.w]).toEqual([icon.clip!.x, 100]);
  expect(icon.clip!.y + 78 + 88).toBe(HEIGHT - 34);
});

test('with fewer than three finishers, redemption’s winner takes the room of the missing rows', () => {
  const card = (redemption: Top8Player[]) =>
    layout(data({ redemption }), tools()).find((op): op is Kind<'rect'> => op.kind === 'rect' && op.stroke === alpha(palette.redemption, 0.6))!;
  const three = card([player(1, 'Mossy'), player(2, 'Pete'), player(3, 'Troll')]);
  const two = card([player(1, 'Mossy'), player(2, 'Pete')]);
  const one = card([player(1, 'Mossy')]);
  expect([two.y, one.y]).toEqual([three.y, three.y]);
  expect(two.h).toBe(three.h + 88);
  expect(one.h).toBe(three.h + 176);
  expect(one.y + one.h).toBe(HEIGHT - 34);
});

test('players with no characters reported are the ones the graphic can’t show', () => {
  const d = data({ top8: [player(1, 'Ann'), player(2, 'Bo', [])], redemption: [player(1, 'Dee', []), player(2, 'Eli')] });
  expect(withoutCharacters(d).map(p => p.tag)).toEqual(['Bo', 'Dee']);
  expect(withoutCharacters(data())).toEqual([]);
});

test('colours mix and fade from hex codes', () => {
  expect(alpha('#a78bfa', 0.5)).toBe('rgba(167, 139, 250, 0.5)');
  expect(mix('#000000', '#ffffff', 0.5)).toBe('#808080');
  expect(mix('#a78bfa', '#15102e', 0)).toBe('#a78bfa');
});

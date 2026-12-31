import { Top8Player, Top8Response } from '../../types';
import { HEIGHT, Op, Palette, Shape, Tools, WIDTH, alpha, cards, costumes, dateText, gradedKey, hits, layout, mix, secondaryScale, sources, withCostume, withoutCharacters, zoom } from './layout';
import { existsSync, readdirSync } from 'node:fs';
import { COSTUME_FACES, FACES, faceOf } from './faces';

const palette: Palette = {
  bg: '#000000', bgTertiary: '#222222', text: '#ffffff', textSecondary: '#aaaaaa',
  accent: '#a78bfa', onAccent: '#111111', redemption: '#7dd3fc',
};

/** Every character is 0.36 of its font size wide, about Barlow Condensed's. */
const measure = (text: string, font: string) => text.length * Number(/(\d+(\.\d+)?)px/.exec(font)![1]) * 0.36;
/** Ink as wide as the text's own width, unless a test says otherwise. */
const ink: Tools['ink'] = (text, font) => ({ left: 0, right: measure(text, font) });
const tools = (shapes: Record<string, Shape> = {}, more: Partial<Tools> = {}): Tools => ({ palette, measure, ink, shape: src => shapes[src], ...more });
/** An image whose picture fills `fill` of it, around its middle unless said. */
const shape = (w: number, h: number, fill = 0.5, cx = 0.5): Shape => ({ w, h, fill, cx, cy: 0.5 });

const player = (placement: number, tag: string, characters: [number, number, number?][] = [[1302, 5]], sponsor?: string): Top8Player => ({
  id: tag, placement, tag, sponsor, characters: characters.map(([id, games, costume = 1]) => ({ id, games, costume })),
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

test('the cards are four across in two rows apart, the top row taller, with room under them for the link', () => {
  const boxes = cards(8);
  expect(boxes).toHaveLength(8);
  expect(boxes.slice(0, 4).map(b => b.y)).toEqual([56, 56, 56, 56]);
  expect(new Set(boxes.slice(4).map(b => b.y)).size).toBe(1);
  expect([boxes[0].h, boxes[4].h]).toEqual([480, 392]);
  expect(boxes[4].y - (boxes[0].y + boxes[0].h)).toBe(44);
  const link = texts(layout(data(), tools())).filter(op => op.text === 'START.GG/OCTAGON').find(op => op.x > 440)!;
  expect(fontSize(link)).toBe(38);
  expect(link.y - fontSize(link)).toBeGreaterThan(boxes[4].y + boxes[4].h);
  expect(link.y).toBeLessThan(HEIGHT - 20);
  expect(link.x + measure(link.text, link.font)).toBeCloseTo(boxes[3].x + boxes[3].w, 5);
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

test('tied places share an ordinal, and first place looks like the rest', () => {
  const ops = layout(data(), tools());
  const all = texts(ops);
  const ordinals = all.filter(op => /^(ST|ND|RD|TH)$/.test(op.text)).map(op => all[all.indexOf(op) - 1].text + op.text);
  expect(ordinals).toEqual(['1ST', '2ND', '3RD', '4TH', '5TH', '5TH', '7TH', '7TH']);
  const boxes = cards(8);
  const border = (i: number) => ops.find(op => op.kind === 'rect' && op.stroke && op.x === boxes[i].x && op.y === boxes[i].y) as Kind<'rect'>;
  expect(border(0).stroke).toBe(alpha(palette.accent, 0.3));
  expect(border(1).stroke).toBe(alpha(palette.accent, 0.3));
});

test('the sidebar names the tournament, its day, its place, its link and its entrants, upright', () => {
  const ops = layout(data(), tools());
  expect(text(ops, 'THE OCTAGON')?.color).toBe(palette.text);
  expect(text(ops, '104')?.color).toBe(palette.accent);
  const names = ['THE OCTAGON', '104', 'DECEMBER 29, 2026', 'OCTOPUS BAR, SEATTLE', 'START.GG/OCTAGON', '47', 'ENTRANTS'];
  for (const name of names) expect(text(ops, name)?.font).not.toContain('italic');
  const [day, place, link] = names.slice(2, 5).map(name => texts(ops).find(op => op.text === name && op.x < 440)!);
  expect(place.y).toBeGreaterThan(day.y + fontSize(place));
  // The link stands a little apart from the grey lines.
  expect(link.y - place.y).toBeGreaterThan(place.y - day.y + 8);
  expect([day, place, link].map(op => [op.x, op.align])).toEqual([[36, undefined], [36, undefined], [36, undefined]]);
  expect(measure(place.text, place.font) + 3 * place.text.length).toBeLessThanOrEqual(368);
  expect(text(ops, 'TOP')).toBeUndefined();
  expect(text(ops, 'REDEMPTION')).toBeUndefined();
});

test('without redemption the sidebar’s items are bigger and sit above its middle; with it they are smaller, at its top', () => {
  const sidebar = (d: Top8Response) => {
    const ops = layout(d, tools());
    const logo = images(ops).find(op => op.src === '/octagon-logo.png')!;
    const rules = ops.filter((op): op is Kind<'rect'> => op.kind === 'rect' && op.h === 2 && op.x === 36);
    return { ops, logo, title: fontSize(text(ops, 'THE OCTAGON')!), bottom: Math.max(...rules.map(op => op.y + op.h)) };
  };
  const alone = sidebar(data());
  expect(alone.title).toBe(60);
  expect(alone.logo.w).toBe(400);
  // Less room above the logo than below the last rule.
  expect(alone.logo.y).toBeGreaterThan(40);
  expect(alone.logo.y * 2).toBeLessThan(HEIGHT - alone.bottom);
  expect(fontSize(text(alone.ops, 'OCTOPUS BAR, SEATTLE')!)).toBe(40);

  const shared = sidebar(data({ redemption: [player(1, 'Mossy'), player(2, 'Pete'), player(3, 'Troll')] }));
  expect(shared.title).toBe(60);
  expect(shared.logo.w).toBe(372);
  expect(shared.logo.y).toBe(-10);
  for (const name of ['DECEMBER 29, 2026', 'OCTOPUS BAR, SEATTLE', 'START.GG/OCTAGON']) {
    const line = texts(shared.ops).find(op => op.text === name && op.x < 440)!;
    expect(fontSize(line)).toBe(38);
    expect(fontSize(line)).toBeLessThan(shared.title);
  }
  const heading = text(shared.ops, 'REDEMPTION')!;
  expect(shared.bottom).toBeLessThan(heading.y - 36);
});

test('the tournament’s number follows its name on one line, as big, within the sidebar, and nothing in it collides', () => {
  for (const d of [data(), data({ redemption: [player(1, 'Mossy'), player(2, 'Pete'), player(3, 'Troll')] })]) {
    const ops = layout(d, tools());
    const side = texts(ops).filter(op => op.x < 440 && !/^(\d|ST|ND|RD|TH|Mossy|Pete|Troll)$/.test(op.text) || op.text === '47');
    const name = text(ops, 'THE OCTAGON')!, number = text(ops, '104')!;
    expect(fontSize(number)).toBe(fontSize(name));
    expect(number.text).not.toContain('#');
    expect([name.x, name.align, number.align]).toEqual([36, undefined, undefined]);
    expect(number.y).toBe(name.y);
    expect(number.x).toBe(36 + measure('THE OCTAGON ', name.font));
    expect(number.x + measure(number.text, number.font)).toBeLessThanOrEqual(36 + 368);
    const logo = images(ops).find(op => op.src === '/octagon-logo.png')!;
    expect(name.y - fontSize(name) * 0.7).toBeGreaterThanOrEqual(logo.y + logo.h * 0.9);
    // Each line's capitals start below the line before.
    const lines = side.filter(op => op.text !== 'ENTRANTS' && op.text !== '104').sort((a, b) => a.y - b.y);
    expect(lines.map(op => op.text)).toEqual(['THE OCTAGON', 'DECEMBER 29, 2026', 'OCTOPUS BAR, SEATTLE', 'START.GG/OCTAGON', '47', ...(d.redemption.length ? ['REDEMPTION'] : [])]);
    lines.slice(1).forEach((line, i) => expect(line.y - fontSize(line) * 0.72).toBeGreaterThan(lines[i].y));
    expect(lines[lines.length - 1].y).toBeLessThan(HEIGHT - 36);
  }
});

test('a long name with a number shrinks until both fit the sidebar on one line', () => {
  const ops = layout(data({ name: 'The Octagon Championship #104' }), tools());
  const name = text(ops, 'THE OCTAGON CHAMPIONSHIP')!, number = text(ops, '104')!;
  expect(fontSize(name)).toBeLessThan(60);
  expect(number.y).toBe(name.y);
  expect(number.x + measure(number.text, number.font)).toBeLessThanOrEqual(36 + 368);
});

test('a tournament named without a number is shown whole, shrunk to the sidebar', () => {
  const ops = layout(data({ name: 'Emerald City Regional' }), tools());
  const title = text(ops, 'EMERALD CITY REGIONAL')!;
  expect(fontSize(title)).toBeLessThan(54);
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
  expect(covered(shape(600, 600, 0.3))).toBeCloseTo(300 * 500 * 0.4, 5);
  expect(covered(shape(256, 300, 0.25))).toBeCloseTo(300 * 500 * 0.4, 5);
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

test('a tall render is cut at the feet, never the head, and a broad, solid one stands on the floor, tall enough', () => {
  const box = { x: 100, y: 50, w: 300, h: 500 };
  const tall = zoom(shape(250, 768, 0.3), box, 480, 0.4);
  expect(tall.y).toBe(box.y + 30);
  expect(tall.y + tall.h).toBeGreaterThan(box.y + box.h);
  expect(tall.h).toBeLessThanOrEqual(box.h * 1.45 + 0.001);
  expect(tall.x + tall.w / 2).toBeCloseTo(box.x + box.w / 2, 5);

  // By its area alone it would be 204 tall: it is 80% of the box, or as tall as 135% of the box's width allows.
  const round = zoom(shape(400, 400, 0.9), box, 480, 0.4);
  expect([round.w, round.h]).toEqual([400, 400]);
  expect(round.y + round.h).toBeCloseTo(480, 5);
  const broad = zoom(shape(600, 400, 0.9), box, 480, 0.4);
  expect(broad.w).toBeCloseTo(405, 5);
  expect(broad.h).toBeCloseTo(270, 5);
});

test('a render with a small face is enlarged until the face is big enough, but only so far', () => {
  const box = { x: 100, y: 50, w: 300, h: 500 };
  const sh = shape(600, 768, 0.3);
  const even = zoom(sh, box, 550, 0.4);
  // The smaller the face, the more: each comes to the same height.
  for (const size of [0.14, 0.12, 0.09]) {
    const closer = zoom(sh, box, 550, 0.4, { x: 0.5, y: 0.12, size });
    expect(closer.h * size).toBeCloseTo(0.17 * box.h, 5);
    expect(closer.w / closer.h).toBeCloseTo(600 / 768, 5);
  }
  expect(zoom(sh, box, 550, 0.4, { x: 0.5, y: 0.1, size: 0.03 }).h).toBeCloseTo(even.h * 2.4, 5);
  // A face that is big already changes nothing.
  expect(zoom(sh, box, 550, 0.4, { x: 0.5, y: 0.3, size: 0.4 }).h).toBe(even.h);
});

test('a face is never cut off: not at the sides, not at the top, and not under the name', () => {
  const box = { x: 100, y: 50, w: 300, h: 500 };
  const bar = 480;
  for (const face of [{ x: 0.46, y: 0.14, size: 0.13, span: 0.32 }, { x: 0.05, y: 0.1, size: 0.1 }, { x: 0.95, y: 0.1, size: 0.1 }, { x: 0.5, y: 0.03, size: 0.06 }, { x: 0.5, y: 0.7, size: 0.3 }, { x: 0.3, y: 0.45, size: 0.12 }]) {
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

test('every character has a render and a stock icon for each of its costumes, and every render a face', () => {
  const renders = readdirSync('public/renders').map(Number).sort();
  expect(renders.length).toBeGreaterThan(80);
  expect(Object.keys(FACES).map(Number).sort()).toEqual(renders);
  for (const id of renders) {
    const count = Array.from({ length: costumes(id) }, (_, i) => `${i + 1}.webp`);
    expect(readdirSync(`public/renders/${id}`).sort()).toEqual(count);
    expect(readdirSync(`public/characters/${id}`).sort()).toEqual(count);
    expect(existsSync(`public/characters/${id}.webp`)).toBe(true);
  }
  for (const [id, faces] of Object.entries(COSTUME_FACES)) {
    expect(renders).toContain(Number(id));
    for (const costume of Object.keys(faces).map(Number)) {
      expect(costume).toBeGreaterThan(1);
      expect(costume).toBeLessThanOrEqual(costumes(Number(id)));
    }
  }
  for (const { x, y, size } of [...Object.values(FACES), ...Object.values(COSTUME_FACES).flatMap(Object.values)]) {
    expect(Math.min(x, y, size)).toBeGreaterThan(0);
    expect(Math.max(x, y, size)).toBeLessThan(1);
  }
});

test('a costume framed apart from its character’s first has its own face, and the rest share the first’s', () => {
  const [id, faces] = Object.entries(COSTUME_FACES)[0];
  const [costume, face] = Object.entries(faces)[0];
  expect(faceOf(Number(id), Number(costume))).toBe(face);
  expect(faceOf(1302, 4)).toBe(FACES[1302]);
  expect(faceOf(1302, 1)).toBe(FACES[1302]);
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
  const ops = layout(d, tools({ '/renders/1/1.webp': shape(400, 700) }));
  const [box] = cards(2);
  const bar = box.y + box.h - 70;
  const badges = ops.filter((op): op is Kind<'poly'> => op.kind === 'poly');
  expect(badges.map(op => op.fill)).toEqual([palette.accent, palette.accent]);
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
  expect(text(ops, 'SEA')?.color).toBe(palette.accent);
  expect(numeral.font).toContain('italic');
  expect(text(ops, 'SEA')!.x).toBeGreaterThan(topRight[0]);
});

test('a card’s main is a render in the card’s light, behind the name, and the others are stock icons, the more played the bigger', () => {
  const shapes = { '/renders/1/1.webp': shape(400, 700), '/characters/2/1.webp': shape(64, 64), '/characters/3/1.webp': shape(64, 64) };
  const d = data({ top8: [player(1, 'Ann', [[1, 14], [2, 6], [3, 2]]), player(2, 'Bo', [[1, 5]])] });
  const ops = layout(d, tools(shapes));
  const [box, second] = cards(2);
  const bar = box.y + box.h - 70;

  const mains = images(ops).filter(op => op.src === '/renders/1/1.webp');
  expect(mains.map(op => op.grade)).toEqual([palette.accent, palette.accent]);
  expect(mains[0]).toMatchObject({ clip: box, ...zoom(shapes['/renders/1/1.webp'], box, box.y + box.h, 0.4) });
  expect(mains[0].y + mains[0].h).toBeGreaterThan(bar);
  expect(mains[1].clip).toEqual(second);
  const nameBar = ops.findIndex(op => op.kind === 'rect' && op.fill === alpha(palette.bg, 0.8) && op.y === bar);
  expect(ops.indexOf(mains[0])).toBeLessThan(nameBar);
  expect(text(ops, 'Ann')?.color).toBe(palette.text);

  const icons = images(ops).filter(op => op.src.startsWith('/characters/'));
  expect(icons.map(op => op.src)).toEqual(['/characters/2/1.webp', '/characters/3/1.webp']);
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
  expect(sources(d)).toEqual(['/octagon-logo.png', '/characters/1746.webp', '/characters/1302/1.webp']);
  const ops = layout(d, tools({ '/characters/1746.webp': shape(64, 64) }));
  expect(images(ops).map(op => op.src)).toEqual(['/characters/1746.webp', '/octagon-logo.png']);
  // Random has one costume: there is none to choose.
  expect(hits(ops)).toEqual([]);
});

test('an image drawn in a colour’s light is kept apart from the plain one', () => {
  expect(gradedKey('/renders/1/1.webp', '#a78bfa')).not.toBe(gradedKey('/renders/1/1.webp', '#fbbf24'));
  expect(gradedKey('/renders/1/1.webp', '#a78bfa')).not.toBe('/renders/1/1.webp');
});

test('redemption’s top three are equal rows with their mains’ stock icons, upright', () => {
  const redemption = [player(1, 'Mossy', [[1338, 4], [1295, 1]], 'SEA'), player(2, 'Pete', [[1315, 2]], 'KEXP'), player(3, 'Troll', [[1406, 2]])];
  const d = data({ redemption });
  expect(sources(d)).toEqual(['/octagon-logo.png', '/renders/1302/1.webp', '/characters/1338/1.webp', '/characters/1315/1.webp', '/characters/1406/1.webp']);
  const shapes = Object.fromEntries([1338, 1315, 1295].map(id => [`/characters/${id}/1.webp`, shape(64, 64)]));
  const ops = layout(d, tools(shapes));
  const heading = text(ops, 'REDEMPTION')!;
  expect(heading.color).toBe(palette.redemption);
  expect(heading.font).not.toContain('italic');

  const badges = ops.filter((op): op is Kind<'poly'> => op.kind === 'poly' && op.fill === palette.redemption);
  expect(badges).toHaveLength(3);
  const tops = badges.map(op => op.points[0][1]);
  expect([tops[1] - tops[0], tops[2] - tops[1]]).toEqual([94, 94]);
  expect(tops[2] + 84).toBe(HEIGHT - 34);
  expect(tops[0]).toBeGreaterThan(heading.y);
  // Every block is as wide, with its placement in its middle.
  for (const badge of badges) {
    expect(badge.points[1][0] - badge.points[0][0]).toBe(84);
    const numeral = ops[ops.indexOf(badge) + 1] as Kind<'text'>, ending = ops[ops.indexOf(badge) + 2] as Kind<'text'>;
    expect(numeral.x - badge.points[0][0]).toBeCloseTo(badge.points[1][0] - (ending.x + measure(ending.text, ending.font)), 5);
  }
  for (const badge of badges) {
    const [topLeft, topRight, bottomRight, bottomLeft] = badge.points;
    // Upright, like its type.
    expect(bottomRight[0]).toBe(topRight[0]);
    expect(bottomLeft[1] - topLeft[1]).toBe(84);
    const numeral = ops[ops.indexOf(badge) + 1] as Kind<'text'>;
    expect(numeral.font).not.toContain('italic');
  }

  const names = ['Mossy', 'Pete', 'Troll'].map(tag => text(ops, tag)!);
  expect(names.map(op => fontSize(op))).toEqual([36, 36, 36]);
  expect(names.every(op => !op.font.includes('italic'))).toBe(true);
  expect(text(ops, 'KEXP')?.color).toBe(palette.redemption);
  expect(text(ops, 'KEXP')?.font).not.toContain('italic');

  const icons = images(ops).filter(op => op.src.startsWith('/characters/'));
  // Only mains, and the one whose icon didn't load is left out.
  expect(icons.map(op => op.src)).toEqual(['/characters/1338/1.webp', '/characters/1315/1.webp']);
  for (const [i, icon] of icons.entries()) {
    expect(icon).toMatchObject({ w: 72, h: 72, x: 440 - 36 - 72 - 6, y: tops[i] + 6, shadow: 0 });
    expect(icon.grade).toBeUndefined();
    expect(names[i].x + measure(names[i].text, names[i].font)).toBeLessThan(icon.x);
  }
});

test('with fewer than three finishers, redemption’s rows stay at the sidebar’s foot and the rest at its top', () => {
  const sidebar = (redemption: Top8Player[]) => {
    const ops = layout(data({ redemption }), tools());
    const badges = ops.filter((op): op is Kind<'poly'> => op.kind === 'poly' && op.fill === palette.redemption);
    const rules = ops.filter((op): op is Kind<'rect'> => op.kind === 'rect' && op.h === 2 && op.x === 36 && op.w === 368).map(op => op.y);
    const link = texts(ops).find(op => op.text === 'START.GG/OCTAGON' && op.x < 440)!;
    const heading = text(ops, 'REDEMPTION')!;
    return {
      last: badges[badges.length - 1].points[3][1], heading: heading.y, logo: images(ops).find(op => op.src === '/octagon-logo.png')!.y,
      above: Math.min(...rules) - link.y, below: heading.y - fontSize(heading) * 0.7 - (Math.max(...rules) + 2),
    };
  };
  const three = sidebar([player(1, 'Mossy'), player(2, 'Pete'), player(3, 'Troll')]);
  const two = sidebar([player(1, 'Mossy'), player(2, 'Pete')]);
  const one = sidebar([player(1, 'Mossy')]);
  expect([one.last, two.last, three.last]).toEqual([HEIGHT - 34, HEIGHT - 34, HEIGHT - 34]);
  expect([two.heading - three.heading, one.heading - two.heading]).toEqual([94, 94]);
  expect([one.logo, two.logo]).toEqual([three.logo, three.logo]);
  // The entrants are midway between the link and redemption's heading.
  for (const side of [one, two, three]) {
    expect(side.above).toBeGreaterThan(40);
    expect(Math.abs(side.above - side.below)).toBeLessThan(4);
  }
  expect(one.above).toBeGreaterThan(two.above + 40);
  expect(two.above).toBeGreaterThan(three.above + 40);
});

test('each character is drawn in its player’s costume, in its render and its stock icons', () => {
  const d = data({
    top8: [player(1, 'Ann', [[1766, 9, 7], [1302, 3, 4]]), player(2, 'Bo', [[1302, 5, 2]])],
    redemption: [player(1, 'Dee', [[1338, 4, 6]])],
  });
  expect(sources(d)).toEqual(['/octagon-logo.png', '/renders/1766/7.webp', '/renders/1302/2.webp', '/characters/1302/4.webp', '/characters/1338/6.webp']);
  const shapes = Object.fromEntries(sources(d).map(src => [src, shape(64, 64)]));
  expect(images(layout(d, tools(shapes))).map(op => op.src)).toEqual(['/renders/1766/7.webp', '/characters/1302/4.webp', '/renders/1302/2.webp', '/octagon-logo.png', '/characters/1338/6.webp']);
});

test('every character drawn can be clicked to choose its costume: a main by its card, the others by their icons', () => {
  const d = data({
    top8: [player(1, 'Ann', [[1766, 9, 7], [1302, 3]]), player(2, 'Bo', [[1311, 5]]), player(3, 'Cy', [[1338, 5], [1295, 1]])],
    redemption: [player(1, 'Dee', [[1338, 4, 6]]), player(2, 'Eli', [[1315, 1]])],
  });
  const loaded = ['/renders/1766/7.webp', '/renders/1311/1.webp', '/renders/1338/1.webp', '/characters/1302/1.webp', '/characters/1338/6.webp'];
  const ops = layout(d, tools(Object.fromEntries(loaded.map(src => [src, shape(64, 64)]))));
  const [ann, , cy] = cards(3);
  const icon = images(ops).find(op => op.src === '/characters/1302/1.webp')!;
  const row = images(ops).find(op => op.src === '/characters/1338/6.webp')!;
  // Bo's Mii has one costume, and Cy's Kirby and Eli's Pac-Man didn't load.
  expect(hits(ops)).toEqual([
    { player: 'Ann', character: 1766, costume: 7, ...ann },
    { player: 'Ann', character: 1302, costume: 1, x: icon.x - 5, y: icon.y - 5, w: icon.w + 10, h: icon.h + 10 },
    { player: 'Cy', character: 1338, costume: 1, ...cy },
    { player: 'Dee', character: 1338, costume: 6, x: row.x, y: row.y, w: row.w, h: row.h },
  ]);
});

test('a costume chosen for a player’s character changes it wherever it is drawn, and nobody else’s', () => {
  const d = data({
    top8: [player(1, 'Ann', [[1766, 9], [1302, 3]]), player(2, 'Bo', [[1766, 5]])],
    redemption: [player(1, 'Dee', [[1766, 4]])],
  });
  const changed = withCostume(d, 'Ann', 1766, 5);
  expect(changed.top8.map(p => p.characters.map(c => c.costume))).toEqual([[5, 1], [1]]);
  expect(changed.redemption[0].characters[0].costume).toBe(1);
  expect(d.top8[0].characters[0].costume).toBe(1);
  expect(withCostume(d, 'Dee', 1766, 3).redemption[0].characters[0].costume).toBe(3);
});

test('a Mii and Random have one costume, everyone else eight', () => {
  expect([1311, 1414, 1415, 1746].map(costumes)).toEqual([1, 1, 1, 1]);
  expect([1302, 1766, 1272].map(costumes)).toEqual([8, 8, 8]);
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

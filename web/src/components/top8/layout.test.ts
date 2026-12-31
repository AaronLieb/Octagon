import { Top8Player, Top8Response } from '../../types';
import { HEIGHT, Op, Palette, Tools, WIDTH, alpha, cards, dateText, layout, mix, secondaryScale, sources, withoutCharacters } from './layout';

const palette: Palette = {
  bg: '#000000', bgTertiary: '#222222', text: '#ffffff', textSecondary: '#aaaaaa',
  accent: '#a78bfa', onAccent: '#111111', gold: '#fbbf24', redemption: '#7dd3fc',
};

/** Every character is 0.36 of its font size wide, about Barlow Condensed's. */
const measure = (text: string, font: string) => text.length * Number(/(\d+(\.\d+)?)px/.exec(font)![1]) * 0.36;
const tools = (sizes: Record<string, { w: number; h: number }> = {}): Tools => ({ palette, measure, size: src => sizes[src] });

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

test('the cards are four across in two rows, inside the picture, the top row taller', () => {
  const boxes = cards(8);
  expect(boxes).toHaveLength(8);
  expect(boxes.slice(0, 4).map(b => b.y)).toEqual([44, 44, 44, 44]);
  expect(new Set(boxes.slice(4).map(b => b.y)).size).toBe(1);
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
  const ordinals = texts(ops).filter(op => /^\d(st|nd|rd|th)$/.test(op.text)).map(op => op.text);
  expect(ordinals).toEqual(['1st', '2nd', '3rd', '4th', '5th', '5th', '7th', '7th']);
  const boxes = cards(8);
  const border = (i: number) => ops.find(op => op.kind === 'rect' && op.stroke && op.x === boxes[i].x && op.y === boxes[i].y) as Kind<'rect'>;
  expect(border(0).stroke).toBe(palette.gold);
  expect(border(1).stroke).toBe(alpha(palette.accent, 0.3));
});

test('the sidebar names the tournament, its day and its entrants', () => {
  const ops = layout(data(), tools());
  expect(text(ops, 'THE OCTAGON')?.color).toBe(palette.text);
  expect(text(ops, '#104')?.color).toBe(palette.accent);
  expect(text(ops, 'DECEMBER 29, 2026')).toBeTruthy();
  expect(text(ops, '47')).toBeTruthy();
  expect(text(ops, 'ENTRANTS')).toBeTruthy();
  expect(text(ops, 'REDEMPTION')).toBeUndefined();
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

test('a long tag shrinks to fit its card, and is cut short only at the smallest size', () => {
  const long = 'TheLegendOfBallardLocks';
  const tooLong = 'x'.repeat(60);
  const ops = layout(data({ top8: [player(1, 'Tofu', undefined, 'SEA'), player(2, long), player(3, tooLong)] }), tools());
  const boxes = cards(3);
  const room = boxes[0].w - 70 * 0.62 * 1.9 - 24;

  const short = text(ops, 'Tofu')!;
  const sponsor = text(ops, 'SEA')!;
  expect(fontSize(short)).toBe(46);
  expect(fontSize(sponsor)).toBe(46);
  expect(sponsor.x).toBeCloseTo(boxes[0].x + boxes[0].w - room - 12, 5);
  expect(short.x).toBeCloseTo(sponsor.x + measure('SEA', sponsor.font) + 46 * 0.28, 5);

  const tag = text(ops, long)!;
  expect(fontSize(tag)).toBeLessThan(46);
  expect(fontSize(tag)).toBeGreaterThanOrEqual(24);
  expect(measure(long, tag.font)).toBeLessThanOrEqual(room);
  expect(measure(long, tag.font.replace(/\d+px/, `${fontSize(tag) + 1}px`))).toBeGreaterThan(room);

  const cut = texts(ops).find(op => op.text.endsWith('…'))!;
  expect(fontSize(cut)).toBe(24);
  expect(cut.text.length).toBeLessThan(tooLong.length);
  expect(measure(cut.text, cut.font)).toBeLessThanOrEqual(room);
  expect(measure(cut.text + 'x', cut.font)).toBeGreaterThan(room);
});

test('a secondary is sized by its share of the games, between 40% and 62% of the main', () => {
  expect(secondaryScale(1, 20)).toBe(0.4);
  expect(secondaryScale(5, 10)).toBeCloseTo(0.53, 2);
  expect(secondaryScale(10, 10)).toBe(0.62);
  expect(secondaryScale(6, 10)).toBeGreaterThan(secondaryScale(3, 10));
});

test('a player’s main is drawn biggest, and the others smaller in front, by games played', () => {
  const sizes = { '/renders/1.webp': { w: 400, h: 700 }, '/renders/2.webp': { w: 400, h: 700 }, '/renders/3.webp': { w: 400, h: 700 } };
  const ops = layout(data({ top8: [player(1, 'Ann', [[1, 14], [2, 6], [3, 2]])] }), tools(sizes));
  const [box] = cards(1);
  const drawn = images(ops).filter(op => op.src.startsWith('/renders/'));
  // Drawn back to front: the main, then the least played, then the second most.
  expect(drawn.map(op => op.src)).toEqual(['/renders/1.webp', '/renders/3.webp', '/renders/2.webp']);
  const [main, third, second] = drawn;
  expect(main.h).toBeGreaterThan(second.h);
  expect(second.h).toBeGreaterThan(third.h);
  expect(second.h / third.h).toBeCloseTo(secondaryScale(6, 14) / secondaryScale(2, 14), 5);
  const art = { top: box.y + 10, bottom: box.y + box.h - 70 };
  for (const op of drawn) {
    expect(op.clip).toEqual({ x: box.x, y: art.top, w: box.w, h: art.bottom - art.top });
    expect(op.w / op.h).toBeCloseTo(400 / 700, 5);
  }
  // A tall main is cut at the feet; the others stand on the name bar, at the right.
  expect(main.y).toBe(art.top + 6);
  expect(main.y + main.h).toBeGreaterThan(art.bottom);
  expect(second.y + second.h).toBe(art.bottom);
  expect(second.x + second.w).toBe(box.x + box.w - 6);
  expect(third.x + third.w).toBeLessThan(second.x + second.w);
});

test('a short, wide main stands on the name bar, centred', () => {
  const ops = layout(data({ top8: [player(1, 'Ann', [[1, 3]])] }), tools({ '/renders/1.webp': { w: 700, h: 300 } }));
  const [box] = cards(1);
  const [main] = images(ops).filter(op => op.src === '/renders/1.webp');
  expect(main.y + main.h).toBe(box.y + box.h - 70);
  expect(main.x + main.w / 2).toBeCloseTo(box.x + box.w / 2, 5);
  expect(main.w).toBeCloseTo(box.w * 0.96, 5);
});

test('Random is drawn from its stock icon, and an image that didn’t load is left out', () => {
  const d = data({ top8: [player(1, 'Ann', [[1746, 3], [1302, 1]])] });
  expect(sources(d)).toEqual(['/octagon-logo.png', '/characters/1746.webp', '/renders/1302.webp']);
  const ops = layout(d, tools({ '/characters/1746.webp': { w: 64, h: 64 } }));
  expect(images(ops).map(op => op.src)).toEqual(['/characters/1746.webp', '/octagon-logo.png']);
});

test('redemption’s top 3 are listed in the sidebar with their mains', () => {
  const redemption = [player(1, 'Mossy', [[1338, 4], [1295, 1]]), player(2, 'Pete', [[1315, 2]], 'KEXP'), player(3, 'Troll', [[1406, 2]])];
  const d = data({ redemption });
  expect(sources(d)).toEqual(['/octagon-logo.png', '/renders/1302.webp', '/renders/1338.webp', '/renders/1315.webp', '/renders/1406.webp']);
  const ops = layout(d, tools({ '/renders/1338.webp': { w: 300, h: 600 } }));
  expect(text(ops, 'REDEMPTION')?.color).toBe(palette.redemption);
  const names = ['Mossy', 'Pete', 'Troll'].map(name => text(ops, name)!);
  expect(names.every(op => op.x < 440)).toBe(true);
  expect(names[0].y).toBeLessThan(names[1].y);
  expect(names[1].y).toBeLessThan(names[2].y);
  expect(names[2].y).toBeLessThan(HEIGHT - 36);
  expect(text(ops, 'KEXP')).toBeTruthy();
  const [icon] = images(ops).filter(op => op.src === '/renders/1338.webp');
  expect(icon.h).toBe(60);
  expect(icon.x + icon.w).toBeLessThanOrEqual(440 - 36);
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

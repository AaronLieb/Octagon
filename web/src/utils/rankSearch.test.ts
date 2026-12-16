import { rankSearch } from './rankSearch';

interface Char {
  name: string;
  aliases: string[];
}

const chars: Char[] = [
  { name: 'Captain Falcon', aliases: ['falcon'] },
  { name: 'Falco', aliases: [] },
  { name: 'Fox', aliases: [] },
  { name: 'Mr Game & Watch', aliases: ['gnw', 'game and watch'] },
  { name: 'Game Watcher', aliases: [] },
];

const rank = (q: string) => rankSearch(q, chars, c => c.name).map(c => c.name);

describe('rankSearch', () => {
  test.each([
    ['falco', 'Falco'],
    ['Falco', 'Falco'],
    ['falcon', 'Captain Falcon'],
    ['fal', 'Falco'],
    ['captain', 'Captain Falcon'],
    ['gnw', 'Mr Game & Watch'],
    ['fox', 'Fox'],
  ])('query %p ranks %p first', (query, expected) => {
    expect(rank(query)[0]).toBe(expected);
  });

  test('falco ranks Falco before Captain Falcon', () => {
    const result = rank('falco');
    expect(result.indexOf('Falco')).toBeLessThan(result.indexOf('Captain Falcon'));
  });

  test('empty query returns items unchanged', () => {
    expect(rank('')).toEqual(chars.map(c => c.name));
  });

  test('keeps all items', () => {
    expect(rank('zzz')).toHaveLength(chars.length);
  });
});

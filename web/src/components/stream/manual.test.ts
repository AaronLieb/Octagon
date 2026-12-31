import { GameResult } from '../../types';
import { mergeManual, withEntered } from './manual';

const watched: GameResult[] = [
  { winner: 1, p1Char: 'Mario', p2Char: 'Fox', p1Stocks: 2 },
  { winner: 2, p1Char: 'Mario', p2Char: 'Fox', p2Stocks: 1 },
];

test.each([
  ['nothing by hand', [], watched],
  ['the same winner keeps the watcher\'s stocks', [{ game: 1, winner: 1 as const }], watched],
  ['another winner drops the stocks', [{ game: 2, winner: 1 as const }],
    [watched[0], { winner: 1, p1Char: 'Mario', p2Char: 'Fox', p1Stocks: undefined, p2Stocks: undefined }]],
  ['one character', [{ game: 2, p2Char: 'Falco' }], [watched[0], { ...watched[1], p2Char: 'Falco' }]],
  ['a game the watcher hasn\'t seen', [{ game: 3, winner: 2 as const, p1Char: 'Luigi' }],
    [...watched, { winner: 2, p1Char: 'Luigi', p2Char: '', p1Stocks: undefined, p2Stocks: undefined }]],
  ['characters for a game not played yet wait', [{ game: 3, p1Char: 'Luigi' }], watched],
  ['a game after a gap waits', [{ game: 4, winner: 1 as const }], watched],
])('merges %s as the API does', (_, entered, want) => {
  expect(mergeManual(watched, entered)).toEqual(want);
});

test('withEntered changes one game and drops what is left empty', () => {
  const entered = withEntered([{ game: 2, p1Char: 'Mario' }], 1, { winner: 2, p1Stocks: 0, p2Stocks: 1 });
  expect(entered).toEqual([{ game: 1, winner: 2, p1Stocks: 0, p2Stocks: 1 }, { game: 2, p1Char: 'Mario' }]);
  expect(withEntered(entered, 1, { winner: 0 })).toEqual([{ game: 2, p1Char: 'Mario' }]);
  expect(withEntered(entered, 2, { p1Char: '', p2Char: 'Fox' })).toEqual([entered[0], { game: 2, p2Char: 'Fox' }]);
  expect(withEntered(entered, 2, { p1Char: '' })).toEqual([entered[0]]);
});

import { Top8Player, Top8Response } from '../../types';
import { tweetText, tweetUrl } from './tweet';

const player = (placement: number, tag: string): Top8Player => ({ id: tag, placement, tag, sponsor: 'SEA', characters: [] });
const data = (redemption: Top8Player[]): Top8Response => ({
  name: 'Octagon #194', slug: 'tournament/octagon-194', entrants: 33, finished: true, redemption,
  top8: [player(1, 'Clune'), player(2, 'Grandma'), player(3, 'Fire'), player(4, 'Raf'), player(5, 'Zeb'), player(5, 'Arp'), player(7, 'Ais'), player(7, 'Gummy')],
});

test('congratulates the top 8 by placement, then redemption’s winner, without sponsors', () => {
  expect(tweetText(data([player(2, 'zzz'), player(1, 'PlupFan'), player(3, 'Cab')]))).toBe(
    'Congratulations to the top 8 of Octagon #194!\n\n'
    + '1st Clune\n2nd Grandma\n3rd Fire\n4th Raf\n5th Zeb\n5th Arp\n7th Ais\n7th Gummy\n\n'
    + 'Redemption winner: PlupFan',
  );
});

test('leaves redemption out when it has no winner', () => {
  expect(tweetText(data([]))).toMatch(/7th Gummy$/);
});

test('opens X’s composer with the text', () => {
  expect(tweetUrl('Top 8 #194 & more')).toBe('https://x.com/intent/post?text=Top+8+%23194+%26+more');
});

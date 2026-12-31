import { GameResult, ManualGame } from '../../types';

/** What a TO can enter by hand for a game: 0 or '' gives it back to the watcher. */
export type ManualChange = Partial<Omit<ManualGame, 'game' | 'winner'>> & { winner?: ManualGame['winner'] | 0 };

/**
 * The games entered by hand over the watched ones, as the API merges them
 * (api/server/manual.go): a result replaces the winner and stocks together,
 * each character on its own. Stops at a game no one has a winner for.
 */
export function mergeManual(watched: GameResult[], entered: ManualGame[]): GameResult[] {
  const byGame = new Map(entered.map(m => [m.game, m]));
  const last = Math.max(watched.length, ...entered.filter(m => m.winner).map(m => m.game));
  const out: GameResult[] = [];
  for (let n = 1; n <= last; n++) {
    const m = byGame.get(n);
    let g: GameResult | undefined = watched[n - 1] && { ...watched[n - 1] };
    if (m?.winner && (!g || m.winner !== g.winner || m.p1Stocks || m.p2Stocks)) {
      g = { p1Char: g?.p1Char ?? '', p2Char: g?.p2Char ?? '', winner: m.winner, p1Stocks: m.p1Stocks, p2Stocks: m.p2Stocks };
    }
    if (!g) break;
    if (m?.p1Char) g.p1Char = m.p1Char;
    if (m?.p2Char) g.p2Char = m.p2Char;
    out.push(g);
  }
  return out;
}

const isEmpty = (m: ManualGame) => !m.winner && !m.p1Stocks && !m.p2Stocks && !m.p1Char && !m.p2Char;

/** The games entered by hand with game n changed; a game left with nothing entered goes. */
export function withEntered(entered: ManualGame[], n: number, change: ManualChange): ManualGame[] {
  const changed = { ...entered.find(m => m.game === n), ...change, game: n } as ManualGame;
  if (!changed.winner) {
    delete changed.winner;
    delete changed.p1Stocks;
    delete changed.p2Stocks;
  }
  for (const field of ['p1Char', 'p2Char'] as const) if (!changed[field]) delete changed[field];
  return [...entered.filter(m => m.game !== n), ...(isEmpty(changed) ? [] : [changed])].sort((a, b) => a.game - b.game);
}

import React from 'react';
import { COMPLETED, GameResult, IN_PROGRESS, Set, WatcherStatus } from '../../types';
import { MoreMenu } from '../common/MoreMenu';
import { scoreProblem } from '../report/SetReporter';
import { Stocks } from './Stocks';
import { clock, useNow } from './time';

interface Props {
  set: Set | null;
  games: GameResult[];
  /** Entrant 1 plays on the right of the screen. */
  swapped: boolean;
  watcher: WatcherStatus | null;
  /** The game whose report is open, 0 for none. */
  reporting: number;
  onSwap: (set: Set, swapped: boolean) => void;
  onBestOf: (set: Set, bestOf: BestOf) => void;
  onFinish: (set: Set) => void;
  onRemove: (set: Set) => void;
  /** Opens the report by hand at a game, counted from 1. */
  onReport: (game: number) => void;
  /** The set has just finished: it is shown as it ended, with nothing to change. */
  ended?: boolean;
}

type BestOf = 3 | 5;
const CALLED = 6;

/** A set the API sends without its length is taken as a best of 5, as the watcher takes it. */
const bestOfSet = (set: Set): BestOf => (set.bestOf === 3 ? 3 : 5);

const decided = (games: GameResult[], toWin: number) =>
  games.filter(g => g.winner === 1).length >= toWin || games.filter(g => g.winner === 2).length >= toWin;

/** The menu item that reports the set at its score, for a set played as a best of 3. */
function finishItem(set: Set, games: GameResult[], onFinish: (set: Set) => void) {
  const wins = [games.filter(g => g.winner === 1).length, games.filter(g => g.winner === 2).length];
  if (games.length === 0 || scoreProblem(games)) {
    return { label: `Finish set (${wins[0]} – ${wins[1]}: someone needs 2 or 3 wins)`, disabled: true, onSelect: () => {} };
  }
  const [winner, high, low] = wins[0] > wins[1] ? [set.player1.name, wins[0], wins[1]] : [set.player2.name, wins[1], wins[0]];
  return { label: `Finish set: ${winner} wins ${high} – ${low}`, onSelect: () => onFinish(set) };
}

/** The set being played on stream, or next to be: the one the watcher reports. */
export function OnStream({ set, games, swapped, watcher, reporting, onSwap, onBestOf, onFinish, onRemove, onReport, ended }: Props) {
  const now = useNow();
  if (!set) {
    return (
      <section className="on-stream empty-card" aria-label="On stream">
        <h2>On stream</h2>
        <p>Nothing is on this stream.</p>
      </section>
    );
  }

  const [left, right] = swapped ? [set.player2, set.player1] : [set.player1, set.player2];
  const wins = [games.filter(g => g.winner === 1).length, games.filter(g => g.winner === 2).length];
  const [leftWins, rightWins] = swapped ? [wins[1], wins[0]] : wins;
  const done = set.state === COMPLETED;
  const started = set.state === IN_PROGRESS || done;
  // What the watcher sees of this set; nothing if it's on another, or it's over.
  const mine = watcher && watcher.setId === set.id && !done ? watcher : null;
  // The game being played: the left of the screen, then the right.
  const live = mine?.playing ? mine : null;
  const bestOf = bestOfSet(set);
  const toWin = (bestOf + 1) / 2;
  const onFor = set.startedAt ? Math.floor((now - Date.parse(set.startedAt)) / 60_000) : null;

  return (
    <section className="on-stream" aria-label="On stream">
      <div className="on-stream-top">
        {done ? (
          <span className="final-pill">FINAL</span>
        ) : started ? (
          <span className="live-pill"><span className="live-dot" aria-hidden="true" />LIVE</span>
        ) : (
          <span className="state-pill">{set.state === CALLED ? 'Called' : 'Up next'}</span>
        )}
        <span className="on-stream-round">
          {set.isRedemption && <span className="tag redemption">Redemption</span>}
          {set.sideBracket && <span className="tag side" title={set.sideBracket}>{set.sideBracket}</span>}
          {set.pool && <span className="tag pool">{set.pool}</span>}
          {set.round}
        </span>
        {ended ? (
          <span className="muted">Best of {bestOf}</span>
        ) : (
          <div className="segmented best-of" role="group" aria-label="Best of">
            {([3, 5] as const).map(n => (
              <button
                key={n}
                type="button"
                className={`btn btn-secondary ${n === bestOf ? 'chosen' : ''}`}
                aria-pressed={n === bestOf}
                title={`Best of ${n}: the watcher reports the set once someone wins ${(n + 1) / 2}`}
                onClick={() => n !== bestOf && onBestOf(set, n)}
              >
                Bo{n}
              </button>
            ))}
          </div>
        )}
        {onFor !== null && onFor >= 0 && !done && <span className="muted">· on for {onFor} min</span>}
        {!ended && <span className="on-stream-menu">
          <MoreMenu
            label={`More for ${set.player1.name} vs ${set.player2.name}`}
            items={[
              ...(started ? [finishItem(set, games, onFinish)] : []),
              { label: 'Take off stream', danger: true, onSelect: () => onRemove(set) },
            ]}
          />
        </span>}
      </div>

      <div className="scoreboard">
        <Side side="left" name={left.name} live={live} />
        <div className="scoreboard-score">
          <span className="score-big" title="Games won, as saved on start.gg">
            {started ? <>{leftWins}<span className="score-dash">–</span>{rightWins}</> : 'vs'}
          </span>
          {caption(games, toWin, mine) && <span className="score-caption">{caption(games, toWin, mine)}</span>}
        </div>
        <Side side="right" name={right.name} live={live} />
      </div>

      {!ended && <div className="scoreboard-swap">
        <button type="button" className="btn btn-secondary" onClick={() => onSwap(set, !swapped)} title="The players are on the other sides of the screen">
          ⇄ Swap sides
        </button>
      </div>}

      <ol className="game-cards" aria-label="Games">
        {Array.from({ length: Math.max(bestOf, games.length) }, (_, i) => (
          <GameCard key={i} n={i + 1} set={set} games={games} toWin={toWin} watcher={mine} now={now} chosen={reporting === i + 1} onReport={ended ? undefined : onReport} />
        ))}
      </ol>
      {!ended && <p className="game-cards-hint">Click a game to report or correct the set by hand.</p>}
    </section>
  );
}

/** Under the score: the game in play, or the one waiting on a TO. */
function caption(games: GameResult[], toWin: number, watcher: WatcherStatus | null) {
  const next = games.length + 1;
  if (decided(games, toWin)) return 'Set decided';
  if (watcher?.unsure === next) return `Game ${next} not reported`;
  if (watcher?.playing) return `Game ${next} in play`;
  return '';
}

function Side({ side, name, live }: { side: 'left' | 'right'; name: string; live: WatcherStatus | null }) {
  const i = side === 'left' ? 0 : 1;
  const character = live?.characters?.[i] ?? '';
  const percent = live?.percents?.[i] ?? -1;
  return (
    <div className={`side ${side}`}>
      <span className="side-label">{side === 'left' ? 'Left' : 'Right'}</span>
      <span className="side-name" title={`On the ${side} of the screen`}>{name}</span>
      {live && (
        <div className="side-live">
          <Stocks character={character} count={live.stocks[i]} label={name} size={26} />
          <span className="side-percent" aria-label={`${name}: ${percent >= 0 ? `${percent}%` : 'percent not shown'}`}>
            {percent >= 0 ? percent : '–'}<span className="side-percent-sign">%</span>
          </span>
        </div>
      )}
      {character && <span className="side-character">{character}</span>}
    </div>
  );
}

interface GameCardProps {
  n: number;
  set: Set;
  games: GameResult[];
  /** The wins that decide the set. */
  toWin: number;
  watcher: WatcherStatus | null;
  now: number;
  chosen: boolean;
  /** Opens the report by hand at the game; without it, the game is only shown. */
  onReport?: (game: number) => void;
}

function GameCard({ n, set, games, toWin, watcher, now, chosen, onReport }: GameCardProps) {
  const game = games[n - 1];
  const over = decided(games, toWin);
  const next = n === games.length + 1 && !over;
  const length = watcher?.lengths?.[n - 1];

  if (game && !onReport) {
    const winner = game.winner === 1 ? set.player1.name : set.player2.name;
    const stocks = game.winner === 1 ? game.p1Stocks ?? 0 : game.p2Stocks ?? 0;
    const char = game.winner === 1 ? game.p1Char : game.p2Char;
    return (
      <li className="game-card won">
        <span className="game-card-top"><span>Game {n}</span>{length ? <span>{clock(length)}</span> : null}</span>
        <span className="game-card-winner">{winner}</span>
        <span className="game-card-stocks">
          {stocks > 0 ? <Stocks character={char} count={stocks} label={winner} /> : <span className="stock-unknown" title="The stocks left aren't known">?</span>}
        </span>
      </li>
    );
  }

  if (!onReport) {
    return (
      <li className="game-card later">
        <span className="game-card-top"><span>Game {n}</span></span>
        <span className="game-card-note">Not needed</span>
      </li>
    );
  }

  if (game) {
    const winner = game.winner === 1
      ? { name: set.player1.name, char: game.p1Char, stocks: game.p1Stocks ?? 0 }
      : { name: set.player2.name, char: game.p2Char, stocks: game.p2Stocks ?? 0 };
    const loser = game.winner === 1
      ? { name: set.player2.name, stocks: game.p2Stocks ?? 0 }
      : { name: set.player1.name, stocks: game.p1Stocks ?? 0 };
    return (
      <li>
        <button type="button" className={`game-card won ${chosen ? 'chosen' : ''}`} onClick={() => onReport(n)} aria-label={`Game ${n}: ${winner.name} won. Correct it`}>
          <span className="game-card-top"><span>Game {n}</span>{length ? <span>{clock(length)}</span> : null}</span>
          <span className="game-card-winner">{winner.name}</span>
          <span className="game-card-stocks">
            {winner.stocks > 0 ? (
              <Stocks character={winner.char} count={winner.stocks} label={winner.name} />
            ) : (
              <span className="stock-unknown" title="The stocks left aren't known">?</span>
            )}
            {/* On time, the loser can have stocks left too. */}
            {loser.stocks > 0 && <span className="game-card-note">on time, to {loser.stocks}</span>}
          </span>
        </button>
      </li>
    );
  }

  if (next && watcher?.unsure === n) {
    return (
      <li>
        <button type="button" className={`game-card unsure ${chosen ? 'chosen' : ''}`} onClick={() => onReport(n)} aria-label={`Game ${n}: not reported, the watcher isn't sure. Report it`}>
          <span className="game-card-top"><span>Game {n}</span></span>
          <span className="game-card-winner">Not reported</span>
          <span className="game-card-stocks"><span className="stock-unknown">?</span>Watcher unsure</span>
          <span className="game-card-action">Click to report</span>
        </button>
      </li>
    );
  }

  if (next && watcher?.playing) {
    const elapsed = watcher.started ? Math.max(0, Math.floor((now - Date.parse(watcher.started)) / 1000)) : 0;
    const [l, r] = watcher.stocks;
    return (
      <li>
        <button type="button" className={`game-card playing ${chosen ? 'chosen' : ''}`} onClick={() => onReport(n)} aria-label={`Game ${n}: in play. Report it`}>
          <span className="game-card-top"><span>Game {n}</span>{watcher.started && <span>{clock(elapsed)}</span>}</span>
          <span className="game-card-winner">In play</span>
          <span className="game-card-note">{l} stock{l === 1 ? '' : 's'} to {r}</span>
          <span className="game-card-action">Watching</span>
        </button>
      </li>
    );
  }

  if (next) {
    return (
      <li>
        <button type="button" className={`game-card next ${chosen ? 'chosen' : ''}`} onClick={() => onReport(n)} aria-label={`Game ${n}: not played yet. Report it`}>
          <span className="game-card-top"><span>Game {n}</span></span>
          <span className="game-card-winner muted">Next</span>
        </button>
      </li>
    );
  }

  return (
    <li className="game-card later">
      <span className="game-card-top"><span>Game {n}</span></span>
      <span className="game-card-note">{over ? 'Not needed' : 'If needed'}</span>
    </li>
  );
}

import React from 'react';
import { GameResult, IN_PROGRESS, Set, WatcherStatus } from '../../types';
import { MoreMenu } from '../common/MoreMenu';
import { scoreProblem } from '../report/SetReporter';
import { Stocks } from './Stocks';

interface Props {
  set: Set | null;
  /** The games saved on the set so far. */
  games: GameResult[];
  /** Entrant 1 plays on the right of the screen. */
  swapped: boolean;
  watcher: WatcherStatus | null;
  onSwap: (set: Set, swapped: boolean) => void;
  onFinish: (set: Set) => void;
  onRemove: (set: Set) => void;
}

const CALLED = 6;

function stateLabel(set: Set) {
  if (set.state === IN_PROGRESS) return 'Playing';
  if (set.state === CALLED) return 'Called';
  return 'Up next';
}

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
export function OnStream({ set, games, swapped, watcher, onSwap, onFinish, onRemove }: Props) {
  if (!set) {
    return (
      <section className="on-stream empty-card" aria-label="On stream">
        <h2>On stream</h2>
        <p>Nothing is on this stream. Queue a set below.</p>
        <WatcherLine watcher={watcher} set={null} />
      </section>
    );
  }

  const [left, right] = swapped ? [set.player2, set.player1] : [set.player1, set.player2];
  const wins = [games.filter(g => g.winner === 1).length, games.filter(g => g.winner === 2).length];
  const [leftWins, rightWins] = swapped ? [wins[1], wins[0]] : wins;
  const started = set.state === IN_PROGRESS;
  // The game being played, as the watcher sees it: the left of the screen, then the right.
  const live = watcher?.playing && watcher.setId === set.id ? watcher : null;

  return (
    <section className="on-stream" aria-label="On stream">
      <div className="on-stream-top">
        <span className={`on-stream-state ${started ? 'live' : ''}`}>{stateLabel(set)}</span>
        <span className="on-stream-round">
          {set.isRedemption && <span className="tag redemption">Redemption</span>}
          {set.pool && <span className="tag pool">{set.pool}</span>}
          {set.round}
        </span>
        <span className="on-stream-menu">
          <MoreMenu
            label={`More for ${set.player1.name} vs ${set.player2.name}`}
            items={[
              ...(started ? [finishItem(set, games, onFinish)] : []),
              { label: 'Take off stream', danger: true, onSelect: () => onRemove(set) },
            ]}
          />
        </span>
      </div>

      <div className="on-stream-players">
        <div className="side left">
          <span className="side-label">Left</span>
          <span className="side-name" title="On the left of the screen">{left.name}</span>
          {live && <Stocks character={live.characters?.[0] ?? ''} count={live.stocks[0]} label={left.name} />}
        </div>
        <span className="on-stream-score" title="Games won, as saved on start.gg">
          {started ? `${leftWins} – ${rightWins}` : 'vs'}
        </span>
        <div className="side right">
          <span className="side-label">Right</span>
          <span className="side-name" title="On the right of the screen">{right.name}</span>
          {live && <Stocks character={live.characters?.[1] ?? ''} count={live.stocks[1]} label={right.name} />}
        </div>
      </div>

      {games.length > 0 && (
        <ol className="on-stream-games" aria-label="Games">
          {games.map((g, i) => {
            const [winner, loser] = g.winner === 1
              ? [{ name: set.player1.name, char: g.p1Char, stocks: g.p1Stocks }, { name: set.player2.name, char: g.p2Char, stocks: g.p2Stocks }]
              : [{ name: set.player2.name, char: g.p2Char, stocks: g.p2Stocks }, { name: set.player1.name, char: g.p1Char, stocks: g.p1Stocks }];
            return (
              <li key={i}>
                <span className="game-number">Game {i + 1}</span>
                <span className="game-winner">{winner.name}</span>
                {winner.stocks ? <Stocks character={winner.char} count={winner.stocks} label={winner.name} /> : null}
                {/* On time, the loser can have stocks left too. */}
                {loser.stocks ? <span className="game-loser">{loser.name} <Stocks character={loser.char} count={loser.stocks} label={loser.name} /></span> : null}
              </li>
            );
          })}
        </ol>
      )}

      <div className="on-stream-actions">
        <button type="button" className="btn btn-secondary" onClick={() => onSwap(set, !swapped)} title="The players are on the other sides of the screen">
          ⇄ Swap sides
        </button>
        <WatcherLine watcher={watcher} set={set} />
      </div>
    </section>
  );
}

/** What the stream watcher is doing, if one is running. */
function WatcherLine({ watcher, set }: { watcher: WatcherStatus | null; set: Set | null }) {
  if (!watcher) {
    return <p className="watcher-line muted">No stream watcher is running: report this stream's sets by hand.</p>;
  }
  const games = watcher.games ?? [];
  let doing = 'Watching, between games';
  if (watcher.playing) doing = `Watching game ${games.length + 1}: ${watcher.stocks[0]} – ${watcher.stocks[1]} stocks`;
  else if (set && watcher.setId !== set.id && watcher.setId !== 0) doing = 'Watching: it moves to this set when its next game starts';
  return (
    <div className="watcher-line">
      <span><span className="watcher-dot" aria-hidden="true" />{doing}</span>
      {watcher.problem && <span className="watcher-problem" role="status">{watcher.problem}</span>}
    </div>
  );
}

import React from 'react';
import { IN_PROGRESS, StreamSet, WatcherStatus } from '../../types';
import { MoreMenu } from '../common/MoreMenu';
import { BestOf } from './BestOf';

interface Props {
  set: StreamSet | null;
  /** Entrant 1 plays on the right of the screen. */
  swapped: boolean;
  watcher: WatcherStatus | null;
  onSwap: (set: StreamSet, swapped: boolean) => void;
  onBestOf: (set: StreamSet, bestOf: number) => void;
  onRemove: (set: StreamSet) => void;
}

const CALLED = 6;

function stateLabel(set: StreamSet) {
  if (set.state === IN_PROGRESS) return 'Playing';
  if (set.state === CALLED) return 'Called';
  return 'Up next';
}

/** The set being played on stream, or next to be: the one the watcher reports. */
export function OnStream({ set, swapped, watcher, onSwap, onBestOf, onRemove }: Props) {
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
  const watching = watcher?.setId === set.id ? watcher : null;
  const games = watching?.games ?? [];
  const wins = [games.filter(g => g === 1).length, games.filter(g => g === 2).length];
  const [leftWins, rightWins] = swapped ? [wins[1], wins[0]] : wins;

  return (
    <section className="on-stream" aria-label="On stream">
      <div className="on-stream-top">
        <span className={`on-stream-state ${set.state === IN_PROGRESS ? 'live' : ''}`}>{stateLabel(set)}</span>
        <span className="on-stream-round">
          {set.isRedemption && <span className="tag redemption">Redemption</span>}
          {set.pool && <span className="tag pool">{set.pool}</span>}
          {set.round}
        </span>
        <BestOf set={set} onChange={onBestOf} />
        <MoreMenu label={`More for ${set.player1.name} vs ${set.player2.name}`} items={[{ label: 'Take off stream', danger: true, onSelect: () => onRemove(set) }]} />
      </div>

      <div className="on-stream-players">
        <div className="side left">
          <span className="side-label">Left</span>
          <span className="side-name" title="On the left of the screen">{left.name}</span>
        </div>
        <span className="on-stream-score" title="Games won, as the watcher saw them">
          {watching ? `${leftWins} – ${rightWins}` : 'vs'}
        </span>
        <div className="side right">
          <span className="side-label">Right</span>
          <span className="side-name" title="On the right of the screen">{right.name}</span>
        </div>
      </div>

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
function WatcherLine({ watcher, set }: { watcher: WatcherStatus | null; set: StreamSet | null }) {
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

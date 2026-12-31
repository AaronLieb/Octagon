import React from 'react';
import { FutureSet, FutureSlot } from '../../types';
import { MoreMenu } from '../common/MoreMenu';
import { Round } from './Round';

const sideName = (slot: FutureSlot) => slot.player?.name ?? slot.source ?? 'To be decided';

/** Like "Alice vs Winner of Carl vs Dan". */
export const futureLabel = (set: FutureSet) => `${sideName(set.slots[0])} vs ${sideName(set.slots[1])}`;

export const futureMatches = (set: FutureSet, words: string[]) =>
  words.length > 0 && words.every(w => `${futureLabel(set)} ${set.round}`.toLowerCase().includes(w));

function Side({ slot }: { slot: FutureSlot }) {
  return slot.player ? <>{slot.player.name}</> : <span className="queue-tbd">{sideName(slot)}</span>;
}

export function FuturePlayers({ set }: { set: FutureSet }) {
  return (
    <span className="queue-players">
      <Side slot={set.slots[0]} /> <span className="vs">vs</span> <Side slot={set.slots[1]} />
    </span>
  );
}

/** The sets on a stream still waiting on a player, after the ones ready to play. */
export function FutureCards({ sets, first, onRemove }: { sets: FutureSet[]; first: number; onRemove: (set: FutureSet) => void }) {
  if (sets.length === 0) return null;
  return (
    <ol className="queue-cards future-cards" aria-label="Waiting on players">
      {sets.map((set, i) => (
        <li key={set.id} className="queue-card future-card">
          <div className="queue-card-top">
            <Round set={set} n={first + i} />
            <MoreMenu label={`More for ${futureLabel(set)}`} items={[{ label: 'Take off stream', danger: true, onSelect: () => onRemove(set) }]} />
          </div>
          <FuturePlayers set={set} />
          <span className="queue-ready plain">
            {set.planned ? 'Goes on stream once both players are in' : 'Waiting on players'}
          </span>
        </li>
      ))}
    </ol>
  );
}

/** Search results for sets waiting on a player, to queue ahead of time. */
export function FutureResults({ sets, onQueue }: { sets: FutureSet[]; onQueue: (set: FutureSet) => void }) {
  return (
    <>
      {sets.map(set => (
        <li key={`future-${set.id}`} className="queue-result">
          <div className="queue-result-text">
            <FuturePlayers set={set} />
            <span className="queue-result-sub">
              <Round set={set} />
              <span className="tag">Waiting on players</span>
              {set.stream && <span className="tag stream">{set.stream.name}</span>}
            </span>
          </div>
          <button type="button" className="btn btn-secondary" onClick={() => onQueue(set)}>
            {set.stream ? 'Move here' : 'Queue'}
          </button>
        </li>
      ))}
    </>
  );
}

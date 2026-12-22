import React, { useState } from 'react';
import { Stream, StreamSet } from '../../types';
import { MoreMenu } from '../common/MoreMenu';
import { BestOf } from './BestOf';

interface Props {
  stream: Stream;
  queue: StreamSet[];
  /** The other sets not finished, to queue. */
  sets: StreamSet[];
  onQueue: (set: StreamSet) => void;
  onRemove: (set: StreamSet) => void;
  onBestOf: (set: StreamSet, bestOf: number) => void;
}

const players = (set: StreamSet) => `${set.player1.name} vs ${set.player2.name}`;

function Round({ set }: { set: StreamSet }) {
  return (
    <span className="queue-round">
      {set.isRedemption && <span className="tag redemption">Redemption</span>}
      {set.pool && <span className="tag pool">{set.pool}</span>}
      {set.round}
    </span>
  );
}

/** The sets queued on the stream after the one on it, and the sets that could be. */
export function Queue({ stream, queue, sets, onQueue, onRemove, onBestOf }: Props) {
  const [search, setSearch] = useState('');
  const words = search.toLowerCase().split(/\s+/).filter(Boolean);
  const shown = sets.filter(s => words.every(w => players(s).toLowerCase().includes(w)));

  return (
    <>
      <section className="stream-section" aria-label="Queue">
        <h2>Queue <span className="count">{queue.length}</span></h2>
        {queue.length === 0 ? (
          <p className="stream-empty">Nothing else is queued on {stream.name}.</p>
        ) : (
          <ol className="queue-list">
            {queue.map(set => (
              <li key={set.id} className="queue-row">
                <span className="queue-players">{players(set)}</span>
                <Round set={set} />
                <BestOf set={set} onChange={onBestOf} />
                <MoreMenu label={`More for ${players(set)}`} items={[{ label: 'Take off stream', danger: true, onSelect: () => onRemove(set) }]} />
              </li>
            ))}
          </ol>
        )}
      </section>

      <section className="stream-section" aria-label="Add to queue">
        <h2>Add to queue</h2>
        <input
          className="input queue-search"
          type="search"
          placeholder="Search players"
          aria-label="Search players"
          value={search}
          onChange={e => setSearch(e.target.value)}
        />
        {shown.length === 0 ? (
          <p className="stream-empty">{sets.length === 0 ? 'Every set not finished is on this stream.' : 'No set matches.'}</p>
        ) : (
          <ul className="queue-list">
            {shown.map(set => (
              <li key={set.id} className="queue-row">
                <span className="queue-players">{players(set)}</span>
                <Round set={set} />
                {set.stream && <span className="tag stream">{set.stream.name}</span>}
                <button type="button" className="btn btn-secondary queue-add" onClick={() => onQueue(set)}>
                  {set.stream ? 'Move here' : 'Queue'}
                </button>
              </li>
            ))}
          </ul>
        )}
      </section>
    </>
  );
}

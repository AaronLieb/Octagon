import React, { useState } from 'react';
import { FutureSet, IN_PROGRESS, Set, Stream } from '../../types';
import { MoreMenu } from '../common/MoreMenu';
import { FutureCards, FutureResults, futureMatches } from './FutureSets';
import { Round } from './Round';

interface Props {
  stream: Stream;
  queue: Set[];
  sets: Set[];
  /** The set on stream, whose players are busy. */
  current: Set | null;
  now: number;
  onQueue: (set: Set) => void;
  onRemove: (set: Set) => void;
  /** Sets still waiting on a player, on any stream or none. */
  future: FutureSet[];
  onQueueFuture: (set: FutureSet) => void;
  onRemoveFuture: (set: FutureSet) => void;
}

const CALLED = 6;
const players = (set: Set) => `${set.player1.name} vs ${set.player2.name}`;

/** Whether a queued set can start: a player still in another set holds it up. */
function readiness(set: Set, playing: Set[], now: number): { tone: 'ok' | 'warn' | 'plain'; text: string } {
  for (const other of playing) {
    if (other.id === set.id) continue;
    const ids = [other.player1.id, other.player2.id];
    const busy = [set.player1, set.player2].find(p => ids.includes(p.id));
    if (!busy) continue;
    const mins = other.startedAt ? Math.floor((now - Date.parse(other.startedAt)) / 60_000) : null;
    const where = other.stream ? `on ${other.stream.name}` : other.round;
    return { tone: 'warn', text: `${busy.name} is playing ${where}${mins !== null && mins >= 0 ? `, ${mins} min in` : ''}` };
  }
  if (set.state === IN_PROGRESS) return { tone: 'ok', text: 'Playing' };
  if (set.state === CALLED) return { tone: 'ok', text: 'Called' };
  return { tone: 'ok', text: 'Ready: both free' };
}

export function Queue({ stream, queue, sets, current, now, onQueue, onRemove, future, onQueueFuture, onRemoveFuture }: Props) {
  const [search, setSearch] = useState('');
  const words = search.toLowerCase().split(/\s+/).filter(Boolean);
  const shown = words.length === 0 ? [] : sets.filter(s => words.every(w => `${players(s)} ${s.round}`.toLowerCase().includes(w)));
  const later = future.filter(s => s.stream?.id === stream.id);
  const shownFuture = future.filter(s => s.stream?.id !== stream.id && futureMatches(s, words));
  const playing = [...(current ? [current] : []), ...sets, ...queue].filter(s => s.state === IN_PROGRESS);

  return (
    <section className="stream-card queue" aria-label="Queue">
      <h2>
        Up next <span className="count">{queue.length === 0 ? 'nothing queued' : `${queue.length} queued`}{later.length > 0 && `, ${later.length} waiting on players`}</span>
      </h2>
      {queue.length === 0 && later.length === 0 ? (
        <p className="stream-empty">Nothing else is queued on {stream.name}.</p>
      ) : (
        <ol className="queue-cards">
          {queue.map((set, i) => {
            const ready = readiness(set, playing, now);
            return (
              <li key={set.id} className="queue-card">
                <div className="queue-card-top">
                  <Round set={set} n={i + 1} />
                  <MoreMenu label={`More for ${players(set)}`} items={[{ label: 'Take off stream', danger: true, onSelect: () => onRemove(set) }]} />
                </div>
                <span className="queue-players">{set.player1.name} <span className="vs">vs</span> {set.player2.name}</span>
                <span className={`queue-ready ${ready.tone}`}>{ready.text}</span>
              </li>
            );
          })}
        </ol>
      )}
      <FutureCards sets={later} first={queue.length + 1} onRemove={onRemoveFuture} />

      <div className="queue-add" role="region" aria-label="Add to queue">
        <label htmlFor="queue-search" className="field-label">Add to the queue</label>
        <input
          id="queue-search"
          className="input queue-search"
          type="search"
          placeholder="Find a player or round"
          value={search}
          onChange={e => setSearch(e.target.value)}
        />
        {words.length > 0 && (shown.length === 0 && shownFuture.length === 0 ? (
          <p className="stream-empty">{sets.length === 0 ? 'Every set not finished is on this stream.' : 'No set matches.'}</p>
        ) : (
          <ul className="queue-results">
            {shown.map(set => (
              <li key={set.id} className="queue-result">
                <div className="queue-result-text">
                  <span className="queue-players">{players(set)}</span>
                  <span className="queue-result-sub">
                    <Round set={set} />
                    {set.stream && <span className="tag stream">{set.stream.name}</span>}
                  </span>
                </div>
                <button type="button" className="btn btn-secondary" onClick={() => onQueue(set)}>
                  {set.stream ? 'Move here' : 'Queue'}
                </button>
              </li>
            ))}
            <FutureResults sets={shownFuture} onQueue={onQueueFuture} />
          </ul>
        ))}
      </div>
    </section>
  );
}

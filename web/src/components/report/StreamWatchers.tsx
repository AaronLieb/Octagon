import React, { useState } from 'react';
import { Set, Stream } from '../../types';
import { errorMessage, post } from '../../utils/api';
import { usePolling } from '../../utils/usePolling';
import './StreamWatchers.css';

/** What a stream watcher (`octagon stream watch`) sees. */
export interface WatcherStatus {
  streamId: number;
  /** The set it is reporting, 0 for none. */
  setId: number;
  /** Entrant 1 plays on the right of the screen. */
  swapped: boolean;
  playing: boolean;
  /** Stocks in the game being played: the left of the screen, then the right. */
  stocks: [number, number];
  /** Winners of the games so far: 1 or 2, for entrant 1 or 2. */
  games: number[] | null;
  /** Why it has stopped reporting the set, for a TO to finish. */
  problem?: string;
}

const POLL_MS = 3_000;

interface StreamWatchersProps {
  tournament: string;
  sets: Set[] | null;
  streams: Stream[];
}

/** The stream watchers running, each with the set it reports and a button to swap its players' sides. */
export function StreamWatchers({ tournament, sets, streams }: StreamWatchersProps) {
  const { value, refresh } = usePolling<{ watchers: WatcherStatus[] }>('/api/stream/watchers', tournament, POLL_MS);
  const watchers = value?.watchers ?? [];
  if (watchers.length === 0) return null;
  return (
    <section className="stream-watchers" aria-label="Stream watchers">
      {watchers.map(w => (
        <Watcher key={w.streamId} status={w} set={sets?.find(s => s.id === w.setId)} stream={streams.find(s => s.id === w.streamId)} onChange={refresh} />
      ))}
    </section>
  );
}

interface WatcherProps {
  status: WatcherStatus;
  set?: Set;
  stream?: Stream;
  onChange: () => void;
}

function Watcher({ status, set, stream, onChange }: WatcherProps) {
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const games = status.games ?? [];
  const wins = [games.filter(g => g === 1).length, games.filter(g => g === 2).length];
  const [left, right] = set ? (status.swapped ? [set.player2.name, set.player1.name] : [set.player1.name, set.player2.name]) : ['', ''];
  const [leftWins, rightWins] = status.swapped ? [wins[1], wins[0]] : wins;

  const swap = async () => {
    setBusy(true);
    setError('');
    try {
      await post('/api/stream/watchers/swap', { setId: status.setId, swapped: !status.swapped });
      onChange();
    } catch (err) {
      setError(`Couldn't swap: ${errorMessage(err)}`);
    }
    setBusy(false);
  };

  return (
    <div className="watcher">
      <span className="watcher-dot" aria-hidden="true" />
      <span className="watcher-stream">Watching {stream?.name ?? 'the stream'}</span>
      {status.setId !== 0 && set ? (
        <>
          <span className="watcher-sides">
            <span title="On the left of the screen">{left}</span>
            <span className="watcher-score" title="Games won">
              {leftWins} – {rightWins}
            </span>
            <span title="On the right of the screen">{right}</span>
          </span>
          {status.playing && (
            <span className="watcher-game">
              Game {games.length + 1}: {status.stocks[0]} – {status.stocks[1]} stocks
            </span>
          )}
          <button type="button" className="btn btn-secondary" onClick={swap} disabled={busy} title="The players are on the other sides of the screen">
            ⇄ Swap sides
          </button>
        </>
      ) : (
        !status.problem && <span className="watcher-idle">Waiting for a set on stream</span>
      )}
      {status.problem && <span className="watcher-problem">{status.problem}</span>}
      {error && <span className="watcher-problem">{error}</span>}
    </div>
  );
}

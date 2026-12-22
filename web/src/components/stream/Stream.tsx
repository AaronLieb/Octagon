import React, { useEffect, useState } from 'react';
import { StreamPage, StreamSet } from '../../types';
import { errorMessage, post } from '../../utils/api';
import { usePolling } from '../../utils/usePolling';
import { useTournament } from '../../utils/tournament';
import { Freshness } from '../common/Freshness';
import { ErrorMessage, LoadingSpinner } from '../common/LoadingError';
import { OnStream } from './OnStream';
import { Queue } from './Queue';
import { TwitchChat } from './TwitchChat';
import './Stream.css';

const REFRESH_MS = 3_000;
/** The stream last shown, by name: stream IDs change with each tournament. */
const STREAM_KEY = 'stream';

/** Everything about the tournament's streams: what's on, what's next, the watcher and the chat. */
export function Stream() {
  const [tournament] = useTournament();
  const [name, setName] = useState(() => localStorage.getItem(STREAM_KEY) ?? '');
  const [notice, setNotice] = useState('');
  const [streamId, setStreamId] = useState(0);
  const query = new URLSearchParams({ tournament });
  if (streamId) query.set('stream', String(streamId));
  const { value, error, updatedAt, refresh, update } = usePolling<StreamPage>(`/api/stream?${query}`, tournament, REFRESH_MS);

  // Show the stream picked last time, once the tournament's streams are known.
  const wanted = value?.streams.find(s => s.name === name);
  useEffect(() => {
    if (wanted && wanted.id !== streamId) setStreamId(wanted.id);
  }, [wanted, streamId]);
  useEffect(() => setStreamId(0), [tournament]);

  const pick = (id: number, streamName: string) => {
    localStorage.setItem(STREAM_KEY, streamName);
    setName(streamName);
    setStreamId(id);
  };

  /** Does something, then refreshes; says what went wrong if it fails. */
  const act = async (what: string, request: () => Promise<unknown>) => {
    setNotice('');
    try {
      await request();
    } catch (err) {
      setNotice(`${what}: ${errorMessage(err)}`);
    }
    refresh();
  };

  const putOn = (set: StreamSet, id: number) =>
    act(id ? "Couldn't queue the set" : "Couldn't take the set off stream", () =>
      post('/api/sets/stream', { setId: set.id, entrant1: set.entrant1, entrant2: set.entrant2, streamId: id }));

  const setBestOf = (set: StreamSet, bestOf: number) => {
    const change = (s: StreamSet) => (s.id === set.id ? { ...s, bestOf } : s);
    update(v => ({ ...v, current: v.current && change(v.current), queue: v.queue.map(change) }));
    act("Couldn't change the set's length", () => post('/api/stream/bestof', { setId: set.id, bestOf }));
  };

  const swap = (set: StreamSet, swapped: boolean) => {
    update(v => ({ ...v, swapped }));
    act("Couldn't swap the players", () => post('/api/stream/watchers/swap', { setId: set.id, swapped }));
  };

  const stream = value?.streams.find(s => s.id === value.streamId);
  return (
    <div className="page-container stream-page">
      <div className="stream-header">
        <h1>Stream</h1>
        <Freshness updatedAt={updatedAt} error={error} />
        {value && value.streams.length > 1 && (
          <div className="segmented" role="group" aria-label="Stream">
            {value.streams.map(s => (
              <button
                key={s.id}
                type="button"
                className={`btn btn-secondary ${s.id === value.streamId ? 'chosen' : ''}`}
                aria-pressed={s.id === value.streamId}
                onClick={() => pick(s.id, s.name)}
              >
                {s.name}
              </button>
            ))}
          </div>
        )}
      </div>

      {error && <ErrorMessage message={value ? `${error}. This may be out of date.` : error} />}
      {notice && <div className="stream-notice" role="alert">{notice}</div>}
      {value?.warning && <div className="stream-notice">{value.warning}</div>}
      {!value && !error && <LoadingSpinner />}

      {value && !stream && (
        <p className="stream-empty">This tournament has no streams on start.gg. Add one in its settings, under Streams.</p>
      )}

      {value && stream && (
        <div className="stream-layout">
          <div className="stream-main">
            <OnStream
              set={value.current}
              swapped={value.swapped}
              watcher={value.watcher}
              onSwap={swap}
              onBestOf={setBestOf}
              onRemove={set => putOn(set, 0)}
            />
            <Queue
              stream={stream}
              queue={value.queue}
              sets={value.sets}
              onQueue={set => putOn(set, stream.id)}
              onRemove={set => putOn(set, 0)}
              onBestOf={setBestOf}
            />
          </div>
          <TwitchChat stream={stream} />
        </div>
      )}
    </div>
  );
}

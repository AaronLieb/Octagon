import React, { useEffect, useRef, useState } from 'react';
import { AssignStreamRequest, BestOfRequest, ClearRequest, Clip, FinishRequest, FutureSet, FutureStreamRequest, FutureStreamResponse, ManualGame, ManualRequest, ManualResponse, PlayRequest, ReplayedRequest, Set, StreamPage, SwapRequest, WatcherStatus } from '../../types';
import { errorMessage, post } from '../../utils/api';
import { usePolling } from '../../utils/usePolling';
import { useTournament } from '../../utils/tournament';
import { Freshness } from '../common/Freshness';
import { ErrorMessage, LoadingSpinner } from '../common/LoadingError';
import { SetReporter } from '../report/SetReporter';
import { mergeManual } from './manual';
import { NeedsYou } from './NeedsYou';
import { OnStream } from './OnStream';
import { Queue } from './Queue';
import { Replays } from './Replays';
import { clock, useNow } from './time';
import { TwitchChat } from './TwitchChat';
import './Stream.css';
import { notify } from '../../utils/notifications';

const REFRESH_MS = 3_000;
/** The stream last shown, by name: stream IDs change with each tournament. */
const STREAM_KEY = 'stream';

export function Stream() {
  const [tournament] = useTournament();
  const [name, setName] = useState(() => localStorage.getItem(STREAM_KEY) ?? '');
  const [streamId, setStreamId] = useState(0);
  // The game whose report by hand is open, 0 for none.
  const [reporting, setReporting] = useState(0);
  const now = useNow();
  // The set that ended whose break a TO cut short, by ID.
  const [skipped, setSkipped] = useState(0);
  const query = new URLSearchParams({ tournament });
  if (streamId) query.set('stream', String(streamId));
  const { value, error, updatedAt, refresh, update } = usePolling<StreamPage>(`/api/stream?${query}`, tournament, REFRESH_MS);

  const wanted = value?.streams.find(s => s.name === name);
  useEffect(() => {
    if (wanted && wanted.id !== streamId) setStreamId(wanted.id);
  }, [wanted, streamId]);
  useEffect(() => setStreamId(0), [tournament]);
  // A report by hand is of the set on stream: close it when another comes on.
  const currentId = value?.current?.id;
  useEffect(() => setReporting(0), [currentId, streamId]);
  // It opens below the alerts: bring it into view.
  const reporter = useRef<HTMLElement>(null);
  const open = reporting > 0;
  useEffect(() => {
    if (open) reporter.current?.scrollIntoView?.({ behavior: 'smooth', block: 'nearest' });
  }, [open]);

  const pick = (id: number, streamName: string) => {
    localStorage.setItem(STREAM_KEY, streamName);
    setName(streamName);
    setStreamId(id);
  };

  const act = async (what: string, request: () => Promise<unknown>) => {
    try {
      await request();
    } catch (err) {
      notify('error', `${what}: ${errorMessage(err)}`);
    }
    refresh();
  };

  const putOn = (set: Set, id: number) =>
    act(id ? "Couldn't queue the set" : "Couldn't take the set off stream", () =>
      post('/api/sets/stream', { setId: set.id, entrant1: set.entrant1, entrant2: set.entrant2, streamId: id } satisfies AssignStreamRequest));

  const putFutureOn = (set: FutureSet, id: number) =>
    act(id ? "Couldn't queue the set" : "Couldn't take the set off stream", async () => {
      const answer = await post<FutureStreamResponse>('/api/sets/stream/future', { tournament, setId: set.id, streamId: id } satisfies FutureStreamRequest);
      if (answer?.planned) notify('info', answer.message);
    });

  const finish = (set: Set) =>
    act("Couldn't finish the set", () => post('/api/stream/finish', { setId: set.id, entrant1: set.entrant1, entrant2: set.entrant2 } satisfies FinishRequest));

  const swap = (set: Set, swapped: boolean) => {
    // A TO has said which way round they are: nothing left to check.
    update(v => ({ ...v, swapped, watcher: v.watcher && { ...v.watcher, checkSides: false } }));
    act("Couldn't swap the players", () => post('/api/stream/watchers/swap', { setId: set.id, swapped } satisfies SwapRequest));
  };

  const setBestOf = (set: Set, bestOf: 3 | 5) => {
    update(v => (v.current?.id === set.id ? { ...v, current: { ...v.current, bestOf } } : v));
    act("Couldn't change the set's length", () => post('/api/stream/watchers/bestof', { setId: set.id, bestOf } satisfies BestOfRequest));
  };

  const replayed = (set: Set, game: number) => {
    update(v => (v.watcher ? { ...v, watcher: { ...v.watcher, unsure: 0, problem: '' } } : v));
    act("Couldn't tell the watcher", () => post('/api/stream/watchers/replayed', { setId: set.id, game } satisfies ReplayedRequest));
  };

  /** Asks the watcher to play a clip on stream; it hears within a few seconds. */
  const playClip = async (setId: number, clip: Clip) => {
    try {
      await post('/api/stream/watchers/play', { streamId: value?.streamId ?? 0, setId, clip: clip.id } satisfies PlayRequest);
    } catch (err) {
      notify('error', `Couldn't play the replay: ${errorMessage(err)}`);
      throw err;
    }
  };

  const clearClips = (setId: number) => {
    update(v => (v.watcher ? { ...v, watcher: { ...v.watcher, clips: [], clipsOf: 0 } } : v));
    act("Couldn't clear the replays", () => post('/api/stream/watchers/clear', { streamId: value?.streamId ?? 0, setId } satisfies ClearRequest));
  };

  // Saves go one at a time, so the last one entered is the one start.gg keeps.
  const entering = useRef<Promise<void>>(Promise.resolve());
  const enterByHand = (set: Set, entered: ManualGame[]) => {
    update(v => (v.current?.id === set.id ? { ...v, manual: entered, games: mergeManual(v.watched ?? v.games, entered), watched: v.watched ?? v.games } : v));
    entering.current = entering.current.then(async () => {
      try {
        const saved = await post<ManualResponse>('/api/stream/manual', { setId: set.id, entrant1: set.entrant1, entrant2: set.entrant2, games: entered } satisfies ManualRequest);
        update(v => (v.current?.id === set.id ? { ...v, games: saved.games, manual: saved.manual } : v));
      } catch (err) {
        notify('error', `Couldn't save what you entered for ${set.player1.name} vs ${set.player2.name}: ${errorMessage(err)}`);
        refresh();
      }
    });
  };

  const stream = value?.streams.find(s => s.id === value.streamId);
  // For a minute after a set ends it stays up, before the next.
  const ended = value?.ended && Date.parse(value.ended.until) > now && value.ended.set.id !== skipped ? value.ended : null;
  return (
    <div className="page-container stream-page">
      <div className="stream-header">
        <h1>Stream</h1>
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
        <div className="stream-header-status">
          {value && stream && <WatcherPill watcher={value.watcher} setId={value.current?.id ?? 0} />}
          <Freshness updatedAt={updatedAt} error={error} />
        </div>
      </div>

      {error && <ErrorMessage message={value ? `${error}. This may be out of date.` : error} />}
      {value?.warning && <div className="stream-notice">{value.warning}</div>}
      {!value && !error && <LoadingSpinner />}

      {value && !stream && (
        <p className="stream-empty">This tournament has no streams on start.gg. Add one in its settings, under Streams.</p>
      )}

      {value && stream && (
        <div className="stream-layout">
          <div className="stream-main">
            {ended && (
              <StreamBreak
                next={value.current}
                seconds={Math.ceil((Date.parse(ended.until) - now) / 1000)}
                onSkip={() => setSkipped(ended.set.id)}
              />
            )}
            {ended ? (
              <OnStream
                set={ended.set}
                games={ended.games}
                swapped={ended.swapped}
                watcher={null}
                reporting={0}
                onSwap={swap}
                onBestOf={setBestOf}
                onFinish={finish}
                onRemove={set => putOn(set, 0)}
                onReport={() => {}}
                ended
              />
            ) : (
            <OnStream
              set={value.current}
              games={value.games}
              swapped={value.swapped}
              watcher={value.watcher}
              reporting={reporting}
              onSwap={swap}
              onBestOf={setBestOf}
              onFinish={finish}
              onRemove={set => putOn(set, 0)}
              onReport={game => setReporting(game || value.games.length + 1)}
            />
            )}
            <NeedsYou
              set={value.current}
              watcher={value.watcher}
              onReport={game => setReporting(game || value.games.length + 1)}
              onReplayed={replayed}
              swapped={value.swapped}
              onSwap={swap}
            />
            <Replays
              watcher={value.watcher}
              setId={(ended ? ended.set.id : value.current?.id) ?? 0}
              setOf={id => {
                if (value.ended?.set.id === id) return { set: value.ended.set, games: value.ended.games, swapped: value.ended.swapped };
                if (value.current?.id === id) return { set: value.current, games: value.games, swapped: value.swapped };
                const s = [...value.queue, ...value.sets].find(s => s.id === id);
                return s && { set: s, games: [], swapped: false };
              }}
              onPlay={playClip}
              onClear={clearClips}
            />
            {reporting > 0 && value.current && !ended && (
              <section ref={reporter} className="stream-card reporter-card" aria-label="Report by hand">
                <SetReporter
                  key={value.current.id}
                  set={value.current}
                  embedded
                  manual={{ games: value.games, entered: value.manual ?? [], watched: value.watched ?? null, onEnter: entered => value.current && enterByHand(value.current, entered) }}
                  onBack={() => setReporting(0)}
                  onReported={() => {
                    setReporting(0);
                    refresh();
                  }}
                />
              </section>
            )}
            <Queue
              stream={stream}
              queue={value.queue}
              sets={value.sets}
              current={value.current}
              now={now}
              onQueue={set => putOn(set, stream.id)}
              onRemove={set => putOn(set, 0)}
              future={value.future}
              onQueueFuture={set => putFutureOn(set, stream.id)}
              onRemoveFuture={set => putFutureOn(set, 0)}
            />
          </div>
          <aside className="stream-side">
            <TwitchChat stream={stream} />
          </aside>
        </div>
      )}
    </div>
  );
}

function WatcherPill({ watcher, setId }: { watcher: WatcherStatus | null; setId: number }) {
  if (!watcher) {
    return <span className="watcher-pill off">No stream watcher is running: report by hand</span>;
  }
  const games = watcher.games ?? [];
  let doing = 'between games';
  if (watcher.playing) doing = `watching game ${games.length + 1}`;
  else if (watcher.setId !== setId && watcher.setId !== 0) doing = 'takes on this set when its next game starts';
  const trouble = !!(watcher.problem || watcher.retrying);
  return (
    <span className={`watcher-pill ${trouble ? 'trouble' : 'on'}`}>
      <span className="watcher-dot" aria-hidden="true" />
      Watcher running · {doing}
    </span>
  );
}

function StreamBreak({ next, seconds, onSkip }: { next: Set | null; seconds: number; onSkip: () => void }) {
  return (
    <section className="stream-break" aria-label="Between sets">
      {next && <span className="stream-break-clock" title="Until the next set comes up">{clock(Math.max(0, seconds))}</span>}
      <div className="stream-break-text">
        <strong>{next ? `Next up: ${next.player1.name} vs ${next.player2.name}` : 'Set over'}</strong>
        <span>{next ? `${next.round}. It comes up when the clock runs out.` : 'Nothing else is queued on this stream.'}</span>
      </div>
      {next && <button type="button" className="btn btn-secondary" onClick={onSkip}>Bring it up now</button>}
    </section>
  );
}

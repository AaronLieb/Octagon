import React, { useEffect, useState } from 'react';
import { Clip, WatcherStatus } from '../../types';

interface Props {
  watcher: WatcherStatus | null;
  /** The set shown: only its clips are offered. */
  setId: number;
  /** Asks the watcher to play a clip on stream. */
  onPlay: (clip: Clip) => Promise<void>;
}

/** How long a clip picked shows as starting, if the watcher doesn't say it's playing. */
const STARTING_MS = 8_000;

/** The set's clips, by game, to play one on stream. */
export function Replays({ watcher, setId, onPlay }: Props) {
  const [starting, setStarting] = useState(0);
  const replaying = !!watcher?.replaying;
  useEffect(() => {
    if (!starting) return;
    if (replaying) {
      setStarting(0);
      return;
    }
    const t = setTimeout(() => setStarting(0), STARTING_MS);
    return () => clearTimeout(t);
  }, [starting, replaying]);

  const clips = watcher && watcher.setId === setId ? watcher.clips ?? [] : [];
  if (clips.length === 0) return null;
  const games = clips.map(c => c.game).filter((g, i, all) => all.indexOf(g) === i).sort((a, b) => a - b);

  const play = async (clip: Clip) => {
    setStarting(clip.id);
    try {
      await onPlay(clip);
    } catch {
      setStarting(0);
    }
  };

  return (
    <section className="stream-card replays" aria-label="Replays">
      <div className="replays-head">
        <h2>Replays</h2>
        {replaying ? (
          <span className="replays-on"><span className="live-dot" aria-hidden="true" />Playing on stream</span>
        ) : (
          <span className="muted">Click one to play it on stream{watcher?.playing ? ', over the game' : ''}.</span>
        )}
      </div>
      {games.map(game => (
        <div key={game} className="replays-game">
          <span className="replays-game-label" id={`replays-game-${game}`}>Game {game}</span>
          <ul className="replays-clips" aria-labelledby={`replays-game-${game}`}>
            {clips.filter(c => c.game === game).map(clip => (
              <li key={clip.id}>
                <button
                  type="button"
                  className={`replay-clip ${starting === clip.id ? 'starting' : ''}`}
                  disabled={!!starting}
                  onClick={() => play(clip)}
                  aria-label={`Play on stream: ${clip.caption}`}
                >
                  <span className="replay-clip-icon" aria-hidden="true">▶</span>
                  <span className="replay-clip-caption">{moment(clip.caption)}</span>
                  <span className="replay-clip-length">{starting === clip.id ? 'Starting…' : `${clip.seconds} s`}</span>
                </button>
              </li>
            ))}
          </ul>
        </div>
      ))}
    </section>
  );
}

/** A caption without its game, which the list already says: "CLUNE TAKES A STOCK". */
function moment(caption: string) {
  return caption.replace(/^GAME \d+ · /, '');
}

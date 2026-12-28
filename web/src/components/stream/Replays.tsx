import React, { useEffect, useState } from 'react';
import { Clip, WatcherStatus } from '../../types';
import { MoreMenu } from '../common/MoreMenu';

interface Props {
  watcher: WatcherStatus | null;
  /** The set shown: clips of another are named for theirs. */
  setId: number;
  /** Names a set, like "Alice vs Bob", if it's known. */
  setName: (id: number) => string | undefined;
  /** Asks the watcher to play a clip of a set on stream. */
  onPlay: (setId: number, clip: Clip) => Promise<void>;
  /** Deletes a set's clips. */
  onClear: (setId: number) => void;
}

/** How long a clip picked shows as starting, if the watcher doesn't say it's playing. */
const STARTING_MS = 8_000;

/** The last set's clips, by game, to play one on stream: the watcher keeps them until the next set starts. */
export function Replays({ watcher, setId, setName, onPlay, onClear }: Props) {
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

  const clips = watcher?.clips ?? [];
  // An API from before clipsOf leaves it out: then they're of the watcher's set.
  const of = watcher?.clipsOf || watcher?.setId || 0;
  if (clips.length === 0 || !of) return null;
  const other = of !== setId ? setName(of) ?? 'the last set' : '';
  const clear = () => {
    const which = setName(of) ?? 'this set';
    const n = clips.length === 1 ? 'the replay' : `all ${clips.length} replays`;
    if (window.confirm(`Delete ${n} of ${which}? They can't be played again.`)) onClear(of);
  };
  const games = clips.map(c => c.game).filter((g, i, all) => all.indexOf(g) === i).sort((a, b) => a - b);

  const play = async (clip: Clip) => {
    setStarting(clip.id);
    try {
      await onPlay(of, clip);
    } catch {
      setStarting(0);
    }
  };

  return (
    <section className="stream-card replays" aria-label="Replays">
      <div className="replays-head">
        <h2>Replays{other && <span className="replays-of"> · {other}</span>}</h2>
        {replaying ? (
          <span className="replays-on"><span className="live-dot" aria-hidden="true" />Playing on stream</span>
        ) : (
          <span className="muted">Click one to play it on stream{watcher?.playing ? ', over the game' : ''}.</span>
        )}
        <span className="replays-menu">
          <MoreMenu label="More for the replays" items={[{ label: 'Clear replays', danger: true, onSelect: clear }]} />
        </span>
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

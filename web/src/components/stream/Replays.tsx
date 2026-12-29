import React, { useEffect, useLayoutEffect, useRef, useState } from 'react';
import { Character, Clip, GameResult, Set, WatcherStatus } from '../../types';
import { loadCharacters } from '../../utils/characters';
import { MoreMenu } from '../common/MoreMenu';
import { clock, useNow } from './time';

/** The set the clips are of, as far as the page knows it. */
export interface ClipsSet {
  set: Set;
  /** Its games saved so far. */
  games: GameResult[];
  /** Entrant 1 plays on the right of the screen. */
  swapped: boolean;
}

interface Props {
  watcher: WatcherStatus | null;
  /** The set shown: clips of another are named for theirs. */
  setId: number;
  /** The set of a set ID, with its games, if the page has it. */
  setOf: (id: number) => ClipsSet | undefined;
  /** Asks the watcher to play a clip of a set on stream. */
  onPlay: (setId: number, clip: Clip) => Promise<void>;
  /** Deletes a set's clips. */
  onClear: (setId: number) => void;
}

/** How long a clip picked shows as starting, if the watcher doesn't say it's playing. */
const STARTING_MS = 8_000;
/**
 * A marker's circle, and the room a marker and its tag take on the line:
 * tags always go right of their marker, so the line's time ends this much
 * before its end, leaving the last tag room.
 */
const MARK = 32;
const MARK_ROOM = 84;
/**
 * The shortest time the line of the game in play spans, in seconds: a game's
 * usual length, so its moments stay put while it's played. A longer game
 * squeezes them; a game over spans its own length.
 */
const MIN_LINE_S = 270;
/** The line's width before it's measured, as in tests. */
const DEFAULT_WIDTH = 560;

/** The last set's clips on a timeline per game, a lane per player, to play one on stream: the watcher keeps them until the next set starts. */
export function Replays({ watcher, setId, setOf, onPlay, onClear }: Props) {
  const [starting, setStarting] = useState(0);
  const characters = useCharacters();
  const now = useNow();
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
  if (!watcher || clips.length === 0 || !of) return null;
  const known = setOf(of);
  const names = known ? [known.set.player1.name, known.set.player2.name] : ['Player 1', 'Player 2'];
  const setName = known ? `${names[0]} vs ${names[1]}` : 'the last set';
  const games = clips.map(c => c.game).filter((g, i, all) => all.indexOf(g) === i).sort((a, b) => a - b);
  // The left of the screen is the top lane, as on the scoreboard.
  const lanes: (1 | 2)[] = known?.swapped ? [2, 1] : [1, 2];
  const mine = watcher.setId === of;

  const clear = () => {
    const n = clips.length === 1 ? 'the replay' : `all ${clips.length} replays`;
    if (window.confirm(`Delete ${n} of ${setName}? They can't be played again.`)) onClear(of);
  };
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
        <h2>Replays{of !== setId && <span className="replays-of"> · {setName}</span>}</h2>
        {replaying ? (
          <span className="replays-on"><span className="live-dot" aria-hidden="true" />Playing on stream</span>
        ) : (
          <span className="muted">Click a moment to play it on stream{watcher.playing ? ', over the game' : ''}.</span>
        )}
        <span className="replays-menu">
          <MoreMenu label="More for the replays" items={[{ label: 'Clear replays', danger: true, onSelect: clear }]} />
        </span>
      </div>
      {games.map(n => {
        const saved = known?.games[n - 1];
        const live = mine && watcher.playing && n === (known?.games.length ?? 0) + 1;
        const ofGame = clips.filter(c => c.game === n);
        // Each entrant's character in the game: start.gg's, or the watcher's for the game in play.
        const chars: Record<1 | 2, string> = { 1: saved?.p1Char ?? '', 2: saved?.p2Char ?? '' };
        if (live && watcher.characters) {
          const [left, right] = watcher.characters;
          chars[lanes[0]] = left;
          chars[lanes[1]] = right;
        }
        let length = mine ? watcher.lengths?.[n - 1] ?? 0 : 0;
        if (live && watcher.started) length = Math.max(0, (now - Date.parse(watcher.started)) / 1000);
        length = Math.max(length, ...ofGame.map(c => (c.inGame ?? 0) + 5));
        const result = live ? 'In play' : saved ? `${names[saved.winner - 1]} won` : '';
        const ditto = chars[1] && chars[1] === chars[2] ? `a ${chars[1]} ditto` : '';
        return (
          <div key={n} className="replays-game">
            <div className="replays-game-head">
              <span className="replays-game-n">Game {n}</span>
              {result && <span className="muted">{result}</span>}
              {ditto && <span className="muted">· {ditto}</span>}
              <span className="replays-game-length">{clock(length)}{live ? ' so far' : ''}</span>
            </div>
            <div className="replays-row">
              <div className="replays-lanes">
                {lanes.map(e => (
                  <span key={e} className="replays-lane-name">
                    <Icon character={chars[e]} characters={characters} size={18} />
                    <span>{names[e - 1]}</span>
                  </span>
                ))}
              </div>
              <Track
                label={`Game ${n}`}
                clips={ofGame}
                length={length}
                live={live}
                lanes={lanes}
                names={names}
                chars={chars}
                characters={characters}
                starting={starting}
                onPlay={play}
              />
            </div>
          </div>
        );
      })}
      <div className="replays-key">
        <span><span className="replays-key-ring stock" />Stock taken</span>
        <span><span className="replays-key-ring game" />Game won</span>
        <span><span className="replays-key-ring combo" />Combo</span>
      </div>
    </section>
  );
}

interface TrackProps {
  label: string;
  clips: Clip[];
  /** The game's length in seconds, so far for the game in play. */
  length: number;
  /** Whether the game is being played. */
  live: boolean;
  /** The entrants on the top and bottom lanes. */
  lanes: (1 | 2)[];
  names: string[];
  chars: Record<1 | 2, string>;
  characters: Character[];
  starting: number;
  onPlay: (clip: Clip) => void;
}

/** A game's line, with its moments where they happened: each player's in their lane. */
function Track({ label, clips, length, live, lanes, names, chars, characters, starting, onPlay }: TrackProps) {
  const ref = useRef<HTMLDivElement>(null);
  const width = useWidth(ref);
  // The line runs on past the game's end, so a tag there has room.
  const span = Math.max(1, width - MARK_ROOM);
  const spans = live ? Math.max(length, MIN_LINE_S) : Math.max(1, length);
  // Where each moment goes: at its time, pushed along when it would sit on the last in its lane.
  const placed = new Map<number, number>();
  for (const lane of lanes) {
    const inLane = clips.filter(c => (c.entrant ?? 1) === lane).sort((a, b) => (a.inGame ?? 0) - (b.inGame ?? 0));
    const xs = inLane.map(c => (c.inGame ?? 0) / spans * span);
    for (let i = 1; i < xs.length; i++) xs[i] = Math.max(xs[i], xs[i - 1] + MARK_ROOM);
    // Those pushed past the end push back the ones before them.
    for (let i = xs.length - 1; i >= 0; i--) xs[i] = Math.max(0, Math.min(xs[i], i + 1 < xs.length ? xs[i + 1] - MARK_ROOM : span));
    inLane.forEach((c, i) => placed.set(c.id, xs[i]));
  }
  const lineSpans = spans * Math.max(1, width - MARK) / span;
  const minutes = Array.from({ length: Math.floor(lineSpans / 60) }, (_, i) => (i + 1) * 60 / spans * span);
  return (
    <div className="replays-track" ref={ref} role="list" aria-label={label}>
      <span className="replays-line" />
      {minutes.map(x => <span key={x} className="replays-tick" style={{ left: MARK / 2 + x }} />)}
      {[...clips].sort((a, b) => (a.inGame ?? 0) - (b.inGame ?? 0)).map(c => {
        const entrant = c.entrant ?? 1;
        const x = placed.get(c.id) ?? 0;
        const { title, detail, tag } = describe(c, names[entrant - 1]);
        // A tooltip near the end opens leftwards, to stay on the page.
        const end = x > span - MARK_ROOM;
        return (
          <span key={c.id} role="listitem" className="replay-item">
          <button
            type="button"
            className={`replay-mark ${c.kind ?? 'stock'} ${entrant === lanes[0] ? 'top' : 'bottom'} ${end ? 'end' : ''} ${starting === c.id ? 'starting' : ''}`}
            style={{ left: x }}
            disabled={!!starting}
            onClick={() => onPlay(c)}
            aria-label={`Play on stream: ${title}. ${detail}`}
          >
            <span className="replay-mark-ring"><Icon character={chars[entrant]} characters={characters} size={20} /></span>
            {(tag.main || tag.combo) && (
              <span className="replay-mark-tag">
                {tag.main && <span className="replay-mark-ko">{tag.main}</span>}
                {tag.combo && <span className="replay-mark-dealt">{tag.combo}</span>}
              </span>
            )}
            <span className="replay-mark-tip" aria-hidden="true">
              <strong>{title}</strong>
              <span>{starting === c.id ? 'Starting…' : detail}</span>
            </span>
          </button>
          </span>
        );
      })}
    </div>
  );
}

/**
 * What a moment was, for its tooltip and its tag: for a KO, the percent
 * it was at over the damage of the combo that led to it.
 */
function describe(c: Clip, who: string): { title: string; detail: string; tag: { main: string; combo: string } } {
  const none = { main: '', combo: '' };
  const at = clock(c.inGame ?? 0);
  const dealt = c.dealt ?? -1;
  const ko = c.koPercent ?? -1;
  const took = Math.round((c.stringMs ?? 0) / 100) / 10;
  if (!c.kind) return { title: c.caption, detail: `${c.seconds} s`, tag: none }; // from a watcher before the timeline
  const title = c.kind === 'combo' ? `${who}: a combo · ${at}` : `${who} ${c.kind === 'game' ? 'wins the game' : 'takes a stock'} · ${at}`;
  if (c.kind === 'combo') return { title, detail: `+${dealt}% in ${took} s`, tag: { main: '', combo: `+${dealt}%` } };
  // An estimate says so: the percent wasn't read clearly.
  const about = c.koEstimated ? '~' : '';
  const unclear = c.koEstimated ? ' (not read clearly)' : '';
  if (dealt > 0) {
    const combo = `a combo of ${about}+${dealt}% in ${took} s`;
    if (ko < 0) return { title, detail: `After ${combo}${unclear}`, tag: { main: '', combo: `${about}+${dealt}%` } };
    return { title, detail: `KO at ${about}${ko}%, after ${combo}${unclear}`, tag: { main: `${about}${ko}%`, combo: `${about}+${dealt}%` } };
  }
  if (dealt === 0 && ko >= 0) return { title, detail: `KO at ${about}${ko}%, in one hit${unclear}`, tag: { main: `${about}${ko}%`, combo: '' } };
  return { title, detail: "The damage wasn't read", tag: none };
}

/** A character's stock icon, or a dot when it isn't known. */
function Icon({ character, characters, size }: { character: string; characters: Character[]; size: number }) {
  const id = character ? characters.find(c => c.name === character)?.id : undefined;
  return id
    ? <img src={`/characters/${id}.webp`} alt="" width={size} height={size} />
    : <span className="stock-dot" style={{ width: size / 2, height: size / 2 }} />;
}

function useCharacters() {
  const [characters, setCharacters] = useState<Character[]>([]);
  useEffect(() => {
    let active = true;
    loadCharacters().then(chars => active && setCharacters(chars), () => {});
    return () => { active = false; };
  }, []);
  return characters;
}

/** An element's width, as it changes. */
function useWidth(ref: React.RefObject<HTMLElement | null>) {
  const [width, setWidth] = useState(DEFAULT_WIDTH);
  useLayoutEffect(() => {
    const el = ref.current;
    if (!el || typeof ResizeObserver === 'undefined') return;
    const measure = () => el.clientWidth > 0 && setWidth(el.clientWidth);
    measure();
    const observer = new ResizeObserver(measure);
    observer.observe(el);
    return () => observer.disconnect();
  }, [ref]);
  return width;
}

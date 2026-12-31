import React, { useState, useEffect, useRef } from 'react';
import { COMPLETED, READY_STATES, Set, Character, GameResult, GamesResponse, ManualGame, ReportSetRequest, ResetSetRequest, StartSetRequest, AssignStreamRequest, Stream } from '../../types';
import { CharacterIcon } from './CharacterIcon';
import { ListSearch } from './ListSearch';
import { roundLabel } from './SetList';
import { api, errorCode, errorMessage, post } from '../../utils/api';
import { MoreMenu } from '../common/MoreMenu';
import { loadCharacters } from '../../utils/characters';
import './SetReporter.css';
import { CallLabel, useCalling } from './calling';
import { notify } from '../../utils/notifications';
import { ManualChange, withEntered } from '../stream/manual';

interface SetReporterProps {
  set: Set;
  streams?: Stream[];
  /** The set was reported or changed on start.gg since it was opened. */
  noLongerOpen?: boolean;
  onBack: () => void;
  onReported: () => void;
  /** Shown inside another page, as the Stream page's report by hand: closed rather than left, with the stream not offered. */
  embedded?: boolean;
  /** Calls the set on start.gg, if it's ready and hasn't been called. Throws if that fails. */
  onCall?: () => Promise<void>;
  /** The set was reset or marked called on start.gg from here. */
  onChanged?: () => void;
  /** The Stream page's set: what the TO changes is saved at once as entered by hand, and wins over the watcher. */
  manual?: Manual;
}

/** The set on stream's games, and what was entered by hand over the watcher's. */
export interface Manual {
  games: GameResult[];
  entered: ManualGame[];
  /** The games without what was entered by hand, null if not known. */
  watched: GameResult[] | null;
  /** Saves what was entered by hand, all of it. */
  onEnter: (entered: ManualGame[]) => void;
}

/** A reset or report waiting on the TO: start.gg will also reset later sets. */
interface Confirm {
  kind: 'reset' | 'report';
  /** Why it needs confirming, from start.gg when later sets would reset. */
  message: string;
  resetLater: boolean;
}

const MAX_GAMES = 5;
const SHORTCUTS_KEY = 'showShortcuts';

/** Why the games aren't a finished best-of-3 or best-of-5, or '' if they are. */
export function scoreProblem(games: { winner: 1 | 2 }[]) {
  const p1Wins = games.filter(g => g.winner === 1).length;
  const p2Wins = games.length - p1Wins;
  const [winner, loser] = [Math.max(p1Wins, p2Wins), Math.min(p1Wins, p2Wins)];
  if ((winner !== 2 && winner !== 3) || loser >= winner) {
    return 'Invalid score: must be best-of-3 (2-0, 2-1) or best-of-5 (3-0, 3-1, 3-2)';
  }
  // The set was over once its winner won, so no game can come after: not WWL or WWWLL.
  if (games[games.length - 1].winner !== (p1Wins > p2Wins ? 1 : 2)) {
    return "Invalid score: the set's winner must win the last game. Undo the games after the set was won.";
  }
  return '';
}
/** A player has won 3 games, so the set is over in any format: no game can follow. */
export const setDecided = (games: { winner: 1 | 2 }[]) =>
  games.filter(g => g.winner === 1).length >= 3 || games.filter(g => g.winner === 2).length >= 3;

/**
 * The games with game i won by winner instead, or null if that breaks the
 * rules: once someone has won the set, no game can follow. The stocks saved
 * with the game were the old winner's, so they go.
 */
export function withWinner(games: GameResult[], i: number, winner: 1 | 2): GameResult[] | null {
  const changed = games.map((g, j) => (j === i ? { ...g, winner, p1Stocks: undefined, p2Stocks: undefined } : g));
  for (let j = 1; j < changed.length; j++) {
    if (setDecided(changed.slice(0, j))) return null;
  }
  return changed;
}

const charField = (player: 1 | 2) => (player === 1 ? 'p1Char' : 'p2Char');

export function SetReporter({ set, streams = [], noLongerOpen, onBack, onReported, embedded, onCall, onChanged, manual }: SetReporterProps) {
  const [callingHere, setCalling] = useState(false);
  const queue = useCalling(set.id);
  const calling = callingHere || queue.calling;
  const players = `${set.player1.name} vs ${set.player2.name}`;
  const call = async () => {
    if (!onCall) return;
    setCalling(true);
    try {
      await onCall();
    } catch (err) {
      notify('error', `${players} not called: ${errorMessage(err)}`);
    } finally {
      setCalling(false);
    }
  };
  const [typed, setGames] = useState<GameResult[]>([]);
  const games = manual ? manual.games : typed;
  const entered = (n: number) => manual?.entered.find(m => m.game === n);
  const enter = (n: number, change: ManualChange) => manual?.onEnter(withEntered(manual.entered, n, change));
  const [stream, setStream] = useState<Stream | null>(set.stream ?? null);
  // The games last saved to start.gg, to show whether the stream is up to date.
  const [saved, setSaved] = useState<GameResult[]>([]);
  // A disqualified player loses the set whatever the games say.
  const [dq, setDQ] = useState<1 | 2 | null>(null);
  // Characters for games not entered yet: each player's last seen, to begin with.
  const [defaults, setDefaults] = useState({ p1Char: set.p1Char || '', p2Char: set.p2Char || '' });
  const [selectingChar, setSelectingChar] = useState<{ player: 1 | 2; gameIndex: number } | null>(null);
  const [error, setError] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const [confirm, setConfirm] = useState<Confirm | null>(null);
  const [showShortcuts, setShowShortcuts] = useState(() => localStorage.getItem(SHORTCUTS_KEY) === 'true');
  // State is stale inside the keydown listener, so a ref is what stops a second
  // Enter from reporting the set twice.
  const submittingRef = useRef(false);

  // No dependency list: the listener must always see the latest games.
  useEffect(() => {
    const handleKeyDown = (e: KeyboardEvent) => {
      // Leave browser shortcuts alone, and don't enter games from a held key.
      if (e.ctrlKey || e.metaKey || e.altKey || e.repeat) return;
      if (selectingChar) return;
      if (confirm) {
        if (e.key === 'Escape') {
          e.preventDefault();
          setConfirm(null);
        }
        return;
      }
      const target = e.target instanceof Element ? e.target : null;
      if (target?.closest('input, textarea')) return; // typing, e.g. a tournament name
      if (e.key === 'Enter' && target?.closest('button, a')) return; // pressing that button

      const action = {
        a: () => addGame(1),
        j: () => addGame(1),
        d: () => addGame(2),
        k: () => addGame(2),
        A: () => selectChar(1, games.length),
        J: () => selectChar(1, games.length),
        q: () => selectChar(1, games.length),
        D: () => selectChar(2, games.length),
        K: () => selectChar(2, games.length),
        e: () => selectChar(2, games.length),
        s: saveProgress,
        Backspace: undo,
        // Shift+Enter once saved progress: don't let it submit the set.
        Enter: e.shiftKey ? undefined : submitSet,
        Escape: onBack,
      }[e.key];
      if (action) {
        e.preventDefault();
        action();
      }
    };

    window.addEventListener('keydown', handleKeyDown);
    return () => window.removeEventListener('keydown', handleKeyDown);
  });

  // Carry on from a score saved earlier, here or anywhere else. A reported
  // set opens with its games and characters, to edit them.
  useEffect(() => {
    if (manual) return;
    let active = true;
    const query = new URLSearchParams({ entrant1: String(set.entrant1), entrant2: String(set.entrant2) });
    api<GamesResponse>(`/api/sets/${set.id}/games?${query}`).then(
      body => {
        const savedGames = body?.games ?? [];
        if (!active || savedGames.length === 0) return;
        setSaved(savedGames);
        // Unless games were entered in the meantime.
        setGames(current => (current.length === 0 ? savedGames : current));
        // Games still to enter start with the characters of the last one.
        const last = savedGames[savedGames.length - 1];
        setDefaults(d => ({ p1Char: last.p1Char || d.p1Char, p2Char: last.p2Char || d.p2Char }));
      },
      () => {}, // if they can't be loaded, start from 0 - 0
    );
    return () => { active = false; };
  // eslint-disable-next-line react-hooks/exhaustive-deps -- manual is a new object on every refresh; only whether there is one matters
  }, [set.id, set.entrant1, set.entrant2, set.state, !!manual]);

  const changeStream = async (next: Stream | null) => {
    const previous = stream;
    setStream(next);
    setError('');
    try {
      await post('/api/sets/stream', { setId: set.id, entrant1: set.entrant1, entrant2: set.entrant2, streamId: next?.id ?? 0 } satisfies AssignStreamRequest);
    } catch (err) {
      setStream(previous);
      notify('error', `Couldn't change ${players}'s stream: ${errorMessage(err)}`);
    }
  };

  const saveProgress = async () => {
    if (!stream || dq || manual || submittingRef.current) return;
    submittingRef.current = true;
    setSubmitting(true);
    setError('');
    const saving = games;
    try {
      await post('/api/sets/report', { setId: set.id, entrant1: set.entrant1, entrant2: set.entrant2, progress: true, games: saving } satisfies ReportSetRequest);
      setSaved(saving);
    } catch (err) {
      notify('error', `${players}'s score not saved for the stream: ${errorMessage(err)}`);
    } finally {
      submittingRef.current = false;
      setSubmitting(false);
    }
  };

  const addGame = (winner: 1 | 2) => {
    if (games.length >= MAX_GAMES || setDecided(games) || dq || submittingRef.current) return;
    if (manual) enter(games.length + 1, { winner, p1Stocks: 0, p2Stocks: 0 });
    else setGames([...games, { winner, ...defaults }]);
    setError('');
  };

  const changeWinner = (i: number, winner: 1 | 2) => {
    const changed = withWinner(games, i, winner);
    if (!changed || games[i].winner === winner || dq || submittingRef.current) return;
    if (manual) enter(i + 1, { winner, p1Stocks: 0, p2Stocks: 0 });
    else setGames(changed);
    setError('');
  };

  const undo = () => {
    if (submittingRef.current) return;
    if (dq) setDQ(null);
    else if (manual) {
      if (entered(games.length)?.winner) enter(games.length, { winner: 0 });
    } else setGames(games.slice(0, -1));
    setError('');
  };

  const selectChar = (player: 1 | 2, gameIndex: number) => {
    if (gameIndex >= games.length && setDecided(games)) return;
    if (!dq && !submittingRef.current) setSelectingChar({ player, gameIndex });
  };

  const handleCharSelect = (char: Character) => {
    if (!selectingChar) return;
    const field = charField(selectingChar.player);
    setDefaults({ ...defaults, [field]: char.name });
    if (manual) {
      let next = withEntered(manual.entered, selectingChar.gameIndex + 1, { [field]: char.name });
      games.forEach((g, i) => {
        if (!g[field]) next = withEntered(next, i + 1, { [field]: char.name });
      });
      manual.onEnter(next);
    } else {
      setGames(games.map((g, i) => (i === selectingChar.gameIndex || !g[field] ? { ...g, [field]: char.name } : g)));
    }
    setSelectingChar(null);
  };

  const playerName = (player: 1 | 2) => (player === 1 ? set.player1.name : set.player2.name);

  const p1Wins = games.filter(g => g.winner === 1).length;
  const unsaved = !sameGames(games, saved);
  const p2Wins = games.length - p1Wins;
  const problem = scoreProblem(games);

  const submitSet = async (resetLater = false) => {
    if (submittingRef.current) return;
    if (!dq && problem) {
      setError(problem);
      return;
    }

    submittingRef.current = true;
    setSubmitting(true);
    setError('');
    setConfirm(null);
    try {
      await post('/api/sets/report', {
        setId: set.id,
        entrant1: set.entrant1,
        entrant2: set.entrant2,
        replace: set.state === COMPLETED,
        ...(resetLater && { resetLater }),
        ...(dq ? { dq, games: [] } : { games }),
      } satisfies ReportSetRequest);
      const score = dq ? (dq === 1 ? `${set.player1.name} DQ'd` : `${set.player2.name} DQ'd`)
        : `${set.player1.name} ${games.filter(g => g.winner === 1).length} - ${games.filter(g => g.winner === 2).length} ${set.player2.name}`;
      notify('ok', `Reported ${score}`);
      onReported();
    } catch (err) {
      if (errorCode(err) === 'resets_later_sets') {
        setConfirm({ kind: 'report', message: errorMessage(err), resetLater: true });
      } else {
        notify('error', `${players} not reported: ${errorMessage(err)}`);
      }
    } finally {
      submittingRef.current = false;
      setSubmitting(false);
    }
  };

  const ids = { setId: set.id, entrant1: set.entrant1, entrant2: set.entrant2 };

  const resetSet = async (resetLater: boolean) => {
    if (submittingRef.current) return;
    submittingRef.current = true;
    setSubmitting(true);
    setConfirm(null);
    try {
      await post('/api/sets/reset', { ...ids, ...(resetLater && { resetLater }) } satisfies ResetSetRequest);
      notify('ok', `Reset ${players}`);
      onChanged?.();
    } catch (err) {
      if (errorCode(err) === 'resets_later_sets') {
        setConfirm({ kind: 'reset', message: errorMessage(err), resetLater: true });
      } else {
        notify('error', `${players} not reset: ${errorMessage(err)}`);
      }
    } finally {
      submittingRef.current = false;
      setSubmitting(false);
    }
  };

  const markCalled = async () => {
    try {
      await post('/api/sets/called', ids satisfies StartSetRequest);
      notify('ok', `Marked ${players} called`);
      onChanged?.();
    } catch (err) {
      notify('error', `${players} not marked called: ${errorMessage(err)}`);
    }
  };

  const askReset = () => setConfirm({
    kind: 'reset',
    message: set.state === COMPLETED ? 'Resetting clears its result and games on start.gg.' : 'Resetting puts it back to not started.',
    resetLater: false,
  });

  if (selectingChar) {
    return (
      <CharacterPicker
        playerName={playerName(selectingChar.player)}
        onSelect={handleCharSelect}
        onCancel={() => setSelectingChar(null)}
      />
    );
  }

  const renderCell = (i: number, player: 1 | 2) => {
    const game = games[i];
    const field = charField(player);
    const byHand = entered(i + 1);
    const char = game ? game[field] : byHand?.[field] || defaults[field];
    const name = playerName(player);
    const closed = !game && setDecided(games);
    const status = game ? (game.winner === player ? 'win' : 'loss') : closed ? 'closed' : defaults.p1Char || defaults.p2Char ? 'pending' : '';
    // A loss gives that game to this player instead; an empty cell or a win enters the next game for them.
    const changes = !!game && game.winner !== player;
    const clickable = changes ? withWinner(games, i, player) !== null : !setDecided(games);
    return (
      <div className={`game-cell ${status}`}>
        <button
          type="button"
          className="char-icon-btn"
          aria-label={`Game ${i + 1} character for ${name}`}
          disabled={closed}
          onClick={() => selectChar(player, i)}
        >
          {char ? (
            <>
              <CharacterIcon name={char} />
              {/* Let "Pyra/Mythra" wrap after the slash. */}
              <div className="char-name">{char.replace('/', '/\u200b')}</div>
            </>
          ) : (
            <div className="char-placeholder">?</div>
          )}
        </button>
        {manual && (byHand?.[field] || (game?.winner === player && byHand?.winner)) && (
          <div className="manual-tags">
            {byHand?.[field] && (
              <ManualTag
                what={`character for ${name} in game ${i + 1}`}
                watcher={manual.watched?.[i]?.[field]}
                onClear={() => enter(i + 1, { [field]: '' })}
              />
            )}
            {game?.winner === player && byHand?.winner && (
              <ManualTag
                what={`result of game ${i + 1}`}
                watcher={manual.watched?.[i] && playerName(manual.watched[i].winner)}
                onClear={() => enter(i + 1, { winner: 0 })}
                label="Win by hand"
              />
            )}
          </div>
        )}
        <div
          className="game-click-area"
          aria-disabled={!clickable || undefined}
          title={changes && !clickable ? `${name} can't win game ${i + 1}: the set would be over before the games after it` : undefined}
          onClick={() => (changes ? changeWinner(i, player) : addGame(player))}
        >
          <div className="player-label">{name}</div>
        </div>
      </div>
    );
  };

  const renderPlayer = (player: 1 | 2) => (
    <div className="player-name">
      <span>{playerName(player)}</span>
      {/* Not taking focus keeps Enter submitting after a click. */}
      <button
        type="button"
        className={`btn btn-secondary dq-btn ${dq === player ? 'chosen' : ''}`}
        aria-label={`DQ ${playerName(player)}`}
        aria-pressed={dq === player}
        disabled={submitting}
        onMouseDown={e => e.preventDefault()}
        onClick={() => {
          setDQ(dq === player ? null : player);
          setError('');
        }}
      >
        DQ
      </button>
    </div>
  );

  return (
    <div className={`set-reporter ${embedded ? 'embedded' : ''}`}>
      <div className="header">
        {embedded ? (
          <>
            <h2>Report by hand</h2>
            <span className="header-note">
              {manual ? <>Saved as you go. <span aria-hidden="true">✎</span> marks what you entered: it wins over the watcher.</> : 'Click who won each game.'}
            </span>
            <button type="button" className="header-close" aria-label="Close" onClick={onBack}>×</button>
          </>
        ) : (
          <>
            <button type="button" onClick={onBack}>← Back</button>
            <h2>{roundLabel(set)}</h2>
            {onCall && (
              <button type="button" className="header-call" disabled={calling} onClick={call}
                aria-label={`Call ${set.player1.name} vs ${set.player2.name}`}>
                <CallLabel calling={calling} busy={queue.busy} />
              </button>
            )}
            {onChanged && (
              <MoreMenu label={`More for ${players}`} items={[
                { label: 'Mark as called', onSelect: markCalled, disabled: set.state === COMPLETED || submitting },
                { label: 'Reset set', onSelect: askReset, danger: true, disabled: READY_STATES.includes(set.state) || submitting },
              ]} />
            )}
          </>
        )}
      </div>

      {noLongerOpen && (
        <div className="notice" role="status">
          This set is no longer open on start.gg. Someone may have already reported it.
        </div>
      )}

      {!embedded && (streams.length > 0 || stream) && (
        <div className="stream-row" role="group" aria-label="Stream">
          <span className="stream-label">Stream</span>
          {/* The set's stream is offered even if it's no longer enabled. */}
          {[null, ...streams, ...(stream && !streams.some(s => s.id === stream.id) ? [stream] : [])].map(option => (
              <button
                type="button"
                key={option?.id ?? 0}
                className={`stream-option ${(option?.id ?? 0) === (stream?.id ?? 0) ? 'chosen' : ''}`}
                aria-pressed={(option?.id ?? 0) === (stream?.id ?? 0)}
                disabled={submitting}
                onMouseDown={e => e.preventDefault()}
                onClick={() => changeStream(option)}
              >
                {option ? option.name : 'Off'}
              </button>
            ))}
        </div>
      )}

      <div className="players-header">
        {renderPlayer(1)}
        <div className="score">{dq ? (dq === 1 ? 'DQ - W' : 'W - DQ') : `${p1Wins} - ${p2Wins}`}</div>
        {renderPlayer(2)}
      </div>

      <div className={`games-grid ${dq ? 'disabled' : ''}`}>
        {Array.from({ length: MAX_GAMES }, (_, i) => (
          <div key={i} className="game-row">
            {renderCell(i, 1)}
            {renderCell(i, 2)}
          </div>
        ))}
      </div>

      <div className="controls">
        {showShortcuts && <div className="hotkeys" id="shortcuts">
          <span><kbd>A</kbd>/<kbd>J</kbd> P1 Win</span>
          <span><kbd>D</kbd>/<kbd>K</kbd> P2 Win</span>
          <span><kbd>Shift+A</kbd>/<kbd>Shift+J</kbd> P1 Char</span>
          <span><kbd>Shift+D</kbd>/<kbd>Shift+K</kbd> P2 Char</span>
          <span><kbd>Backspace</kbd> Undo</span>
          <span><kbd>Enter</kbd> Submit</span>
          {stream && !manual && <span><kbd>S</kbd> Save progress</span>}
        </div>}
        {error && <div className="error" role="alert">{error}</div>}
        {confirm ? (
          <div key="confirm" className="actions confirm" role="alertdialog" aria-labelledby="confirm-text">
            <span id="confirm-text" className="confirm-text">{confirm.message}</span>
            <button type="button" className="btn btn-secondary" onClick={() => setConfirm(null)}>Cancel</button>
            <button
              type="button"
              className="btn btn-danger"
              disabled={submitting}
              onClick={() => (confirm.kind === 'reset' ? resetSet(confirm.resetLater) : submitSet(true))}
            >
              {confirm.kind === 'report' ? 'Change winner and reset later sets' : confirm.resetLater ? 'Reset this and later sets' : 'Reset set'}
            </button>
          </div>
        ) : (
        <div key="actions" className="actions">
          {/* Not taking focus keeps Enter submitting after a click. */}
          <button
            type="button"
            className="btn btn-secondary"
            onMouseDown={e => e.preventDefault()}
            onClick={undo}
            disabled={submitting || (!dq && (manual ? !entered(games.length)?.winner : games.length === 0))}
            title={manual && !dq && games.length > 0 && !entered(games.length)?.winner ? 'Undo takes back a game entered by hand: change a game the watcher saw by clicking its winner' : undefined}
          >
            Undo
          </button>
          {stream && !manual && (
            <button
              type="button"
              className={`btn btn-secondary save-progress-btn ${unsaved ? 'unsaved' : ''}`}
              title={unsaved ? "The stream doesn't show this score yet" : 'The stream shows this score'}
              onMouseDown={e => e.preventDefault()}
              onClick={saveProgress}
              disabled={submitting || !!dq}
            >
              Save Progress
            </button>
          )}
          <button
            type="button"
            onClick={() => submitSet()}
            className="submit-btn"
            disabled={submitting || (!dq && !!problem)}
            title={dq || !problem ? undefined : problem.includes('last game') ? problem.replace('Invalid score: t', 'T') : 'Enter a best-of-3 or best-of-5 win to submit'}
          >
            {submitting ? 'Submitting...' : dq ? `Submit DQ: ${playerName(dq === 1 ? 2 : 1)} wins` : 'Submit Set'}
          </button>
        </div>
        )}
        <button
          type="button"
          className="shortcuts-toggle"
          aria-expanded={showShortcuts}
          aria-controls="shortcuts"
          onMouseDown={e => e.preventDefault()}
          onClick={() => {
            localStorage.setItem(SHORTCUTS_KEY, String(!showShortcuts));
            setShowShortcuts(!showShortcuts);
          }}
        >
          {showShortcuts ? 'Hide keyboard shortcuts' : 'Show keyboard shortcuts'}
        </button>
      </div>
    </div>
  );
}

interface ManualTagProps {
  /** What was entered, for the clear button's name: "result of game 2". */
  what: string;
  /** The watcher's value, if it has one. */
  watcher?: string;
  onClear: () => void;
  label?: string;
}

function ManualTag({ what, watcher, onClear, label = 'By hand' }: ManualTagProps) {
  const back = watcher ? `back to the watcher's ${watcher}` : "back to the watcher's, which it doesn't have yet";
  return (
    <span className="manual-tag" title={`Entered by hand. Clear it to go ${back}.`}>
      <span aria-hidden="true">✎</span> {label}
      <button
        type="button"
        className="manual-clear"
        aria-label={`Clear the ${what} entered by hand: ${back}`}
        onMouseDown={e => e.preventDefault()}
        onClick={onClear}
      >
        ×
      </button>
    </span>
  );
}

/** Whether two lists of games have the same winners and characters. */
const sameGames = (a: GameResult[], b: GameResult[]) =>
  a.length === b.length &&
  a.every((g, i) => g.winner === b[i].winner && (g.p1Char || '') === (b[i].p1Char || '') && (g.p2Char || '') === (b[i].p2Char || ''));

interface CharacterPickerProps {
  playerName: string;
  onSelect: (char: Character) => void;
  onCancel: () => void;
}

function CharacterPicker({ playerName, onSelect, onCancel }: CharacterPickerProps) {
  const [characters, setCharacters] = useState<Character[] | null>(null);
  const [error, setError] = useState('');

  useEffect(() => {
    let active = true;
    loadCharacters().then(
      chars => active && setCharacters(chars),
      err => active && setError(errorMessage(err))
    );
    return () => { active = false; };
  }, []);

  useEffect(() => {
    // Capture, because the search box stops Escape from reaching the window.
    const handleEscape = (e: KeyboardEvent) => {
      if (e.key !== 'Escape') return;
      e.preventDefault();
      e.stopPropagation();
      onCancel();
    };
    window.addEventListener('keydown', handleEscape, true);
    return () => window.removeEventListener('keydown', handleEscape, true);
  });

  return (
    <div className="set-reporter">
      <div className="header">
        <button type="button" onClick={onCancel}>← Cancel</button>
        <h3>Select Character for {playerName}</h3>
      </div>
      {error && <div className="error" role="alert">Couldn't load characters: {error}</div>}
      {characters && (
        <ListSearch
          items={characters}
          getKey={char => char.id}
          getLabel={char => char.name}
          onSelect={onSelect}
          placeholder="Search character..."
          alwaysFocus
        />
      )}
    </div>
  );
}

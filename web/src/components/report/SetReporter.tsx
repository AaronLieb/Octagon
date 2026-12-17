import React, { useState, useEffect, useRef } from 'react';
import { COMPLETED, Set, Character, GameResult } from '../../types';
import { CharacterIcon } from './CharacterIcon';
import { ListSearch } from './ListSearch';
import { roundLabel } from './SetList';
import { errorMessage, post } from '../../utils/api';
import { loadCharacters } from '../../utils/characters';
import './SetReporter.css';

interface SetReporterProps {
  set: Set;
  /** The set was reported or changed on start.gg since it was opened. */
  noLongerOpen?: boolean;
  onBack: () => void;
  onReported: (summary: string) => void;
}

const MAX_GAMES = 5;
const charField = (player: 1 | 2) => (player === 1 ? 'p1Char' : 'p2Char');

export function SetReporter({ set, noLongerOpen, onBack, onReported }: SetReporterProps) {
  const [games, setGames] = useState<GameResult[]>([]);
  // A disqualified player loses the set whatever the games say.
  const [dq, setDQ] = useState<1 | 2 | null>(null);
  // The characters for games that haven't been entered, by name. They start as
  // the ones each player was last seen using.
  const [defaults, setDefaults] = useState({ p1Char: set.p1Char || '', p2Char: set.p2Char || '' });
  const [selectingChar, setSelectingChar] = useState<{ player: 1 | 2; gameIndex: number } | null>(null);
  const [error, setError] = useState('');
  const [submitting, setSubmitting] = useState(false);
  // State is stale inside the keydown listener, so a ref is what stops a second
  // Enter from reporting the set twice.
  const submittingRef = useRef(false);

  // No dependency list: the listener must always see the latest games.
  useEffect(() => {
    const handleKeyDown = (e: KeyboardEvent) => {
      // Leave browser shortcuts alone, and don't enter games from a held key.
      if (e.ctrlKey || e.metaKey || e.altKey || e.repeat) return;
      if (selectingChar) return;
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
        Backspace: undo,
        Enter: submitSet,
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

  const addGame = (winner: 1 | 2) => {
    if (games.length >= MAX_GAMES || dq || submittingRef.current) return;
    setGames([...games, { winner, ...defaults }]);
    setError('');
  };

  const undo = () => {
    if (submittingRef.current) return;
    if (dq) setDQ(null);
    else setGames(games.slice(0, -1));
    setError('');
  };

  const selectChar = (player: 1 | 2, gameIndex: number) => {
    if (!dq && !submittingRef.current) setSelectingChar({ player, gameIndex });
  };

  const handleCharSelect = (char: Character) => {
    if (!selectingChar) return;
    const field = charField(selectingChar.player);
    setDefaults({ ...defaults, [field]: char.name });
    setGames(games.map((g, i) => (i === selectingChar.gameIndex || !g[field] ? { ...g, [field]: char.name } : g)));
    setSelectingChar(null);
  };

  const playerName = (player: 1 | 2) => (player === 1 ? set.player1.name : set.player2.name);

  const p1Wins = games.filter(g => g.winner === 1).length;
  const p2Wins = games.length - p1Wins;

  const submitSet = async () => {
    if (submittingRef.current) return;
    const [winner, loser] = [Math.max(p1Wins, p2Wins), Math.min(p1Wins, p2Wins)];
    if (!dq && ((winner !== 2 && winner !== 3) || loser >= winner)) {
      setError('Invalid score: must be best-of-3 (2-0, 2-1) or best-of-5 (3-0, 3-1, 3-2)');
      return;
    }

    submittingRef.current = true;
    setSubmitting(true);
    setError('');
    try {
      await post('/api/sets/report', {
        setId: set.id,
        entrant1: set.entrant1,
        entrant2: set.entrant2,
        replace: set.state === COMPLETED,
        ...(dq ? { dq, games: [] } : { games }),
      });
      onReported(dq
        ? `Reported ${playerName(dq)} DQ'd, ${playerName(dq === 1 ? 2 : 1)} wins`
        : `Reported ${set.player1.name} ${p1Wins} - ${p2Wins} ${set.player2.name}`);
    } catch (err) {
      setError(`Failed to report set: ${errorMessage(err)}`);
    } finally {
      submittingRef.current = false;
      setSubmitting(false);
    }
  };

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
    const char = (game || defaults)[charField(player)];
    const name = playerName(player);
    const status = game ? (game.winner === player ? 'win' : 'loss') : defaults.p1Char || defaults.p2Char ? 'pending' : '';
    return (
      <div className={`game-cell ${status}`}>
        <button
          type="button"
          className="char-icon-btn"
          aria-label={`Game ${i + 1} character for ${name}`}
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
        <div className="game-click-area" onClick={() => addGame(player)}>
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
    <div className="set-reporter">
      <div className="header">
        <button type="button" onClick={onBack}>← Back</button>
        <h2>{roundLabel(set)}</h2>
      </div>

      {noLongerOpen && (
        <div className="notice" role="status">
          This set is no longer open on start.gg. Someone may have already reported it.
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
        <div className="hotkeys">
          <span><kbd>A</kbd>/<kbd>J</kbd> P1 Win</span>
          <span><kbd>D</kbd>/<kbd>K</kbd> P2 Win</span>
          <span><kbd>Shift+A</kbd>/<kbd>Q</kbd>/<kbd>Shift+J</kbd> P1 Char</span>
          <span><kbd>Shift+D</kbd>/<kbd>E</kbd>/<kbd>Shift+K</kbd> P2 Char</span>
          <span><kbd>Backspace</kbd> Undo</span>
          <span><kbd>Enter</kbd> Submit</span>
        </div>
        {error && <div className="error" role="alert">{error}</div>}
        <div className="actions">
          {/* Not taking focus keeps Enter submitting after a click. */}
          <button
            type="button"
            className="btn btn-secondary"
            onMouseDown={e => e.preventDefault()}
            onClick={undo}
            disabled={submitting || (!dq && games.length === 0)}
          >
            Undo
          </button>
          <button type="button" onClick={submitSet} className="submit-btn" disabled={submitting}>
            {submitting ? 'Submitting...' : dq ? `Submit DQ: ${playerName(dq === 1 ? 2 : 1)} wins` : 'Submit Set'}
          </button>
        </div>
      </div>
    </div>
  );
}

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

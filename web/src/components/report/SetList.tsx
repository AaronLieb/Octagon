import React, { useEffect, useRef, useState } from 'react';
import { Set, READY_STATES, STARTED_STATES, COMPLETED } from '../../types';
import { ErrorMessage } from '../common/LoadingError';
import { StartableEvent } from './useSets';
import './SetList.css';

interface SetListProps {
  sets: Set[] | null; // null until the first load finishes
  error: string;
  warning: string;
  notice: string;
  onDismissNotice: () => void;
  building: string[]; // events start.gg is still making the sets of
  startable: StartableEvent[];
  onStartBracket: (event: StartableEvent) => Promise<void>;
  updatedAt: Date | null;
  refreshing: boolean;
  refresh: () => void;
  includeCompleted: boolean;
  onIncludeCompletedChange: (include: boolean) => void;
  onSelectSet: (set: Set) => void;
  onStartSet: (set: Set) => void;
}

/** Both events have the same round names, so say which one a set is from. */
export const roundLabel = (set: Set) => (set.isRedemption ? `Redemption ${set.round}` : set.round);

/** The least time the refresh spinner shows, so that a quick answer is noticed. */
export const MIN_SPIN_MS = 500;

const matches = (query: string) => {
  const q = query.trim().toLowerCase();
  return (set: Set) => !q || set.player1.name.toLowerCase().includes(q) || set.player2.name.toLowerCase().includes(q);
};

const hasTouchScreen = () => window.matchMedia?.('(pointer: coarse)').matches ?? false;

/**
 * Whether a refresh the TO asked for is still going. Automatic refreshes don't
 * spin, or the button would flicker every few seconds.
 */
function useRefreshSpinner(refreshing: boolean, refresh: () => void) {
  const [clicked, setClicked] = useState(false);
  const [shownLongEnough, setShownLongEnough] = useState(false);
  const timer = useRef<number | undefined>(undefined);

  useEffect(() => () => window.clearTimeout(timer.current), []);
  useEffect(() => {
    if (clicked && shownLongEnough && !refreshing) setClicked(false);
  }, [clicked, shownLongEnough, refreshing]);

  const start = () => {
    setClicked(true);
    setShownLongEnough(false);
    window.clearTimeout(timer.current);
    timer.current = window.setTimeout(() => setShownLongEnough(true), MIN_SPIN_MS);
    refresh();
  };
  return [clicked && (refreshing || !shownLongEnough), start] as const;
}

/** A bracket that hasn't started, with a button that asks before starting it. */
function StartBracket({ event, onStart }: { event: StartableEvent; onStart: (event: StartableEvent) => Promise<void> }) {
  const [confirming, setConfirming] = useState(false);
  const [starting, setStarting] = useState(false);

  const start = async () => {
    setStarting(true);
    try {
      await onStart(event);
    } finally {
      setStarting(false);
      setConfirming(false);
    }
  };

  return (
    <div className="bracket-row">
      <span className="status-dot not-started" aria-hidden="true" />
      {confirming ? (
        <>
          <span className="bracket-text">
            Start <strong>{event.title}</strong> on start.gg? Seeding can't be changed after.
          </span>
          <span className="bracket-actions">
            <button type="button" className="btn btn-primary" onClick={start} disabled={starting}>
              {starting ? 'Starting…' : 'Start now'}
            </button>
            <button type="button" className="btn btn-secondary" onClick={() => setConfirming(false)} disabled={starting}>
              Cancel
            </button>
          </span>
        </>
      ) : (
        <>
          <span className="bracket-text"><strong>{event.title}</strong> hasn't started</span>
          <span className="bracket-actions">
            <button type="button" className="btn btn-primary" onClick={() => setConfirming(true)}>
              Start bracket
            </button>
          </span>
        </>
      )}
    </div>
  );
}

interface SetCardProps {
  set: Set;
  highlighted: boolean;
  onSelect: (set: Set) => void;
  onCall?: (set: Set) => void;
}

const SetCard = React.forwardRef<HTMLLIElement, SetCardProps>(({ set, highlighted, onSelect, onCall }, ref) => {
  const players = `${set.player1.name} vs ${set.player2.name}`;
  const done = set.state === COMPLETED;
  return (
    <li ref={ref} className={`set-card ${highlighted ? 'highlighted' : ''} ${done ? 'done' : ''}`}>
      <button type="button" className="set-card-main" onClick={() => onSelect(set)} aria-label={`Report ${players}`}>
        <span className="set-players">
          <span className="player">{set.player1.name}</span>
          <span className="vs">vs</span>
          <span className="player">{set.player2.name}</span>
        </span>
        <span className="set-tags">
          {set.isRedemption && <span className="tag redemption">Redemption</span>}
          <span className="tag">{set.round}</span>
          {!onCall && <span className="chevron" aria-hidden="true">›</span>}
        </span>
      </button>
      {onCall && (
        <button type="button" className="btn btn-primary set-action" aria-label={`Call ${players}`} onClick={() => onCall(set)}>
          Call
        </button>
      )}
    </li>
  );
});

export function SetList({
  sets, error, warning, notice, onDismissNotice, building, startable, onStartBracket, updatedAt, refreshing, refresh,
  includeCompleted, onIncludeCompletedChange, onSelectSet, onStartSet,
}: SetListProps) {
  const [spinning, refreshNow] = useRefreshSpinner(refreshing, refresh);
  const [query, setQuery] = useState('');
  // Highlight a set rather than a position, because the list changes while it is
  // open. Nothing is highlighted until the TO searches or uses the arrow keys.
  const [highlightedId, setHighlightedId] = useState<number | null>(null);
  const searchRef = useRef<HTMLInputElement>(null);
  const highlightedRef = useRef<HTMLLIElement>(null);

  useEffect(() => {
    if (!hasTouchScreen()) searchRef.current?.focus();
  }, []);
  useEffect(() => {
    highlightedRef.current?.scrollIntoView?.({ block: 'nearest' });
  }, [highlightedId]);

  const shown = (sets ?? []).filter(matches(query));
  const ready = shown.filter(s => READY_STATES.includes(s.state));
  const playing = shown.filter(s => STARTED_STATES.includes(s.state));
  const done = includeCompleted ? shown.filter(s => s.state === COMPLETED) : [];
  const ordered = [...ready, ...playing, ...done];
  const highlightedIndex = ordered.findIndex(s => s.id === highlightedId);
  const highlighted = highlightedIndex >= 0 ? ordered[highlightedIndex] : query.trim() ? ordered[0] : undefined;

  const onKeyDown = (e: React.KeyboardEvent) => {
    if (e.key === 'Escape' && query) {
      setQuery('');
      setHighlightedId(null);
    } else if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      if (!ordered.length) return;
      const from = highlighted ? ordered.indexOf(highlighted) : -1;
      const to = e.key === 'ArrowDown' ? Math.min(from + 1, ordered.length - 1) : Math.max(from - 1, 0);
      setHighlightedId(ordered[to].id);
    } else if (e.key === 'Enter' && highlighted) {
      onSelectSet(highlighted);
    } else {
      return;
    }
    e.preventDefault();
    e.stopPropagation();
  };

  const card = (set: Set, onCall?: (set: Set) => void) => (
    <SetCard
      key={set.id}
      ref={set === highlighted ? highlightedRef : undefined}
      set={set}
      highlighted={set === highlighted}
      onSelect={onSelectSet}
      onCall={onCall}
    />
  );
  const nothingOpen = sets !== null && sets.length === 0 && !startable.length && !building.length;
  const searching = query.trim() !== '';

  return (
    <div className="report-board">
      <div className="report-toolbar">
        <input
          ref={searchRef}
          type="search"
          className="report-search"
          value={query}
          onChange={e => {
            setQuery(e.target.value);
            setHighlightedId(null);
          }}
          onKeyDown={onKeyDown}
          placeholder="Search players"
          aria-label="Search players"
          autoComplete="off"
          autoCorrect="off"
          spellCheck={false}
        />
        <div className="report-toolbar-right">
          <label className="completed-toggle">
            <input type="checkbox" checked={includeCompleted} onChange={e => onIncludeCompletedChange(e.target.checked)} />
            Show completed
          </label>
          <span className="updated-at">
            {updatedAt && `Updated ${updatedAt.toLocaleTimeString([], { hour: 'numeric', minute: '2-digit', second: '2-digit' })}`}
          </span>
          <button
            type="button"
            className="btn btn-secondary refresh-button"
            onClick={refreshNow}
            aria-busy={spinning}
            aria-label={spinning ? 'Refreshing' : 'Refresh'}
          >
            <span className={`refresh-icon ${spinning ? 'spinning' : ''}`} aria-hidden="true">↻</span>
            <span className="refresh-label">{spinning ? 'Refreshing' : 'Refresh'}</span>
          </button>
        </div>
      </div>

      {notice && (
        <div className="report-notice" role="status">
          <span>{notice}</span>
          <button type="button" className="dismiss" aria-label="Dismiss" onClick={onDismissNotice}>×</button>
        </div>
      )}
      {error && <ErrorMessage message={sets ? `${error}. This list may be out of date.` : error} />}
      {warning && <ErrorMessage message={warning} />}

      {(startable.length > 0 || building.length > 0) && (
        <div className="bracket-status" aria-label="Brackets">
          {startable.map(event => <StartBracket key={event.event} event={event} onStart={onStartBracket} />)}
          {building.map(title => (
            <div className="bracket-row" key={title}>
              <span className="status-dot building" aria-hidden="true" />
              <span className="bracket-text">
                <strong>{title}</strong> is being set up by start.gg. Its sets usually appear within a minute.
              </span>
            </div>
          ))}
        </div>
      )}

      {sets === null ? (
        !error && <div className="board-empty">Loading sets…</div>
      ) : nothingOpen ? (
        <div className="board-empty">No open sets. They appear here once a bracket has started.</div>
      ) : (
        <>
          <div className="set-columns">
            <section className="set-column" aria-labelledby="ready-heading">
              <h2 id="ready-heading">Ready to call <span className="count">{ready.length}</span></h2>
              {ready.length ? <ul className="set-cards">{ready.map(set => card(set, onStartSet))}</ul>
                : <p className="column-empty">{searching ? 'No matching sets' : 'Nothing to call right now'}</p>}
            </section>
            <section className="set-column" aria-labelledby="playing-heading">
              <h2 id="playing-heading">In progress <span className="count">{playing.length}</span></h2>
              {playing.length ? <ul className="set-cards">{playing.map(set => card(set))}</ul>
                : <p className="column-empty">{searching ? 'No matching sets' : 'No sets being played'}</p>}
            </section>
          </div>
          {includeCompleted && (
            <section className="set-column completed" aria-labelledby="done-heading">
              <h2 id="done-heading">Completed <span className="count">{done.length}</span></h2>
              {done.length ? <ul className="set-cards">{done.map(set => card(set))}</ul>
                : <p className="column-empty">{searching ? 'No matching sets' : 'No completed sets'}</p>}
            </section>
          )}
        </>
      )}
    </div>
  );
}

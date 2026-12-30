import React, { useEffect, useRef, useState } from 'react';
import { Set, READY_STATES, STARTED_STATES, COMPLETED } from '../../types';
import { ErrorMessage } from '../common/LoadingError';
import { StartableEvent } from './useSets';
import { Freshness } from '../common/Freshness';
import { CallLabel, useCalling } from './calling';
import './SetList.css';

interface SetListProps {
  sets: Set[] | null; // null until the first load finishes
  error: string;
  warning: string;
  /** start.gg is holding requests over its limit: calls and reports are queued. */
  busy?: boolean;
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

/** Every event, and each pool, has the same round names, so say which one a set is from. */
export const roundLabel = (set: Set) => [set.isRedemption && 'Redemption', set.sideBracket, set.pool, set.round].filter(Boolean).join(' ');

/** The pool chosen to show, kept while the page is open in this tab. */
const POOL_KEY = 'report-pool';

/** The pools the sets are in, like "Pool 1", "Pool 2" and "Top 16", in order. */
const poolsOf = (sets: Set[]) =>
  Array.from(new globalThis.Set(sets.map(s => s.pool).filter((p): p is string => !!p)))
    .sort((a, b) => a.localeCompare(b, undefined, { numeric: true }));

/** The least time the refresh spinner shows, so that a quick answer is noticed. */
export const MIN_SPIN_MS = 500;

const matches = (query: string) => {
  const q = query.trim().toLowerCase();
  return (set: Set) => !q || set.player1.name.toLowerCase().includes(q) || set.player2.name.toLowerCase().includes(q);
};

/** A set going longer than this is flagged, so slow sets stand out. */
export const LONG_SET_MS = 25 * 60_000;

/** How long a set has been going, to the minute. */
export function elapsed(startedAt: string, now: number): string {
  const minutes = Math.floor((now - Date.parse(startedAt)) / 60_000);
  if (Number.isNaN(minutes)) return '';
  if (minutes < 1) return 'just now';
  if (minutes < 60) return `${minutes} min`;
  return `${Math.floor(minutes / 60)} h ${minutes % 60} min`;
}

/** The time now, updated often enough for minutes to be right. */
export function useNow(everyMs = 15_000) {
  const [now, setNow] = useState(Date.now);
  useEffect(() => {
    const id = window.setInterval(() => setNow(Date.now()), everyMs);
    return () => window.clearInterval(id);
  }, [everyMs]);
  return now;
}

/** Longest-running first; sets start.gg hasn't given a start time to go last. */
const byStartTime = (a: Set, b: Set) =>
  (a.startedAt ? Date.parse(a.startedAt) : Infinity) - (b.startedAt ? Date.parse(b.startedAt) : Infinity);

/** Who a set holds up, e.g. "Alice waiting" or "Alice, Bob waiting". */
const waitingLabel = (names: string[]) => `${names.join(', ')} waiting`;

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
function StartBracket({ event, onStart, quiet }: {
  event: StartableEvent;
  onStart: (event: StartableEvent) => Promise<void>;
  quiet?: boolean; // while other sets are going, keep it out of the way
}) {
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
    <div className={`bracket-row ${quiet ? 'quiet' : ''}`}>
      {!quiet && <span className="status-dot not-started" aria-hidden="true" />}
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
            <button type="button" className={`btn ${quiet ? 'btn-secondary' : 'btn-primary'}`} onClick={() => setConfirming(true)}>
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
  now: number;
  highlighted: boolean;
  onSelect: (set: Set) => void;
  onCall?: (set: Set) => void;
}

const SetCard = React.forwardRef<HTMLLIElement, SetCardProps>(({ set, now, highlighted, onSelect, onCall }, ref) => {
  const players = `${set.player1.name} vs ${set.player2.name}`;
  const done = set.state === COMPLETED;
  const { calling, busy } = useCalling(set.id);
  return (
    <li ref={ref} className={`set-card ${highlighted ? 'highlighted' : ''} ${done ? 'done' : ''}`}>
      <button type="button" className="set-card-main" onClick={() => onSelect(set)} aria-label={`Report ${players}`}>
        <span className="set-players">
          <span className="player">{set.player1.name}</span>
          <span className="vs">vs</span>
          <span className="player">{set.player2.name}</span>
        </span>
        <span className="set-tags">
          {onCall && set.waiting && set.waiting.length > 0 && (
            <span className="waiting" title="Already in their next set, waiting on this one">
              {waitingLabel(set.waiting)}
            </span>
          )}
          {set.startedAt && STARTED_STATES.includes(set.state) && (
            <span
              className={`started-for ${now - Date.parse(set.startedAt) > LONG_SET_MS ? 'long' : ''}`}
              title={`Started at ${new Date(set.startedAt).toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' })}${now - Date.parse(set.startedAt) > LONG_SET_MS ? ': running long' : ''}`}
            >
              {elapsed(set.startedAt, now)}
            </span>
          )}
          {set.stream && (READY_STATES.includes(set.state)
            ? <span className="tag stream queued" title={`On ${set.stream.name}'s stream queue, not called yet`}>{set.stream.name}</span>
            : <span className="tag stream" title="On stream">{set.stream.name}</span>)}
          {set.isRedemption && <span className="tag redemption">Redemption</span>}
          {set.sideBracket && <span className="tag side" title={set.sideBracket}>{set.sideBracket}</span>}
          {set.pool && <span className="tag pool">{set.pool}</span>}
          <span className="tag">{set.round}</span>
          {!onCall && <span className="chevron" aria-hidden="true">›</span>}
        </span>
      </button>
      {onCall && (
        <button type="button" className="btn btn-primary set-action" aria-label={`Call ${players}`} aria-busy={calling}
          disabled={calling} onClick={() => onCall(set)}>
          <CallLabel calling={calling} busy={busy} />
        </button>
      )}
    </li>
  );
});

export function SetList({
  sets, error, warning, busy, notice, onDismissNotice, building, startable, onStartBracket, updatedAt, refreshing, refresh,
  includeCompleted, onIncludeCompletedChange, onSelectSet, onStartSet,
}: SetListProps) {
  const [spinning, refreshNow] = useRefreshSpinner(refreshing, refresh);
  const now = useNow();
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

  // A TO running one pool can show only its sets. With one bracket there's no choice.
  const [chosenPool, setChosenPool] = useState(() => window.sessionStorage.getItem(POOL_KEY) ?? '');
  const pools = poolsOf(sets ?? []);
  const pool = pools.length > 1 && pools.includes(chosenPool) ? chosenPool : '';
  const choosePool = (p: string) => {
    setChosenPool(p);
    window.sessionStorage.setItem(POOL_KEY, p);
    setHighlightedId(null);
  };
  const open = (sets ?? []).filter(s => s.state !== COMPLETED);

  const shown = (sets ?? []).filter(s => !pool || s.pool === pool).filter(matches(query));
  const ready = shown.filter(s => READY_STATES.includes(s.state));
  // Ready sets come from the server in the order to call them.
  const playing = shown.filter(s => STARTED_STATES.includes(s.state)).sort(byStartTime);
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
      now={now}
      highlighted={set === highlighted}
      onSelect={onSelectSet}
      onCall={onCall}
    />
  );
  // Nothing to report or call: the start of the night, or between brackets.
  const nothingOpen = sets !== null && sets.length === 0;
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
            <Freshness updatedAt={updatedAt} error={error} />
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

      {pools.length > 1 && (
        <div className="filter-chips pool-filter" role="group" aria-label="Pool">
          {['', ...pools].map(p => (
            <button key={p} type="button" aria-pressed={p === pool} onClick={() => choosePool(p)}>
              {p || 'All'} <span className="count">{open.filter(s => !p || s.pool === p).length}</span>
            </button>
          ))}
        </div>
      )}

      {notice && (
        <div className="report-notice" role="status">
          <span>{notice}</span>
          <button type="button" className="dismiss" aria-label="Dismiss" onClick={onDismissNotice}>×</button>
        </div>
      )}
      {error && <ErrorMessage message={sets ? `${error}. This list may be out of date.` : error} />}
      {warning && <ErrorMessage message={warning} />}
      {busy && (
        <div className="report-busy" role="status">
          start.gg is limiting how often Octagon can ask it, so this may be a little behind. Calls and reports wait their turn and go through in order.
        </div>
      )}

      {(building.length > 0 || (nothingOpen && startable.length > 0)) && (
        <div className="bracket-status" aria-label="Brackets">
          {nothingOpen && startable.map(event => <StartBracket key={event.event} event={event} onStart={onStartBracket} />)}
          {building.map(title => (
            <div className="bracket-row" key={title} role="status">
              <span className="spinner" aria-hidden="true" />
              <span className="bracket-text">
                Setting up <strong>{title}</strong>… Its sets appear here once start.gg has made them, usually within a minute.
              </span>
            </div>
          ))}
        </div>
      )}

      {sets === null ? (
        !error && <div className="board-empty">Loading sets…</div>
      ) : nothingOpen ? (
        !startable.length && !building.length && (
          <div className="board-empty">No open sets. They appear here once a bracket has started.</div>
        )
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
          {startable.length > 0 && (
            <div className="bracket-footer" aria-label="Brackets">
              {startable.map(event => <StartBracket key={event.event} event={event} onStart={onStartBracket} quiet />)}
            </div>
          )}
        </>
      )}
    </div>
  );
}

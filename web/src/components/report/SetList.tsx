import React, { useEffect, useRef, useState } from 'react';
import { Set, READY_STATES, STARTED_STATES, COMPLETED, StartableEvent } from '../../types';
import { ErrorMessage } from '../common/LoadingError';
import { Freshness } from '../common/Freshness';
import { CallLabel, useCalling } from './calling';
import { NavSlot } from '../common/NavSlots';
import { NavSearch } from '../common/NavSearch';
import { notices, notify } from '../../utils/notifications';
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
  includeCompleted: boolean;
  onIncludeCompletedChange: (include: boolean) => void;
  onSelectSet: (set: Set) => void;
  onStartSet: (set: Set) => void;
}

/** Every event, and each pool, has the same round names, so say which one a set is from. */
export const roundLabel = (set: Set) => [set.isRedemption && 'Redemption', set.sideBracket, set.pool, set.round].filter(Boolean).join(' ');

/** The pool chosen to show, kept while the page is open in this tab. */
const POOL_KEY = 'report-pool';

const poolsOf = (sets: Set[]) =>
  Array.from(new globalThis.Set(sets.map(s => s.pool).filter((p): p is string => !!p)))
    .sort((a, b) => a.localeCompare(b, undefined, { numeric: true }));

const matches = (query: string) => {
  const q = query.trim().toLowerCase();
  return (set: Set) => !q || set.player1.name.toLowerCase().includes(q) || set.player2.name.toLowerCase().includes(q);
};

/** Sets going longer are flagged. */
export const LONG_SET_MS = 25 * 60_000;

export function elapsed(startedAt: string, now: number): string {
  const minutes = Math.floor((now - Date.parse(startedAt)) / 60_000);
  if (Number.isNaN(minutes)) return '';
  if (minutes < 1) return 'just now';
  if (minutes < 60) return `${minutes} min`;
  return `${Math.floor(minutes / 60)} h ${minutes % 60} min`;
}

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

const waitingLabel = (names: string[]) => `${names.join(', ')} waiting`;

export const BUSY_NOTICE = 'start.gg is limiting how often Octagon can ask it, so the sets may be a little behind. Calls and reports wait their turn and go through in order.';
/** Another tab, or a quick return of the limit, doesn't say it again within this long. */
const BUSY_REPEAT_MS = 2 * 60_000;

/** Says once, as a notice, that start.gg has started limiting requests. */
function useBusyNotice(busy: boolean) {
  const was = useRef(false);
  useEffect(() => {
    if (busy && !was.current) {
      const said = notices().some(n => n.text === BUSY_NOTICE && Date.now() - Date.parse(n.at) < BUSY_REPEAT_MS);
      if (!said) notify('warn', BUSY_NOTICE);
    }
    was.current = busy;
  }, [busy]);
}

/** Whether keys typed now go into a field, so a page's single-letter keys must not act. */
function typingIn(el: Element | null): boolean {
  if (!(el instanceof HTMLElement)) return false;
  return el.isContentEditable || ['INPUT', 'TEXTAREA', 'SELECT'].includes(el.tagName);
}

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
  /** Show the keys that act on it: Enter to report, and C on its Call button. */
  showKey?: boolean;
}

const SetCard = React.forwardRef<HTMLLIElement, SetCardProps>(({ set, now, highlighted, onSelect, onCall, showKey }, ref) => {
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
          {showKey && <kbd aria-hidden="true">Enter</kbd>}
          {!onCall && <span className="chevron" aria-hidden="true">›</span>}
        </span>
      </button>
      {onCall && (
        <button type="button" className="btn btn-primary set-action" aria-label={`Call ${players}`} aria-busy={calling}
          disabled={calling} onClick={() => onCall(set)}>
          <CallLabel calling={calling} busy={busy} />
          {showKey && READY_STATES.includes(set.state) && !calling && <kbd aria-hidden="true">C</kbd>}
        </button>
      )}
    </li>
  );
});

export function SetList({
  sets, error, warning, busy, notice, onDismissNotice, building, startable, onStartBracket, updatedAt,
  includeCompleted, onIncludeCompletedChange, onSelectSet, onStartSet,
}: SetListProps) {
  const now = useNow();
  useBusyNotice(!!busy);
  const [query, setQuery] = useState('');
  // Highlight a set rather than a position, because the list changes while it is
  // open. Nothing is highlighted until the TO searches or uses the arrow keys.
  const [highlightedId, setHighlightedId] = useState<number | null>(null);
  const searchRef = useRef<HTMLInputElement>(null);
  const highlightedRef = useRef<HTMLLIElement>(null);
  const needsRef = useRef<HTMLElement>(null);

  // The page's keys don't act while typing, so C isn't shown then.
  const [typing, setTyping] = useState(false);
  useEffect(() => {
    const onFocus = () => setTyping(typingIn(document.activeElement));
    document.addEventListener('focusin', onFocus);
    document.addEventListener('focusout', onFocus);
    return () => {
      document.removeEventListener('focusin', onFocus);
      document.removeEventListener('focusout', onFocus);
    };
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

  const move = (down: boolean) => {
    if (!ordered.length) return;
    const from = highlighted ? ordered.indexOf(highlighted) : -1;
    const to = down ? Math.min(from + 1, ordered.length - 1) : Math.max(from - 1, 0);
    setHighlightedId(ordered[to].id);
  };
  const callable = highlighted && READY_STATES.includes(highlighted.state) ? highlighted : undefined;

  // Keys for the page, while not typing in a field: j/k or the arrows move the
  // highlight, Enter reports and C calls the highlighted set, N goes to what needs the TO.
  const keys = useRef<(e: KeyboardEvent) => void>(() => {});
  keys.current = (e: KeyboardEvent) => {
    if (e.metaKey || e.ctrlKey || e.altKey || typingIn(document.activeElement)) return;
    const key = e.key.length === 1 ? e.key.toLowerCase() : e.key;
    if (key === 'j' || key === 'ArrowDown' || key === 'k' || key === 'ArrowUp') {
      move(key === 'j' || key === 'ArrowDown');
    } else if (key === 'Enter' && highlighted && !(document.activeElement instanceof HTMLButtonElement || document.activeElement instanceof HTMLAnchorElement)) {
      onSelectSet(highlighted);
    } else if (key === 'c' && callable) {
      onStartSet(callable);
    } else if (key === 'n' && needsRef.current) {
      needsRef.current.querySelector<HTMLElement>('button')?.focus();
    } else {
      return;
    }
    e.preventDefault();
  };
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => keys.current(e);
    document.addEventListener('keydown', onKey);
    return () => document.removeEventListener('keydown', onKey);
  }, []);

  const onKeyDown = (e: React.KeyboardEvent<HTMLInputElement>) => {
    if (e.key === 'Escape' && query) {
      setQuery('');
      setHighlightedId(null);
    } else if (e.key === 'Escape') {
      e.currentTarget.blur();
    } else if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      move(e.key === 'ArrowDown');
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
      showKey={set === highlighted && !typing}
    />
  );
  const nothingOpen = sets !== null && sets.length === 0;
  const searching = query.trim() !== '';
  const runningLong = open
    .filter(s => STARTED_STATES.includes(s.state) && s.startedAt && now - Date.parse(s.startedAt) > LONG_SET_MS)
    .sort(byStartTime);
  const toStart = nothingOpen ? startable : [];
  const needing = runningLong.length + toStart.length;

  return (
    <div className="report-board">
      <NavSlot name="search">
        <NavSearch
          ref={searchRef}
          value={query}
          onChange={e => {
            setQuery(e.target.value);
            setHighlightedId(null);
          }}
          onKeyDown={onKeyDown}
          placeholder="Search players"
          aria-label="Search players"
        />
      </NavSlot>
      <NavSlot name="status">
        <span className="updated-at"><Freshness updatedAt={updatedAt} error={error} /></span>
      </NavSlot>

      {needing > 0 && (
        <section ref={needsRef} className="needs-you" aria-labelledby="needs-heading">
          <h2 id="needs-heading">Needs you <span className="count">{needing}</span> <kbd aria-hidden="true">N</kbd></h2>
          <ul>
            {toStart.map(event => <li key={event.event}><StartBracket event={event} onStart={onStartBracket} /></li>)}
            {runningLong.map(set => (
              <li key={set.id} className="needs-item">
                <span><strong>{set.player1.name} vs {set.player2.name}</strong> has run {elapsed(set.startedAt!, now)}</span>
                <button type="button" className="btn btn-warn" onClick={() => onSelectSet(set)} aria-label={`Report ${set.player1.name} vs ${set.player2.name}`}>
                  Report
                </button>
              </li>
            ))}
          </ul>
        </section>
      )}

      <div className="report-toolbar">
        <label className="completed-toggle">
          <input type="checkbox" checked={includeCompleted} onChange={e => onIncludeCompletedChange(e.target.checked)} />
          Show completed
        </label>
      </div>

      {pools.length > 1 && (
        <div className="filter-chips pool-filter" role="group" aria-label="Pool">
          {['', ...pools].map(p => {
            const n = open.filter(s => !p || s.pool === p).length;
            return (
              <button key={p} type="button" aria-pressed={p === pool} onClick={() => choosePool(p)}>
                {p || 'All'} <span className="count">{n}<span className="visually-hidden">{n === 1 ? ' set' : ' sets'}</span></span>
              </button>
            );
          })}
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

      {building.length > 0 && (
        <div className="bracket-status" aria-label="Brackets">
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

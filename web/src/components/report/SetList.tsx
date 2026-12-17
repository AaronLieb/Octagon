import React, { useEffect, useRef, useState } from 'react';
import { Set, READY_STATES, STARTED_STATES, COMPLETED } from '../../types';
import { ListSearch } from './ListSearch';
import { ErrorMessage } from '../common/LoadingError';
import { StartableEvent } from './useSets';
import './SetList.css';

interface SetListProps {
  sets: Set[] | null; // null until the first load finishes
  error: string;
  warning: string;
  notice: string;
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

const setLabel = (set: Set) =>
  `${set.player1.name} vs ${set.player2.name} (${roundLabel(set)})${set.state === COMPLETED ? ' ✓' : ''}`;

const filterByPlayer = (query: string, sets: Set[]) => {
  const q = query.trim().toLowerCase();
  return sets.filter(s => s.player1.name.toLowerCase().includes(q) || s.player2.name.toLowerCase().includes(q));
};

/** The least time the refresh spinner shows, so that a quick answer is noticed. */
export const MIN_SPIN_MS = 500;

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

/** Offers to start a bracket that hasn't started, so its first sets can be called. */
function StartBracket({ event, onStart }: { event: StartableEvent; onStart: (event: StartableEvent) => Promise<void> }) {
  const [starting, setStarting] = useState(false);
  const start = async () => {
    if (!window.confirm(`Start the ${event.title} bracket on start.gg? Its first sets become ready to call, and seeding can't be changed after.`)) return;
    setStarting(true);
    try {
      await onStart(event);
    } finally {
      setStarting(false);
    }
  };
  return (
    <div className="notice start-bracket">
      <span>The {event.title} bracket hasn't started yet.</span>
      <button type="button" className="btn btn-primary" onClick={start} disabled={starting}>
        {starting ? 'Starting...' : `Start ${event.title}`}
      </button>
    </div>
  );
}

export function SetList({
  sets, error, warning, notice, building, startable, onStartBracket, updatedAt, refreshing, refresh, includeCompleted, onIncludeCompletedChange, onSelectSet, onStartSet,
}: SetListProps) {
  const [spinning, refreshNow] = useRefreshSpinner(refreshing, refresh);
  const ready = sets?.filter(s => READY_STATES.includes(s.state)) ?? [];
  const playing = sets?.filter(s => STARTED_STATES.includes(s.state)) ?? [];
  const summary = (set: Set) => (
    <>
      <div className="ready-players">{set.player1.name} vs {set.player2.name}</div>
      <div className="ready-round">{roundLabel(set)}</div>
    </>
  );

  return (
    <div className="set-list-container">
      <div className="set-list-main">
        {notice && <div className="notice" role="status">{notice}</div>}
        {error && <ErrorMessage message={sets ? `${error}. This list may be out of date.` : error} />}
        {warning && <ErrorMessage message={warning} />}
        {startable.map(event => (
          <StartBracket key={event.event} event={event} onStart={onStartBracket} />
        ))}
        {building.length > 0 && (
          <div className="notice building">
            start.gg is still setting up the {building.join(' and ')}. Its sets usually appear
            within a minute of starting the bracket.
          </div>
        )}
        <div className="set-list-toolbar">
          <label>
            <input
              type="checkbox"
              checked={includeCompleted}
              onChange={e => onIncludeCompletedChange(e.target.checked)}
            />
            {' '}Include completed sets
          </label>
          <span className="updated-at">{updatedAt && `Updated ${updatedAt.toLocaleTimeString()}`}</span>
          <button type="button" className="btn btn-secondary refresh-button" onClick={refreshNow} aria-busy={spinning}>
            <span className={`refresh-icon ${spinning ? 'spinning' : ''}`} aria-hidden="true">↻</span>
            {spinning ? 'Refreshing' : 'Refresh'}
          </button>
        </div>
        {sets ? (
          <ListSearch
            items={sets}
            getKey={set => set.id}
            getLabel={setLabel}
            onSelect={onSelectSet}
            filterFn={filterByPlayer}
            placeholder="Search players..."
            emptyMessage={sets.length ? 'No matching sets' : 'No open sets. They appear here once the bracket has started.'}
          />
        ) : (
          !error && <div className="loading">Loading...</div>
        )}
      </div>
      <div className="ready-to-call">
        <h3>Ready to Call{ready.length > 0 && ` (${ready.length})`}</h3>
        {ready.map(set => (
          <div key={set.id} className="ready-row">
            <button type="button" className="ready-set" onClick={() => onSelectSet(set)}>
              {summary(set)}
            </button>
            <button
              type="button"
              className="btn btn-primary call-set"
              aria-label={`Call ${set.player1.name} vs ${set.player2.name}`}
              title="Mark as started on start.gg"
              onClick={() => onStartSet(set)}
            >
              Call
            </button>
          </div>
        ))}
        {sets && ready.length === 0 && <div className="empty">No sets ready</div>}
        {playing.length > 0 && (
          <>
            <h3 className="in-progress-heading">In Progress ({playing.length})</h3>
            {playing.map(set => (
              <button type="button" key={set.id} className="ready-set playing" onClick={() => onSelectSet(set)}>
                {summary(set)}
              </button>
            ))}
          </>
        )}
      </div>
    </div>
  );
}

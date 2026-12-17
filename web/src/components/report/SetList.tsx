import React from 'react';
import { Set, READY_STATES, COMPLETED } from '../../types';
import { ListSearch } from './ListSearch';
import { ErrorMessage } from '../common/LoadingError';
import './SetList.css';

interface SetListProps {
  sets: Set[] | null; // null until the first load finishes
  error: string;
  warning: string;
  notice: string;
  updatedAt: Date | null;
  refreshing: boolean;
  refresh: () => void;
  includeCompleted: boolean;
  onIncludeCompletedChange: (include: boolean) => void;
  onSelectSet: (set: Set) => void;
}

/** Both events have the same round names, so say which one a set is from. */
export const roundLabel = (set: Set) => (set.isRedemption ? `Redemption ${set.round}` : set.round);

const setLabel = (set: Set) =>
  `${set.player1.name} vs ${set.player2.name} (${roundLabel(set)})${set.state === COMPLETED ? ' ✓' : ''}`;

const filterByPlayer = (query: string, sets: Set[]) => {
  const q = query.trim().toLowerCase();
  return sets.filter(s => s.player1.name.toLowerCase().includes(q) || s.player2.name.toLowerCase().includes(q));
};

export function SetList({
  sets, error, warning, notice, updatedAt, refreshing, refresh, includeCompleted, onIncludeCompletedChange, onSelectSet,
}: SetListProps) {
  const ready = sets?.filter(s => READY_STATES.includes(s.state)) ?? [];

  return (
    <div className="set-list-container">
      <div className="set-list-main">
        {notice && <div className="notice" role="status">{notice}</div>}
        {error && <ErrorMessage message={sets ? `${error}. This list may be out of date.` : error} />}
        {warning && <ErrorMessage message={warning} />}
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
          <button type="button" className="btn btn-secondary" onClick={refresh} disabled={refreshing}>
            Refresh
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
          <button type="button" key={set.id} className="ready-set" onClick={() => onSelectSet(set)}>
            <div className="ready-players">
              {set.player1.name} vs {set.player2.name}
            </div>
            <div className="ready-round">{roundLabel(set)}</div>
          </button>
        ))}
        {sets && ready.length === 0 && <div className="empty">No sets ready</div>}
      </div>
    </div>
  );
}

import React from 'react';
import { StreamSet } from '../../types';

interface Props {
  set: StreamSet;
  onChange: (set: StreamSet, bestOf: number) => void;
}

/** Whether a set is best of 3 or 5. The watcher finishes it once someone has won the majority. */
export function BestOf({ set, onChange }: Props) {
  return (
    <div className="segmented best-of" role="group" aria-label={`Length of ${set.player1.name} vs ${set.player2.name}`}>
      {[3, 5].map(n => (
        <button
          key={n}
          type="button"
          className={`btn btn-secondary ${set.bestOf === n ? 'chosen' : ''}`}
          aria-pressed={set.bestOf === n}
          onClick={() => set.bestOf !== n && onChange(set, n)}
        >
          Bo{n}
        </button>
      ))}
    </div>
  );
}

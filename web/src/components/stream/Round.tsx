import React from 'react';
import { Set } from '../../types';

/** A set's round, with its bracket's tags, and its place in the queue if n is given. */
export function Round({ set, n }: { set: Pick<Set, 'round' | 'isRedemption' | 'sideBracket' | 'pool'>; n?: number }) {
  return (
    <span className="queue-round">
      {n !== undefined && <span className="queue-n">{n}</span>}
      {set.isRedemption && <span className="tag redemption">Redemption</span>}
      {set.sideBracket && <span className="tag side" title={set.sideBracket}>{set.sideBracket}</span>}
      {set.pool && <span className="tag pool">{set.pool}</span>}
      {set.round}
    </span>
  );
}

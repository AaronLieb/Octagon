import { useCallback, useRef } from 'react';
import { COMPLETED, Set } from '../../types';
import { usePolling } from '../../utils/usePolling';

export const REFRESH_MS = 10_000;

/** A tournament's sets, kept up to date. */
export function useSets(tournament: string, includeCompleted: boolean) {
  const query = new URLSearchParams({ tournament, includeCompleted: String(includeCompleted) });
  const { value, refresh, update, ...status } =
    usePolling<{ sets?: Set[]; warning?: string }>(`/api/sets?${query}`, tournament, REFRESH_MS);
  // Sets reported from this page. A refresh that started before the report still
  // lists them as open.
  const reported = useRef(new Map<number, number>());

  const markReported = useCallback((id: number) => {
    reported.current.set(id, Date.now());
    update(v => ({ ...v })); // hide it now, without waiting for the refresh
    refresh();
  }, [refresh, update]);

  const isOpen = (set: Set) =>
    set.state === COMPLETED || Date.now() - (reported.current.get(set.id) ?? 0) > 3 * REFRESH_MS;

  return {
    ...status,
    sets: value && (value.sets || []).filter(isOpen),
    warning: value?.warning ?? '',
    refresh,
    markReported,
  };
}

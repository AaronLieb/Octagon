import { useCallback, useEffect, useRef, useState } from 'react';
import { COMPLETED, Set } from '../../types';
import { api, errorMessage } from '../../utils/api';

export const REFRESH_MS = 10_000;
const TIMEOUT_MS = 15_000;

interface Loaded {
  tournament: string;
  sets: Set[];
  warning: string;
  at: Date;
}

/**
 * Keep a tournament's sets up to date: refresh every few seconds while the page
 * is visible, and right away when it becomes visible again. When a refresh fails,
 * the last list stays available alongside the error.
 */
export function useSets(tournament: string, includeCompleted: boolean) {
  const [loaded, setLoaded] = useState<Loaded | null>(null);
  const [error, setError] = useState('');
  const [refreshing, setRefreshing] = useState(true);
  // Sets reported from this page. A refresh that started before the report still
  // lists them as open.
  const reported = useRef(new Map<number, number>());
  const refreshRef = useRef<() => void>(() => {});

  useEffect(() => {
    let current: AbortController | null = null;
    let timer: number | undefined;

    const load = async () => {
      window.clearTimeout(timer);
      current?.abort();
      const request = new AbortController();
      current = request;
      const timeout = window.setTimeout(() => request.abort(), TIMEOUT_MS);
      setRefreshing(true);

      const query = new URLSearchParams({ tournament, includeCompleted: String(includeCompleted) });
      let result: { sets?: Set[]; warning?: string } | null = null;
      let failure = '';
      try {
        result = await api<{ sets?: Set[]; warning?: string }>(`/api/sets?${query}`, { signal: request.signal });
      } catch (err) {
        failure = errorMessage(err);
      }
      window.clearTimeout(timeout);
      if (current !== request) return; // replaced by a newer request, or unmounted

      if (result) {
        setLoaded({ tournament, sets: result.sets || [], warning: result.warning || '', at: new Date() });
      }
      setError(failure);
      setRefreshing(false);
      if (!document.hidden) timer = window.setTimeout(load, REFRESH_MS);
    };

    const onVisibilityChange = () => {
      if (document.hidden) window.clearTimeout(timer);
      else load();
    };

    refreshRef.current = load;
    load();
    document.addEventListener('visibilitychange', onVisibilityChange);
    window.addEventListener('online', load);
    return () => {
      document.removeEventListener('visibilitychange', onVisibilityChange);
      window.removeEventListener('online', load);
      window.clearTimeout(timer);
      const request = current;
      current = null;
      request?.abort();
    };
  }, [tournament, includeCompleted]);

  const refresh = useCallback(() => refreshRef.current(), []);

  const markReported = useCallback((id: number) => {
    reported.current.set(id, Date.now());
    setLoaded(l => l && { ...l }); // hide it now, without waiting for the refresh
    refreshRef.current();
  }, []);

  // Never show one tournament's sets under another's name.
  const shown = loaded?.tournament === tournament ? loaded : null;
  const isOpen = (set: Set) =>
    set.state === COMPLETED || Date.now() - (reported.current.get(set.id) ?? 0) > 3 * REFRESH_MS;

  return {
    sets: shown && shown.sets.filter(isOpen),
    warning: shown?.warning ?? '',
    updatedAt: shown?.at ?? null,
    error,
    refreshing,
    refresh,
    markReported,
  };
}

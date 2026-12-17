import { useCallback, useEffect, useRef, useState } from 'react';
import { api, errorMessage } from './api';

const TIMEOUT_MS = 15_000;

/**
 * Load an API path and keep it up to date: refresh on an interval while the page
 * is visible, and right away when it becomes visible again. When a refresh fails,
 * the last value stays available alongside the error.
 *
 * `subject` is what the value describes, e.g. the tournament. When it changes the
 * old value is dropped; when only the path changes it stays until the new one
 * arrives.
 */
export function usePolling<T>(path: string, subject: string, intervalMs: number) {
  const [loaded, setLoaded] = useState<{ subject: string; value: T; at: Date } | null>(null);
  const [error, setError] = useState('');
  const [refreshing, setRefreshing] = useState(true);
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

      let value: T | null = null;
      let failure = '';
      try {
        value = await api<T>(path, { signal: request.signal });
      } catch (err) {
        failure = errorMessage(err);
      }
      window.clearTimeout(timeout);
      if (current !== request) return; // replaced by a newer request, or unmounted

      if (value) setLoaded({ subject, value, at: new Date() });
      setError(failure);
      setRefreshing(false);
      if (!document.hidden) timer = window.setTimeout(load, intervalMs);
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
  }, [path, subject, intervalMs]);

  /** Load again now, discarding any answer that is still on its way. */
  const refresh = useCallback(() => refreshRef.current(), []);

  /** Change the value locally, ahead of the next refresh. */
  const update = useCallback((change: (value: T) => T) => {
    setLoaded(l => l && { ...l, value: change(l.value) });
  }, []);

  const shown = loaded?.subject === subject ? loaded : null;
  return { value: shown?.value ?? null, updatedAt: shown?.at ?? null, error, refreshing, refresh, update };
}

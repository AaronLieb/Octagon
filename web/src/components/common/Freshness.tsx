import { useEffect, useState } from 'react';
import './Freshness.css';

/** Data older than this is shown as not up to date. */
export const STALE_MS = 30_000;

/** How long ago, in words: "4s ago", "3 min ago", or the time if longer. */
export function ago(at: Date, now: number): string {
  const seconds = Math.max(0, Math.floor((now - at.getTime()) / 1000));
  if (seconds < 60) return `${seconds}s ago`;
  if (seconds < 3600) return `${Math.floor(seconds / 60)} min ago`;
  return `at ${at.toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' })}`;
}

interface Props {
  /** When the data was last loaded. */
  updatedAt: Date | null;
  /** Why the last refresh failed, if it did. */
  error?: string;
  staleMs?: number;
}

/**
 * How old a page's data is: a mint dot while it's live, amber once a refresh
 * has failed or it's older than it should be.
 */
export function Freshness({ updatedAt, error, staleMs = STALE_MS }: Props) {
  const [now, setNow] = useState(Date.now);
  useEffect(() => {
    const id = window.setInterval(() => setNow(Date.now()), 1000);
    return () => window.clearInterval(id);
  }, []);
  if (!updatedAt) return null;

  const live = !error && now - updatedAt.getTime() < staleMs;
  const when = ago(updatedAt, now);
  return (
    <span
      className={`freshness ${live ? 'live' : 'stale'}`}
      title={`Loaded at ${updatedAt.toLocaleTimeString()}${error ? `. The last refresh failed: ${error}` : ''}`}
    >
      <span className="freshness-dot" aria-hidden="true" />
      {live ? `Live · updated ${when}` : error ? `Couldn't refresh · updated ${when}` : `Updated ${when}`}
    </span>
  );
}

import { useEffect, useState } from 'react';

/**
 * Notices of what just happened, like a set that couldn't be called or seeds
 * published. They pop up in the bottom right of the tab that raised them,
 * and every one is kept in the notification hub. They're kept in this
 * browser's local storage, never on the server, so every tab of the site
 * open in it shares them.
 */
export interface Notice {
  id: string;
  at: string; // ISO time
  tone: Tone;
  text: string;
}

export type Tone = 'ok' | 'error' | 'warn' | 'info';

export const STORAGE_KEY = 'notifications';
const READ_KEY = 'notifications-read';
/** The most kept: older ones go. */
export const MAX_NOTICES = 100;
/** Notices older than this go, so last week's don't linger. */
const MAX_AGE_MS = 24 * 60 * 60_000;

type Listener = () => void;
const listeners = new globalThis.Set<Listener>();
/** Notices raised in this tab, to pop up here and not in the others. */
const raisedHere = new globalThis.Set<string>();

function read<T>(key: string, fallback: T): T {
  try {
    const raw = window.localStorage.getItem(key);
    return raw ? (JSON.parse(raw) as T) : fallback;
  } catch {
    return fallback; // broken or blocked storage: start again
  }
}

/** Every notice kept, newest first. */
export function notices(): Notice[] {
  const all = read<Notice[]>(STORAGE_KEY, []);
  const since = Date.now() - MAX_AGE_MS;
  return Array.isArray(all) ? all.filter(n => Date.parse(n.at) > since) : [];
}

function save(all: Notice[]) {
  try {
    window.localStorage.setItem(STORAGE_KEY, JSON.stringify(all.slice(0, MAX_NOTICES)));
  } catch {
    // Storage full or blocked: the notice still pops up here.
  }
  listeners.forEach(l => l());
}

let sequence = 0;

/** Tell the TO something happened. */
export function notify(tone: Tone, text: string): Notice {
  const notice = { id: `${Date.now()}-${++sequence}-${Math.random().toString(36).slice(2, 6)}`, at: new Date().toISOString(), tone, text };
  raisedHere.add(notice.id);
  save([notice, ...notices()]);
  return notice;
}

/** Whether a notice was raised in this tab, so pops up here. */
export const isFromHere = (id: string) => raisedHere.has(id);

/** Forget one notice. */
export function dismiss(id: string) {
  save(notices().filter(n => n.id !== id));
}

/** Forget them all, in every tab. */
export function clearNotices() {
  save([]);
}

/** When the hub was last opened: notices since then are new. */
export function readAt(): string {
  return read<string>(READ_KEY, '');
}

export function markRead() {
  try {
    window.localStorage.setItem(READ_KEY, JSON.stringify(new Date().toISOString()));
  } catch {
    // ignore
  }
  listeners.forEach(l => l());
}

/** For tests: forget this tab's notices too. */
export function resetNotices() {
  raisedHere.clear();
  window.localStorage.removeItem(STORAGE_KEY);
  window.localStorage.removeItem(READ_KEY);
  listeners.forEach(l => l());
}

/** The notices, kept current as this tab and others add them. */
export function useNotices() {
  const [state, setState] = useState(() => ({ all: notices(), readAt: readAt() }));
  useEffect(() => {
    const update = () => setState({ all: notices(), readAt: readAt() });
    // Another tab's change shows up as a storage event.
    const onStorage = (e: StorageEvent) => {
      if (e.key === null || e.key === STORAGE_KEY || e.key === READ_KEY) update();
    };
    listeners.add(update);
    window.addEventListener('storage', onStorage);
    update();
    return () => {
      listeners.delete(update);
      window.removeEventListener('storage', onStorage);
    };
  }, []);
  return state;
}

/** The newest notice, for tests. */
export const latestNotice = (): Notice | undefined => notices()[0];

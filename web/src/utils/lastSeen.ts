/**
 * What each page last loaded, by what it loaded it from (an API path with its
 * tournament), so that a page opened again, like switching from Report to
 * Attendees and back, shows it at once while it loads the latest. It lasts as
 * long as the browser tab.
 */
const seen = new Map<string, { value: unknown; at: Date }>();

/** The value last loaded for key, and when, if any. */
export function lastSeen<T>(key: string): { value: T; at: Date } | undefined {
  return seen.get(key) as { value: T; at: Date } | undefined;
}

/** Remember the value just loaded for key. */
export function remember<T>(key: string, value: T, at = new Date()) {
  seen.set(key, { value, at });
}

/** For tests: forget everything. */
export function forgetAll() {
  seen.clear();
}

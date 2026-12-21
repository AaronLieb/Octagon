import { useCallback, useEffect, useRef } from 'react';
import { COMPLETED, EventBracket, IN_PROGRESS, Set, Stream } from '../../types';
import { post } from '../../utils/api';
import { usePolling } from '../../utils/usePolling';

/** As often as the server asks start.gg anyway. */
export const REFRESH_MS = 5_000;
/** start.gg can take a few seconds to show what a report or call changed. */
export const FOLLOW_UP_MS = 4_000;
/** How long this page's own changes cover refreshes that don't show them yet. */
const PENDING_MS = 6 * REFRESH_MS;
/** How long a bracket started from this page shows as being set up, at most. */
export const SETTING_UP_MS = 3 * 60_000;

/** An event whose bracket can be started from the report page. */
export interface StartableEvent {
  event: string; // like "redemption-bracket"
  title: string;
  phase?: string; // the phase to start, like "Top 16" after pools; none for the bracket
}

/** Which bracket a start is for: an event, or a phase of one. */
const startKey = ({ event, phase }: StartableEvent) => (phase ? `${event} ${phase}` : event);

/** A tournament's sets, kept up to date. */
export function useSets(tournament: string, includeCompleted: boolean) {
  // The bracket view's sets come with the lists: start.gg is asked for them anyway.
  const query = new URLSearchParams({ tournament, includeCompleted: String(includeCompleted), bracket: 'true' });
  const { value, refresh, update, ...status } = usePolling<{
    sets?: Set[];
    warning?: string;
    building?: string[];
    startable?: StartableEvent[];
    streams?: Stream[];
    brackets?: EventBracket[];
  }>(`/api/sets?${query}`, tournament, REFRESH_MS);
  // Sets reported or started from this page, by ID, with when. A refresh that
  // started before the change still shows them as they were.
  const reported = useRef(new Map<number, number>());
  const started = useRef(new Map<number, number>());
  // Brackets started from this page, by event, until start.gg shows their sets.
  const startedBrackets = useRef(new Map<string, StartableEvent & { at: number }>());
  const followUp = useRef<number | undefined>(undefined);

  useEffect(() => () => window.clearTimeout(followUp.current), []);

  /** Show a change now, and look again once start.gg has caught up. */
  const refreshAfterChange = useCallback(() => {
    update(v => ({ ...v }));
    refresh();
    window.clearTimeout(followUp.current);
    followUp.current = window.setTimeout(refresh, FOLLOW_UP_MS);
  }, [refresh, update]);

  const markReported = useCallback((id: number) => {
    reported.current.set(id, Date.now());
    refreshAfterChange();
  }, [refreshAfterChange]);

  /** Mark a set as in progress on start.gg. Throws if that fails. */
  const startSet = useCallback(async (set: Set) => {
    started.current.set(set.id, Date.now());
    update(v => ({ ...v }));
    try {
      await post('/api/sets/start', { setId: set.id, entrant1: set.entrant1, entrant2: set.entrant2 });
    } catch (err) {
      started.current.delete(set.id);
      update(v => ({ ...v }));
      throw err;
    } finally {
      refreshAfterChange();
    }
  }, [refreshAfterChange, update]);

  /** Start an event's bracket on start.gg. Throws if that fails. */
  const startBracket = useCallback(async (bracket: StartableEvent) => {
    try {
      await post('/api/brackets/start', { tournament, event: bracket.event, ...(bracket.phase && { phase: bracket.phase }) });
      startedBrackets.current.set(startKey(bracket), { ...bracket, at: Date.now() });
    } finally {
      refreshAfterChange();
    }
  }, [tournament, refreshAfterChange]);

  const recent = (changes: Map<number, number>, id: number) => Date.now() - (changes.get(id) ?? 0) < PENDING_MS;
  const sets = value && (value.sets || [])
    .filter(set => set.state === COMPLETED || !recent(reported.current, set.id))
    .map(set => (recent(started.current, set.id) && set.state !== COMPLETED ? { ...set, state: IN_PROGRESS, startedAt: set.startedAt ?? new Date(started.current.get(set.id)!).toISOString() } : set));

  // A bracket just started may still look unstarted, or have no sets yet, for a
  // minute or so: show it as being set up until its sets arrive.
  const settingUp: string[] = [];
  startedBrackets.current.forEach(({ title, at, event, phase }, key) => {
    const redemption = event === 'redemption-bracket';
    const arrived = phase ? sets?.some(s => s.pool === phase) : sets?.some(s => s.isRedemption === redemption);
    if (Date.now() - at > SETTING_UP_MS || arrived) {
      startedBrackets.current.delete(key);
    } else {
      settingUp.push(title);
    }
  });
  const building = [...(value?.building ?? []), ...settingUp].filter((title, i, all) => all.indexOf(title) === i);

  return {
    ...status,
    sets,
    warning: value?.warning ?? '',
    building,
    streams: value?.streams ?? [],
    brackets: value?.brackets ?? [],
    startable: (value?.startable ?? []).filter(e => !startedBrackets.current.has(startKey(e))),
    refresh,
    markReported,
    startSet,
    startBracket,
  };
}

import React, { useContext, useEffect, useMemo, useRef, useState } from 'react';
import { BracketSet, BracketSlot, EventBracket, READY_STATES, STARTED_STATES, COMPLETED, ResultsResponse, Set } from '../../../types';
import { elapsed, LONG_SET_MS, useNow } from '../SetList';
import { COL, layoutBracket, SET_H, withoutUnplayedReset } from './layout';
import { findPlayer, predictor, setsOf } from './predict';
import { CallingContext, CallLabel } from '../calling';
import { usePolling } from '../../../utils/usePolling';
import { useTournament } from '../../../utils/tournament';
import { ordinal } from '../../Results';
import './Bracket.css';

const EVENT_KEY = 'report-bracket-event';
/** Whether predicted players show in every empty slot, not only the set hovered. */
const PREDICTIONS_KEY = 'report-bracket-predictions';
const RESULTS_REFRESH_MS = 30_000;
const REDEMPTION = 'redemption-bracket';

/** A tag's size class: long tags shrink before they're cut off. */
export function tagSize(name: string): string {
  if (name.length > 15) return 'longer';
  if (name.length > 11) return 'long';
  return '';
}

/** Whether a player in both sets reached `later` after losing `lost`. */
function after(later: BracketSet, lost: BracketSet, laterPhases: globalThis.Set<string>): boolean {
  if (later.phase !== lost.phase) return laterPhases.has(later.phase) && !laterPhases.has(lost.phase);
  if (lost.roundText === 'GF' || lost.roundText === 'GFR') return lost.roundText === 'GF' && later.roundText === 'GFR';
  if (later.round < 0) return lost.round > 0 || later.round < lost.round;
  return lost.round < 0 && later.roundText === 'GF';
}

/**
 * The slot and placement of the player a set knocked out: undefined unless its
 * loser is out and played no set after it.
 */
export function knockedOut(sets: BracketSet[], set: BracketSet, placements: Map<string, number>): [number, number] | undefined {
  if (set.state !== COMPLETED || !set.winner) return undefined;
  const slot = set.winner === 1 ? 1 : 0;
  const id = set.slots[slot].player?.id;
  const placement = id === undefined ? undefined : placements.get(String(id));
  if (!placement) return undefined;
  const laterPhases = new globalThis.Set(sets.filter(s => s.slots.some(o => o.seedId || o.fromPool)).map(s => s.phase));
  const played = (s: BracketSet) => s.state === COMPLETED || STARTED_STATES.includes(s.state);
  const goesOn = sets.some(s => s !== set && played(s) && s.slots.some(o => o.player?.id === id) && after(s, set, laterPhases));
  return goesOn ? undefined : [slot, placement];
}

interface BracketProps {
  brackets: EventBracket[];
  /** The report page's sets, which show a call or report from this page before start.gg does. */
  sets: Set[] | null;
  onSelectSet: (set: Set) => void;
  onStartSet: (set: Set) => void;
}

export const isSideBracket = (event: string) => event !== 'ultimate-singles' && event !== 'redemption-bracket';

/** The set to report for a set in the bracket, if it has both players. */
export function reportable(bracket: EventBracket, set: BracketSet, listed?: Set): Set | undefined {
  if (listed) return listed;
  const [a, b] = set.slots;
  if (!set.setId || !a.player || !b.player || !a.entrant || !b.entrant) return undefined;
  return {
    id: set.setId,
    player1: a.player,
    player2: b.player,
    round: set.roundText,
    state: set.state,
    entrant1: a.entrant,
    entrant2: b.entrant,
    isRedemption: bracket.event === 'redemption-bracket',
    event: bracket.event,
    sideBracket: isSideBracket(bracket.event) ? bracket.title : undefined,
    pool: set.pool ?? (bracket.sets.some(s => s.phase !== set.phase) ? set.phase : undefined),
    startedAt: set.startedAt,
    stream: set.stream,
  };
}

export function Bracket({ brackets, sets, onSelectSet, onStartSet }: BracketProps) {
  const calling = useContext(CallingContext);
  const [chosen, setChosen] = useState(() => sessionStorage.getItem(EVENT_KEY) ?? '');
  const [showPredicted, setShowPredicted] = useState(() => localStorage.getItem(PREDICTIONS_KEY) === 'true');
  const togglePredicted = () => {
    localStorage.setItem(PREDICTIONS_KEY, String(!showPredicted));
    setShowPredicted(!showPredicted);
  };
  const [query, setQuery] = useState('');
  const [step, setStep] = useState(0);
  const [flash, setFlash] = useState(0);
  const searchRef = useRef<HTMLInputElement>(null);
  const now = useNow();
  const [tournament] = useTournament();

  const bracket = brackets.find(b => b.event === chosen) ?? brackets[0];
  const choose = (event: string) => {
    setChosen(event);
    sessionStorage.setItem(EVENT_KEY, event);
  };

  // "/" goes to the search, unless typing somewhere else. The lists' search
  // has the cursor when the page opens, so an empty box doesn't count.
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const el = e.target as HTMLElement | null;
      const field = el as HTMLInputElement | null;
      const typing = el && el !== searchRef.current &&
        (el.isContentEditable || el.tagName === 'TEXTAREA' || el.tagName === 'SELECT' || (el.tagName === 'INPUT' && ['text', 'search', 'number'].includes(field!.type) && field!.value !== ''));
      if (el === searchRef.current) return;
      if (e.key === '/' && !typing && !e.metaKey && !e.ctrlKey && !e.altKey) {
        e.preventDefault();
        searchRef.current?.focus();
        searchRef.current?.scrollIntoView?.({ block: 'center' });
      }
    };
    document.addEventListener('keydown', onKey);
    return () => document.removeEventListener('keydown', onKey);
  }, []);

  const name = bracket ? findPlayer(bracket.sets, query) : undefined;
  // A player who is only in the other event is looked for there, as the
  // search is typed. Not after: then the TO chose the event shown.
  const search = (next: string) => {
    setQuery(next);
    setStep(0);
    if (!next.trim() || !bracket || findPlayer(bracket.sets, next)) return;
    const elsewhere = brackets.find(b => findPlayer(b.sets, next));
    if (elsewhere) choose(elsewhere.event);
  };

  const redemption = bracket?.event === REDEMPTION;
  const { value: results } = usePolling<ResultsResponse>(
    `/api/results?${new URLSearchParams({ tournament, redemption: String(redemption) })}`, `results ${tournament}`, RESULTS_REFRESH_MS);
  const placements = useMemo(() => {
    const out = new Map<string, number>();
    const hasStandings = bracket && (redemption || bracket.event === 'ultimate-singles');
    for (const s of (hasStandings && results?.standings) || []) {
      if (s.status === 'out' && s.placement) out.set(s.id, s.placement);
    }
    return out;
  }, [bracket, redemption, results]);

  const predicted = useMemo(() => (bracket ? predictor(bracket.sets) : () => undefined), [bracket]);
  const sections = useMemo(
    () => (bracket ? layoutBracket(bracket.sets, 'sourceOf' in predicted ? predicted.sourceOf : undefined) : []),
    [bracket, predicted],
  );
  const found = bracket && name ? setsOf(withoutUnplayedReset(bracket.sets), name) : [];
  const target = found.length ? found[step % found.length] : undefined;
  const listed = useMemo(() => new Map((sets ?? []).map(s => [s.id, s])), [sets]);

  const targetRef = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (!target) return;
    const reduce = window.matchMedia?.('(prefers-reduced-motion: reduce)').matches;
    targetRef.current?.scrollIntoView?.({ behavior: reduce ? 'auto' : 'smooth', block: 'center', inline: 'center' });
    // eslint-disable-next-line react-hooks/exhaustive-deps -- only when another set is found or flashed
  }, [target?.id, flash]);

  if (!bracket) return null;

  const onKeyDown = (e: React.KeyboardEvent<HTMLInputElement>) => {
    if (e.key === 'Enter') {
      setStep(s => s + 1);
      setFlash(f => f + 1);
    } else if (e.key === 'Escape') {
      setQuery('');
      setStep(0);
    } else {
      return;
    }
    e.preventDefault();
    e.stopPropagation();
  };

  const slotRow = (set: BracketSet, slot: BracketSlot, i: number, placed?: number) => {
    const won = set.winner === i + 1;
    const lost = !!set.winner && !won;
    // An empty slot shows who is expected there while the set is hovered.
    const likely = predicted(set, slot);
    const shown = slot.player ?? likely;
    const seed = slot.player ? slot.seed : likely?.seed;
    return (
      <span key={i} className={`bk-slot ${slot.player ? '' : 'empty'} ${likely ? 'predicted' : ''} ${won ? 'won' : ''} ${lost ? 'lost' : ''}`}>
        <span className="bk-seed">{shown && seed ? seed : ''}</span>
        <span className={`bk-tag ${tagSize(shown?.name ?? '')}`} title={shown?.name}>{shown?.name ?? ''}</span>
        {placed && <span className="bk-placed">Out · {ordinal(placed)}</span>}
        <span className="bk-score">{set.state === COMPLETED ? set.scores?.[i] ?? (won ? 'W' : '') : ''}</span>
      </span>
    );
  };

  const card = (set: BracketSet, x: number, y: number) => {
    const list = set.setId ? listed.get(set.setId) : undefined;
    const state = set.state === COMPLETED ? set.state : list?.state ?? set.state;
    const startedAt = list?.startedAt ?? set.startedAt;
    const toReport = reportable(bracket, set, list);
    const done = state === COMPLETED;
    const playing = !done && STARTED_STATES.includes(state);
    const callable = !!toReport && !done && READY_STATES.includes(state);
    const time = playing && startedAt ? elapsed(startedAt, now) : '';
    const long = playing && !!startedAt && now - Date.parse(startedAt) > LONG_SET_MS;
    const isTarget = set === target;
    const theirs = !!name && set.slots.some(slot => slot.player?.name === name);
    const className = [
      'bk-card', done && 'done', playing && 'playing', (callable || time || (set.stream && !done)) && 'has-side',
      callable && toReport && 'has-call',
      theirs && 'theirs', isTarget && `found flash-${flash % 2}`, toReport && 'clickable',
    ].filter(Boolean).join(' ');
    const players = `${set.slots[0].player?.name ?? 'to be decided'} vs ${set.slots[1].player?.name ?? 'to be decided'}`;
    const out = knockedOut(bracket.sets, set, placements);
    const body = (
      <>
        {set.slots.map((slot, i) => slotRow(set, slot, i, out?.[0] === i ? out[1] : undefined))}
        {(time || (set.stream && !done)) && (
          <span className="bk-side">
            {set.stream && playing && <span className="bk-live" title={set.stream.name}>LIVE</span>}
            {set.stream && !done && !playing && (
              <span className="bk-live queued" title={`On ${set.stream.name}'s stream queue, not called yet`}>
                {/* Beside a Call button there's only room for the dot. */}
                {!(callable && toReport) && 'LIVE'}
              </span>
            )}
            {time && <span className={`bk-time ${long ? 'long' : ''}`}>{time}</span>}
          </span>
        )}
      </>
    );
    return (
      <div
        key={set.id}
        ref={isTarget ? targetRef : undefined}
        className="bk-set"
        style={{ left: x, top: y, width: COL, height: SET_H }}
        data-set={set.id}
      >
        {toReport ? (
          <button type="button" className={className} onClick={() => onSelectSet(toReport)} aria-label={`Report ${players}, ${set.roundText}${out ? `, ${set.slots[out[0]].player?.name} out in ${ordinal(out[1])}` : ''}`}>
            {body}
          </button>
        ) : (
          <div className={className}>{body}</div>
        )}
        {callable && toReport && (
          <button type="button" className="bk-call" onClick={() => onStartSet(toReport)} aria-label={`Call ${players}`}
            aria-busy={calling.ids.has(toReport.id)} disabled={calling.ids.has(toReport.id)}>
            <CallLabel calling={calling.ids.has(toReport.id)} busy={calling.busy} />
          </button>
        )}
      </div>
    );
  };

  return (
    <section className={`bracket-view${showPredicted ? ' show-predicted' : ''}`} aria-labelledby="bracket-heading">
      <div className="bracket-header">
        <h2 id="bracket-heading">Bracket</h2>
        {brackets.length > 1 && (
          <div className="filter-chips" role="group" aria-label="Event">
            {brackets.map(b => (
              <button key={b.event} type="button" aria-pressed={b === bracket} onClick={() => choose(b.event)}>
                {b.title}
              </button>
            ))}
          </div>
        )}
        <div className="bracket-tools">
        <button type="button" className="bracket-predictions" aria-pressed={showPredicted} onClick={togglePredicted}
          title="Show who is expected in every empty slot, by seed">
          <svg width="16" height="16" viewBox="0 0 16 16" aria-hidden="true">
            <path d="M1.5 8s2.4-4.5 6.5-4.5S14.5 8 14.5 8s-2.4 4.5-6.5 4.5S1.5 8 1.5 8z" fill="none" stroke="currentColor" strokeWidth="1.4" />
            <circle cx="8" cy="8" r="2" fill="currentColor" />
          </svg>
          Predictions
        </button>
        <label className="bracket-search">
          <input
            ref={searchRef}
            type="search"
            value={query}
            onChange={e => search(e.target.value)}
            onKeyDown={onKeyDown}
            placeholder="Find a player"
            aria-label="Find a player in the bracket"
            autoComplete="off"
            autoCorrect="off"
            spellCheck={false}
          />
          <kbd aria-hidden="true">/</kbd>
        </label>
        </div>
      </div>

      {sections.map(section => (
        <div key={section.side} className="bracket-section">
          {/* A single elimination bracket is all winners. */}
          {sections.length > 1 && <h3>{section.side === 'winners' ? 'Winners' : 'Losers'}</h3>}
          <div className="bracket-scroll">
            <div className="bracket-canvas" style={{ width: section.width, height: section.height }}>
              {section.boxes.map(box => (
                <div key={box.label} className="bk-pool" style={{ left: box.x, top: box.y, width: box.w, height: box.h }}>
                  <span className="bk-pool-label">{box.label}</span>
                </div>
              ))}
              {section.headers.map((h, i) => (
                <div key={i} className="bk-round" style={{ left: h.x, width: COL }}>{h.label}</div>
              ))}
              {section.lines.map((l, i) => (
                <div key={i} className="bk-line" style={{ left: l.x, top: l.y, width: l.w, height: l.h }} />
              ))}
              {section.sets.map(p => card(p.set, p.x, p.y))}
            </div>
          </div>
        </div>
      ))}
    </section>
  );
}

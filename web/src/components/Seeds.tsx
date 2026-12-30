import React, { SetStateAction, useCallback, useEffect, useRef, useState } from 'react';
import { useTournament } from '../utils/tournament';
import { errorMessage, post } from '../utils/api';
import { ErrorMessage } from './common/LoadingError';
import { SeedResult, UnresolvedConflict } from '../types';
import './Seeds.css';
import { SeedPreflight } from './SeedPreflight';
import { biasMeaning, biasText } from '../utils/bias';
import { lastSeen, remember } from '../utils/lastSeen';

const EVENTS = [
  { redemption: false, name: 'Ultimate Singles' },
  { redemption: true, name: 'Redemption Bracket' },
];

interface Seeding {
  event: string;
  seeds: SeedResult[];
  unresolved: UnresolvedConflict[];
  /** The seeding as generated, to go back to after changing it by hand. */
  generated: { seeds: SeedResult[]; unresolved: UnresolvedConflict[] };
  /** The order last published to start.gg, and when: the seeds as shown are on start.gg if it is theirs. */
  published?: { order: string; at: string };
}

/** How long after the last change by keyboard a seeding is checked. */
export const CHECK_DELAY_MS = 300;

/** Moves a seed from one place to another, renumbering them all. */
export function moveSeed(seeds: SeedResult[], from: number, to: number) {
  const out = [...seeds];
  const [moving] = out.splice(from, 1);
  out.splice(to, 0, moving);
  return out.map((s, i) => ({ ...s, seed: i + 1 }));
}

const order = (seeds: SeedResult[]) => seeds.map(s => s.id).join(' ');

/** How many seeds conflicts moved a player: positive is up, to a better seed. */
export const moved = (s: SeedResult) => (s.ratingSeed ? s.ratingSeed - s.seed : 0);

const plural = (n: number, one: string, many = `${one}s`) => `${n} ${n === 1 ? one : many}`;

/** What a conflict is, like "p2" for a conflict or "r1" for a set request. */
const priorityLabel = (u: UnresolvedConflict) => (u.request ? `r${-u.priority}` : `p${u.priority}`);

/** Where its players meet, for the TO. */
function whereTheyMeet(u: UnresolvedConflict) {
  const [first] = u.meets;
  if (u.request) {
    const wanted = u.round ? `in ${u.round}` : 'at all';
    return first ? `wanted ${wanted}, they meet in ${first}` : `wanted ${wanted}, they never meet`;
  }
  return first ? `they meet in ${first}` : '';
}

const REDEMPTION_KEY = 'seeds redemption';

const Seeds: React.FC = () => {
  const [tournament] = useTournament();
  // Opened again, the page has the event and seeds it had, changes by hand too.
  const [redemption, setRedemptionState] = useState(() => lastSeen<boolean>(REDEMPTION_KEY)?.value ?? false);
  const setRedemption = (r: boolean) => {
    remember(REDEMPTION_KEY, r);
    setRedemptionState(r);
  };
  const seedingKey = `seeding ${tournament} ${redemption}`;
  const [seeding, setSeedingState] = useState<Seeding | null>(() => lastSeen<Seeding | null>(seedingKey)?.value ?? null);
  const setSeeding = useCallback((next: SetStateAction<Seeding | null>) => setSeedingState(prev => {
    const value = typeof next === 'function' ? next(prev) : next;
    remember(seedingKey, value);
    return value;
  }), [seedingKey]);
  const [generating, setGenerating] = useState(false);
  const [publishing, setPublishing] = useState(false);
  const [published, setPublished] = useState('');
  const [error, setError] = useState('');
  const [checking, setChecking] = useState(false);
  const [dragging, setDragging] = useState<string | null>(null);
  // Read the check again after each seeding: people enter and check in meanwhile.
  const [generations, setGenerations] = useState(0);
  // Only the latest check's answer counts.
  const checkSeq = useRef(0);
  const checkTimer = useRef<number | undefined>(undefined);
  const dragStart = useRef('');
  const tbody = useRef<HTMLTableSectionElement>(null);

  // A seeding is for one tournament and event.
  useEffect(() => {
    setSeedingState(lastSeen<Seeding | null>(seedingKey)?.value ?? null);
    setPublished('');
    setError('');
    checkSeq.current++;
    setChecking(false);
  }, [seedingKey]);

  useEffect(() => () => window.clearTimeout(checkTimer.current), []);

  const eventName = EVENTS.find(e => e.redemption === redemption)!.name;

  const generate = async () => {
    setGenerating(true);
    setError('');
    setPublished('');
    try {
      const data = await post<{ seeds?: SeedResult[]; unresolved?: UnresolvedConflict[] }>('/api/seed', { tournament, redemption });
      const generated = { seeds: data.seeds ?? [], unresolved: data.unresolved ?? [] };
      checkSeq.current++;
      setChecking(false);
      setSeeding({ event: eventName, ...generated, generated });
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setGenerating(false);
      setGenerations(n => n + 1);
    }
  };

  const publish = async () => {
    if (!seeding) return;
    setPublishing(true);
    setError('');
    try {
      await post('/api/seed/publish', { tournament, redemption, players: seeding.seeds });
      const done = { order: order(seeding.seeds), at: new Date().toISOString() };
      setSeeding(s => s && { ...s, published: done });
      setPublished(`Published ${plural(seeding.seeds.length, 'seed')} to ${seeding.event} on start.gg.`);
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setPublishing(false);
    }
  };

  /** Checks a seeding changed by hand for conflicts. */
  const check = async (seeds: SeedResult[]) => {
    window.clearTimeout(checkTimer.current);
    const seq = ++checkSeq.current;
    setChecking(true);
    try {
      const data = await post<{ unresolved?: UnresolvedConflict[] }>('/api/seed/check', {
        tournament, redemption, players: seeds.map(({ id, name }) => ({ id, name })),
      });
      if (seq !== checkSeq.current) return;
      setSeeding(s => s && order(s.seeds) === order(seeds) ? { ...s, unresolved: data.unresolved ?? [] } : s);
      setError('');
    } catch (err) {
      if (seq === checkSeq.current) setError(`Couldn't check the new order for conflicts: ${errorMessage(err)}`);
    } finally {
      if (seq === checkSeq.current) setChecking(false);
    }
  };

  /** Moves a player by keyboard, and checks the new order once the keys stop. */
  const moveByKey = (from: number, to: number) => {
    if (!seeding || to < 0 || to >= seeding.seeds.length || from === to) return;
    const seeds = moveSeed(seeding.seeds, from, to);
    setSeeding({ ...seeding, seeds });
    setPublished('');
    window.clearTimeout(checkTimer.current);
    checkSeq.current++; // an earlier answer is about another order
    setChecking(true);
    checkTimer.current = window.setTimeout(() => check(seeds), CHECK_DELAY_MS);
  };

  const revert = () => {
    if (!seeding) return;
    window.clearTimeout(checkTimer.current);
    checkSeq.current++;
    setChecking(false);
    setSeeding({ ...seeding, ...seeding.generated });
  };

  // Dragging: by mouse, pen or touch, from the handle at the start of the row.
  const onDragStart = (e: React.PointerEvent, id: string) => {
    if (e.button > 0 || !seeding) return; // the main button, or a touch
    e.preventDefault();
    e.currentTarget.setPointerCapture?.(e.pointerId);
    dragStart.current = order(seeding.seeds);
    setDragging(id);
  };

  const onDragMove = (e: React.PointerEvent) => {
    if (!dragging || !seeding || !tbody.current) return;
    const rows = Array.from(tbody.current.rows);
    const y = e.clientY;
    // Several moves can come between renders, so work from the latest order.
    setSeeding(current => {
      if (!current) return current;
      const from = current.seeds.findIndex(s => s.id === dragging);
      // The place to move to is after every other row whose middle is above the pointer.
      let to = 0;
      rows.forEach((row, i) => {
        const box = row.getBoundingClientRect();
        if (i !== from && y > box.top + box.height / 2) to++;
      });
      return from === to ? current : { ...current, seeds: moveSeed(current.seeds, from, to) };
    });
  };

  const onDragEnd = () => {
    if (!dragging || !seeding) return;
    setDragging(null);
    if (order(seeding.seeds) !== dragStart.current) check(seeding.seeds);
  };

  const onHandleKey = (e: React.KeyboardEvent, i: number) => {
    const to = { ArrowUp: i - 1, ArrowDown: i + 1 }[e.key];
    if (to === undefined) return;
    e.preventDefault();
    moveByKey(i, to);
  };

  const seeds = seeding?.seeds ?? [];
  // Published as shown: moving a seed since means start.gg has another order.
  const isPublished = !!seeding?.published && seeding.published.order === order(seeds);
  const edited = !!seeding && order(seeding.seeds) !== order(seeding.generated.seeds);
  const unresolved = seeding?.unresolved ?? [];
  // The unresolved conflicts each player is in, by player ID.
  const conflictsOf = new Map<string, UnresolvedConflict[]>();
  for (const u of unresolved) {
    for (const p of u.players) conflictsOf.set(p.id, [...(conflictsOf.get(p.id) ?? []), u]);
  }
  const movedCount = seeds.filter(s => moved(s) !== 0).length;
  const biased = seeds.filter(s => s.bias).length;
  const unrated = seeds.filter(s => s.unrated);

  return (
    <div className="page-container seeds">
      <div className="seeds-header">
        <h1>Seeding</h1>
        <div className="event-switch" role="group" aria-label="Event">
          {EVENTS.map(e => (
            <button
              key={e.name}
              type="button"
              className={`btn btn-secondary ${redemption === e.redemption ? 'chosen' : ''}`}
              aria-pressed={redemption === e.redemption}
              disabled={generating || publishing}
              onClick={() => setRedemption(e.redemption)}
            >
              {e.name}
            </button>
          ))}
        </div>
        <button type="button" className="btn btn-primary generate" disabled={generating || publishing} onClick={generate}>
          {generating ? <><span className="spinner" aria-hidden="true" /> Seeding…</> : seeding ? 'Generate again' : 'Generate seeds'}
        </button>
      </div>

      {error && <ErrorMessage message={error} />}
      {published && (
        <p className="seeds-published" role="status">
          {published}
          <button type="button" className="dismiss" aria-label="Dismiss" onClick={() => setPublished('')}>×</button>
        </p>
      )}

      <SeedPreflight tournament={tournament} redemption={redemption} refresh={generations} />

      {generating && !seeding && <p className="seeds-empty">Fetching ratings and resolving conflicts…</p>}

      {seeding && (
        <>
          <p className="seeds-summary" aria-label="Summary">
            <span>{plural(seeds.length, 'player')}</span>
            <span>{plural(movedCount, 'moved', 'moved')}{edited ? '' : ' for conflicts'}</span>
            {unresolved.length > 0 && <span className="bad">{unresolved.length} unresolved</span>}
            {biased > 0 && <span>{plural(biased, 'bias', 'biases')}</span>}
            {unrated.length > 0 && <span className="warn">{unrated.length} without a rating</span>}
            {edited && (
              <span className="edited">
                Changed by hand
                <button type="button" className="link-button" disabled={publishing} onClick={revert}>Undo changes</button>
              </span>
            )}
            {checking && <span className="checking" role="status"><span className="spinner" aria-hidden="true" /> Checking conflicts…</span>}
          </p>
          <p className="seeds-hint">Drag players by ⠿ to reorder them, or focus it and use the arrow keys. Conflicts are checked again after each change.</p>

          {unrated.length > 0 && (
            <p className="seeds-warning" role="status">
              Couldn't fetch a rating for {unrated.map(s => s.name).join(', ')}, so they're seeded as 0. Check
              where they belong before publishing.
            </p>
          )}

          {unresolved.length > 0 && (
            <section className="unresolved" aria-label="Unresolved conflicts">
              <h2>{edited ? `${plural(unresolved.length, 'conflict')} in this order` : `${plural(unresolved.length, "conflict couldn't", "conflicts couldn't")} be avoided`}</h2>
              <ul>
                {unresolved.map((u, i) => (
                  <li key={i}>
                    <span className={`tag ${u.request ? 'request' : 'conflict'}`}>{priorityLabel(u)}</span>
                    <strong>{u.players.map(p => p.name).join(' vs ')}</strong>
                    {u.reason && <span className="reason">{u.reason}</span>}
                    {whereTheyMeet(u) && <span className="meets">{whereTheyMeet(u)}</span>}
                  </li>
                ))}
              </ul>
            </section>
          )}

          <table className="table seeds-table">
            <thead>
              <tr>
                <th className="col-handle"><span className="visually-hidden">Reorder</span></th>
                <th className="col-seed">Seed</th>
                <th>Player</th>
                <th className="col-moved" title="Seeds moved from rating order, by conflicts or by hand">Moved</th>
                <th className="col-rating">Rating</th>
              </tr>
            </thead>
            <tbody ref={tbody}>
              {seeds.map((s, i) => {
                const theirs = conflictsOf.get(s.id) ?? [];
                const n = moved(s);
                return (
                  <tr key={s.id} className={[theirs.length ? 'has-conflict' : '', dragging === s.id ? 'dragging' : ''].join(' ').trim() || undefined}>
                    <td className="col-handle">
                      <button
                        type="button"
                        className="drag-handle"
                        aria-label={`Move ${s.name}, seed ${s.seed}`}
                        title="Drag to reorder, or use the arrow keys"
                        disabled={generating || publishing}
                        onPointerDown={e => onDragStart(e, s.id)}
                        onPointerMove={onDragMove}
                        onPointerUp={onDragEnd}
                        onPointerCancel={onDragEnd}
                        onKeyDown={e => onHandleKey(e, i)}
                      >⠿</button>
                    </td>
                    <td className="col-seed">{s.seed}</td>
                    <td className="col-player"><div className="player-cell">
                      <span className="name">{s.name}</span>
                      {theirs.map((u, i) => {
                        const others = u.players.filter(p => p.id !== s.id).map(p => p.name).join(', ');
                        return (
                          <span key={i} className={`tag ${u.request ? 'request' : 'conflict'}`} title={[u.reason, whereTheyMeet(u)].filter(Boolean).join(': ')}>
                            {u.request ? `wants ${others}` : `meets ${others}`}
                          </span>
                        );
                      })}
                      {s.bias && (
                        <span className="tag bias" title={biasTitle(s.bias)}>
                          {biasText(s.bias.spr)} SPR Bias
                        </span>
                      )}
                      {s.unrated && <span className="tag unrated">no rating</span>}
                    </div></td>
                    <td className="col-moved">
                      {n > 0 && <span className="up" aria-label={`up ${n}`}>↑{n}</span>}
                      {n < 0 && <span className="down" aria-label={`down ${-n}`}>↓{-n}</span>}
                    </td>
                    <td className="col-rating">{s.rating.toFixed(1)}</td>
                  </tr>
                );
              })}
            </tbody>
          </table>

          {seeds.length > 0 && (
            <div className="seeds-publish">
              {isPublished && seeding.published && (
                <span className="seeds-published-note" role="status">
                  {plural(seeds.length, 'seed')} on start.gg since{' '}
                  {new Date(seeding.published.at).toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' })}
                </span>
              )}
              <button type="button" className={`btn btn-success ${isPublished ? 'published' : ''}`} disabled={generating || publishing}
                onClick={publish} title={isPublished ? 'Publish this order to start.gg again' : undefined}>
                {publishing ? 'Publishing…' : isPublished ? '✓ Published' : 'Publish to start.gg'}
              </button>
            </div>
          )}
        </>
      )}
    </div>
  );
};

function biasTitle(bias: NonNullable<SeedResult['bias']>) {
  const parts = [biasMeaning(bias.spr)]; // the reason is on the conflicts page
  if (bias.expiration) parts.push(`until ${new Date(bias.expiration).toLocaleDateString()}`);
  return parts.join(': ');
}

export default Seeds;

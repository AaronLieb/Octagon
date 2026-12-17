import React, { useEffect, useState } from 'react';
import { useTournament } from '../utils/tournament';
import { errorMessage, post } from '../utils/api';
import { ErrorMessage } from './common/LoadingError';
import { SeedResult, UnresolvedConflict } from '../types';
import './Seeds.css';

const EVENTS = [
  { redemption: false, name: 'Ultimate Singles' },
  { redemption: true, name: 'Redemption Bracket' },
];

interface Seeding {
  event: string;
  seeds: SeedResult[];
  unresolved: UnresolvedConflict[];
}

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

const Seeds: React.FC = () => {
  const [tournament] = useTournament();
  const [redemption, setRedemption] = useState(false);
  const [seeding, setSeeding] = useState<Seeding | null>(null);
  const [generating, setGenerating] = useState(false);
  const [confirming, setConfirming] = useState(false);
  const [publishing, setPublishing] = useState(false);
  const [published, setPublished] = useState('');
  const [error, setError] = useState('');

  // A seeding is for one tournament and event.
  useEffect(() => {
    setSeeding(null);
    setConfirming(false);
    setPublished('');
    setError('');
  }, [tournament, redemption]);

  const eventName = EVENTS.find(e => e.redemption === redemption)!.name;

  const generate = async () => {
    setGenerating(true);
    setError('');
    setPublished('');
    setConfirming(false);
    try {
      const data = await post<{ seeds?: SeedResult[]; unresolved?: UnresolvedConflict[] }>('/api/seed', { tournament, redemption });
      setSeeding({ event: eventName, seeds: data.seeds ?? [], unresolved: data.unresolved ?? [] });
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setGenerating(false);
    }
  };

  const publish = async () => {
    if (!seeding) return;
    setPublishing(true);
    setError('');
    try {
      await post('/api/seed/publish', { tournament, redemption, players: seeding.seeds });
      setPublished(`Published ${plural(seeding.seeds.length, 'seed')} to ${seeding.event} on start.gg.`);
      setConfirming(false);
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setPublishing(false);
    }
  };

  const seeds = seeding?.seeds ?? [];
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

      {!seeding && !generating && (
        <p className="seeds-empty">
          Seeds {eventName} by SchuStats rating, then moves players apart who shouldn't meet early: last week's
          matchups and the conflicts on the Conflicts page. Nothing changes on start.gg until you publish.
        </p>
      )}
      {generating && !seeding && <p className="seeds-empty">Fetching ratings and resolving conflicts…</p>}

      {seeding && (
        <>
          <p className="seeds-summary" aria-label="Summary">
            <span>{plural(seeds.length, 'player')}</span>
            <span>{plural(movedCount, 'moved', 'moved')} for conflicts</span>
            {unresolved.length > 0 && <span className="bad">{unresolved.length} unresolved</span>}
            {biased > 0 && <span>{plural(biased, 'bias', 'biases')}</span>}
            {unrated.length > 0 && <span className="warn">{unrated.length} without a rating</span>}
          </p>

          {unrated.length > 0 && (
            <p className="seeds-warning" role="status">
              Couldn't fetch a rating for {unrated.map(s => s.name).join(', ')}, so they're seeded as 0. Check
              where they belong before publishing.
            </p>
          )}

          {unresolved.length > 0 && (
            <section className="unresolved" aria-label="Unresolved conflicts">
              <h2>{plural(unresolved.length, "conflict couldn't", "conflicts couldn't")} be avoided</h2>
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
                <th className="col-seed">Seed</th>
                <th>Player</th>
                <th className="col-moved" title="Seeds moved by conflicts">Moved</th>
                <th className="col-rating">Rating</th>
              </tr>
            </thead>
            <tbody>
              {seeds.map(s => {
                const theirs = conflictsOf.get(s.id) ?? [];
                const n = moved(s);
                return (
                  <tr key={s.id} className={theirs.length ? 'has-conflict' : ''}>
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
                          ×{s.bias.ratio}{s.bias.reason && <span className="bias-reason"> {s.bias.reason}</span>}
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
              {!confirming ? (
                <button type="button" className="btn btn-success" disabled={generating} onClick={() => { setConfirming(true); setPublished(''); }}>
                  Publish to start.gg
                </button>
              ) : (
                <span className="publish-confirm" role="group" aria-label="Confirm publishing">
                  <span>
                    Replace {seeding.event}'s seeding on start.gg with these {seeds.length}
                    {unresolved.length > 0 ? `, with ${plural(unresolved.length, 'unresolved conflict')}` : ''}?
                  </span>
                  <button type="button" className="btn btn-success" disabled={publishing} onClick={publish}>
                    {publishing ? 'Publishing…' : 'Publish'}
                  </button>
                  <button type="button" className="btn btn-secondary" disabled={publishing} onClick={() => setConfirming(false)}>
                    Cancel
                  </button>
                </span>
              )}
            </div>
          )}
        </>
      )}
    </div>
  );
};

function biasTitle(bias: NonNullable<SeedResult['bias']>) {
  const parts = [`Rating × ${bias.ratio}`];
  if (bias.reason) parts.push(bias.reason);
  if (bias.expiration) parts.push(`until ${new Date(bias.expiration).toLocaleDateString()}`);
  return parts.join(': ');
}

export default Seeds;

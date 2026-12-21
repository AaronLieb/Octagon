import React, { useCallback, useEffect, useState } from 'react';
import { useTournament } from '../utils/tournament';
import { api, errorMessage, post } from '../utils/api';
import { ErrorMessage } from './common/LoadingError';
import { Attendee, Bias, Conflict } from '../types';
import './Conflicts.css';
import { MAX_BIAS_SPR, biasMeaning, biasText } from '../utils/bias';

const DAY = 24 * 60 * 60 * 1000;
/** How long a conflict or bias lasts, from now. */
export const EXPIRIES = [
  { label: 'Never', ms: 0 },
  { label: '1 day', ms: DAY },
  { label: '1 week', ms: 7 * DAY },
  { label: '4 weeks', ms: 28 * DAY },
  { label: '3 months', ms: 91 * DAY },
];
const ROUNDS = ['WR1', 'WR2', 'WR3', 'WR4', 'WR5', 'LR1', 'LR2', 'LR3', 'LR4', 'LR5', 'LR6'];
const STRICTNESS = [1, 2, 3];

type Player = { id: string; name: string };
type Kind = 'apart' | 'play';

const expiresAt = (ms: number) => (ms ? new Date(Date.now() + ms).toISOString() : null);
const shortDate = (iso: string) => new Date(iso).toLocaleDateString([], { month: 'short', day: 'numeric', year: 'numeric' });
const dateTime = (iso: string) => new Date(iso).toLocaleString([], { dateStyle: 'medium', timeStyle: 'short' });

/** Picks players from the tournament's attendees, as removable chips. */
function PlayerPicker({ players, attendees, max, onChange, label }: {
  players: Player[]; attendees: Attendee[]; max?: number; onChange: (p: Player[]) => void; label: string;
}) {
  const chosen = new Set(players.map(p => p.id));
  const full = max !== undefined && players.length >= max;
  return (
    <div className="player-picker">
      {players.map(p => (
        <span key={p.id} className="chip">
          {p.name}
          <button type="button" aria-label={`Remove ${p.name}`} onClick={() => onChange(players.filter(q => q.id !== p.id))}>×</button>
        </span>
      ))}
      <select
        className="input"
        aria-label={label}
        value=""
        disabled={full}
        onChange={e => {
          const a = attendees.find(a => a.playerId === e.target.value);
          if (a) onChange([...players, { id: a.playerId, name: a.gamerTag }]);
        }}
      >
        <option value="">{full ? `${max} players chosen` : players.length ? 'Add another player…' : 'Add a player…'}</option>
        {attendees.filter(a => !chosen.has(a.playerId)).map(a => (
          <option key={a.playerId} value={a.playerId}>{a.gamerTag}</option>
        ))}
      </select>
    </div>
  );
}

function Segmented<T extends string | number>({ label, value, options, onChange }: {
  label: string; value: T; options: { value: T; label: string; className?: string }[]; onChange: (v: T) => void;
}) {
  return (
    <div className="segmented" role="group" aria-label={label}>
      {options.map(o => (
        <button
          key={String(o.value)}
          type="button"
          className={`btn btn-secondary ${o.className ?? ''} ${value === o.value ? 'chosen' : ''}`}
          aria-pressed={value === o.value}
          onClick={() => onChange(o.value)}
        >
          {o.label}
        </button>
      ))}
    </div>
  );
}

const emptyConflict = { kind: 'apart' as Kind, players: [] as Player[], strictness: 2, round: '', expiry: 0, reason: '' };
const emptyBias = { player: '', spr: '1', reason: '', expiry: 0 };

const Conflicts: React.FC = () => {
  const [tournament] = useTournament();
  const [conflicts, setConflicts] = useState<Conflict[] | null>(null);
  const [biases, setBiases] = useState<Bias[] | null>(null);
  const [attendees, setAttendees] = useState<Attendee[]>([]);
  const [error, setError] = useState('');
  const [form, setForm] = useState(emptyConflict);
  const [biasForm, setBiasForm] = useState(emptyBias);
  const [saving, setSaving] = useState(false);
  const [showSaved, setShowSaved] = useState(false);

  const load = useCallback(async () => {
    try {
      const [c, b] = await Promise.all([
        api<{ conflicts: Conflict[] }>('/api/conflicts'),
        api<{ biases: Bias[] }>('/api/biases'),
      ]);
      setConflicts(c.conflicts ?? []);
      setBiases(b.biases ?? []);
    } catch (err) {
      setError(errorMessage(err));
    }
  }, []);

  useEffect(() => { load(); }, [load]);

  useEffect(() => {
    api<{ attendees: Attendee[] }>(`/api/attendees?tournament=${encodeURIComponent(tournament)}`)
      .then(data => setAttendees([...(data.attendees ?? [])].sort((a, b) => a.gamerTag.localeCompare(b.gamerTag))))
      .catch(() => setAttendees([])); // players can only be chosen from a tournament's attendees
  }, [tournament]);

  const change = async (what: string, request: () => Promise<unknown>) => {
    setSaving(true);
    setError('');
    try {
      await request();
      await load();
      return true;
    } catch (err) {
      setError(`${what}: ${errorMessage(err)}`);
      return false;
    } finally {
      setSaving(false);
    }
  };

  const play = form.kind === 'play';
  const players = play ? form.players.slice(0, 2) : form.players;
  const canAdd = players.length >= 2 && !saving;

  const addConflict = async () => {
    const saved = await change('Conflict not saved', () => post('/api/conflicts', {
      players,
      priority: play ? -form.strictness : form.strictness,
      reason: form.reason.trim(),
      round: form.round || null,
      expiration: expiresAt(form.expiry),
    }));
    if (saved) setForm({ ...emptyConflict, kind: form.kind, strictness: form.strictness });
  };

  const spr = parseFloat(biasForm.spr);
  const biasPlayer = attendees.find(a => a.playerId === biasForm.player);
  const canSaveBias = !!biasPlayer && !!spr && Math.abs(spr) <= MAX_BIAS_SPR && !saving;

  const saveBias = async () => {
    if (!biasPlayer) return;
    const saved = await change('Bias not saved', () => post('/api/biases', {
      playerId: biasPlayer.playerId,
      name: biasPlayer.gamerTag,
      spr,
      reason: biasForm.reason.trim(),
      expiration: expiresAt(biasForm.expiry),
    }));
    if (saved) setBiasForm(emptyBias);
  };

  const nameOf = (id: string, name: string) => name || attendees.find(a => a.playerId === id)?.gamerTag || `Player ${id}`;

  return (
    <div className="page-container conflicts-page">
      <h1>Conflicts</h1>
      {error && <ErrorMessage message={error} />}

      <section className="panel" aria-label="Add a conflict">
        <div className="form-row">
          <Segmented<Kind>
            label="Kind"
            value={form.kind}
            onChange={kind => setForm({ ...form, kind })}
            options={[
              { value: 'apart', label: 'Keep apart', className: 'apart' },
              { value: 'play', label: 'Must play', className: 'play' },
            ]}
          />
          <PlayerPicker
            label="Players"
            players={players}
            attendees={attendees}
            max={play ? 2 : undefined}
            onChange={p => setForm({ ...form, players: p })}
          />
        </div>
        <p className="hint">
          {play
            ? 'Seeds two players so they meet, in the round chosen or any round.'
            : 'Seeds the players so that none of them meet, in the round chosen or any round. Choose as many as you like.'}
          {attendees.length === 0 && ' Players are chosen from the attendees of the tournament at the top of the page.'}
        </p>
        <div className="form-row">
          <div className="field">
            <span>{play ? 'How firmly' : 'Strictness'}</span>
            <Segmented<number>
              label="Priority"
              value={form.strictness}
              onChange={strictness => setForm({ ...form, strictness })}
              options={STRICTNESS.map(n => ({ value: n, label: `${play ? 'R' : 'P'}${n}` }))}
            />
          </div>
          <label>
            Round
            <select className="input" value={form.round} onChange={e => setForm({ ...form, round: e.target.value })}>
              <option value="">Any round</option>
              {ROUNDS.map(r => <option key={r} value={r}>{r}</option>)}
            </select>
          </label>
          <label>
            Expires
            <select className="input" value={form.expiry} onChange={e => setForm({ ...form, expiry: Number(e.target.value) })}>
              {EXPIRIES.map(x => <option key={x.label} value={x.ms}>{x.label === 'Never' ? x.label : `In ${x.label}`}</option>)}
            </select>
          </label>
          <label className="grow">
            Reason
            <input className="input" value={form.reason} placeholder="Same crew, roommates…" onChange={e => setForm({ ...form, reason: e.target.value })} />
          </label>
          <button type="button" className="btn btn-primary" disabled={!canAdd} onClick={addConflict}>
            {play ? 'Add set request' : 'Add conflict'}
          </button>
        </div>
        <p className="hint">
          Higher is stricter: {play ? 'R3' : 'P3'} is almost always kept, even if it moves players far from their
          seeds. {play ? 'R1' : 'P1'} gives way when keeping it would change the seeding a lot.
        </p>
      </section>

      <h2>
        {conflicts?.length ? (
          <button
            type="button"
            className="saved-toggle"
            aria-expanded={showSaved}
            aria-controls="saved-conflicts"
            onClick={() => setShowSaved(s => !s)}
          >
            <span className="chevron" aria-hidden="true">{showSaved ? '▾' : '▸'}</span>
            Saved ({conflicts.length})
          </button>
        ) : (
          `Saved ${conflicts ? '(0)' : ''}`
        )}
      </h2>
      {conflicts?.length === 0 && <p className="empty">No conflicts saved. Last week's matchups are avoided without one.</p>}
      {!!conflicts?.length && showSaved && (
        <table className="table saved-table" id="saved-conflicts">
          <thead>
            <tr><th>Players</th><th>Kind</th><th>Round</th><th>Reason</th><th>Added</th><th>Expires</th><th /></tr>
          </thead>
          <tbody>
            {conflicts.map(c => {
              const request = c.priority < 0;
              const names = c.players.map(p => nameOf(p.id, p.name));
              return (
                <tr key={c.id}>
                  <td className="col-players">{names.join(request ? ' & ' : ', ')}</td>
                  <td>
                    <span className={`tag ${request ? 'play' : 'apart'}`}>
                      {request ? `Must play R${-c.priority}` : `Keep apart P${c.priority}`}
                    </span>
                  </td>
                  <td className="col-round" data-label="Round">{c.round || 'Any'}</td>
                  <td className="col-reason">{c.reason}</td>
                  <td className="col-date" data-label="Added">{c.created ? shortDate(c.created) : ''}</td>
                  <td className="col-date" data-label="Expires">{c.expiration ? dateTime(c.expiration) : 'Never'}</td>
                  <td>
                    <button
                      type="button"
                      className="btn btn-secondary delete"
                      aria-label={`Delete ${names.join(', ')}`}
                      disabled={saving}
                      onClick={() => change('Conflict not deleted', () => api(`/api/conflicts/${c.id}`, { method: 'DELETE' }))}
                    >
                      ×
                    </button>
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
      )}

      <h2 className="biases-title">Rating biases</h2>
      <section className="panel" aria-label="Add a rating bias">
        <div className="form-row">
          <label>
            Player
            <select className="input" value={biasForm.player} onChange={e => setBiasForm({ ...biasForm, player: e.target.value })}>
              <option value="">Choose a player…</option>
              {attendees.map(a => <option key={a.playerId} value={a.playerId}>{a.gamerTag}</option>)}
            </select>
          </label>
          <label>
            SPR bias
            <input
              className="input spr"
              type="number"
              step="0.5"
              min={-MAX_BIAS_SPR}
              max={MAX_BIAS_SPR}
              value={biasForm.spr}
              onChange={e => setBiasForm({ ...biasForm, spr: e.target.value })}
            />
          </label>
          <label>
            Expires
            <select className="input" value={biasForm.expiry} onChange={e => setBiasForm({ ...biasForm, expiry: Number(e.target.value) })}>
              {EXPIRIES.map(x => <option key={x.label} value={x.ms}>{x.label === 'Never' ? x.label : `In ${x.label}`}</option>)}
            </select>
          </label>
          <label className="grow">
            Reason
            <input className="input" value={biasForm.reason} placeholder="Placed well at a regional…" onChange={e => setBiasForm({ ...biasForm, reason: e.target.value })} />
          </label>
          <button type="button" className="btn btn-primary" disabled={!canSaveBias} onClick={saveBias}>Save bias</button>
        </div>
        <p className="hint">
          Seeds a player as if they'll finish better or worse than their rating says, in the placement groups SPR
          counts (1st, 2nd, 3rd, 4th, 5th, 7th, 9th, 13th…): +1 seeds a 9th seed 7th, −1 seeds them 13th, and +0.5
          halfway, 8th. A player has one bias; saving another replaces it.
        </p>
      </section>
      {biases?.length === 0 && <p className="empty">No rating biases.</p>}
      {!!biases?.length && (
        <table className="table saved-table">
          <thead>
            <tr><th>Player</th><th>Bias</th><th>Reason</th><th>Expires</th><th /></tr>
          </thead>
          <tbody>
            {biases.map(b => {
              const name = nameOf(b.playerId, b.name);
              return (
                <tr key={b.playerId}>
                  <td className="col-players">{name}</td>
                  <td><span className={`tag ${b.spr > 0 ? 'up' : 'down'}`} title={biasMeaning(b.spr)}>{biasText(b.spr)}</span></td>
                  <td className="col-reason">{b.reason}</td>
                  <td className="col-date" data-label="Expires">{b.expiration ? dateTime(b.expiration) : 'Never'}</td>
                  <td>
                    <button
                      type="button"
                      className="btn btn-secondary delete"
                      aria-label={`Delete ${name}'s bias`}
                      disabled={saving}
                      onClick={() => change('Bias not deleted', () => api(`/api/biases/${encodeURIComponent(b.playerId)}`, { method: 'DELETE' }))}
                    >
                      ×
                    </button>
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
      )}
    </div>
  );
};

export default Conflicts;

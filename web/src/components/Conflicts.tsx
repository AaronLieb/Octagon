import React, { useCallback, useEffect, useState } from 'react';
import { useTournament } from '../utils/tournament';
import { api, errorMessage, post } from '../utils/api';
import { ErrorMessage } from './common/LoadingError';
import { Attendee, Bias, BiasesResponse, Conflict, ConflictPlayer, ConflictRequest, ConflictsResponse } from '../types';
import { MoreMenu } from './common/MoreMenu';
import './Conflicts.css';
import { MAX_BIAS_SPR, biasMeaning, biasText } from '../utils/bias';
import { lastSeen, remember } from '../utils/lastSeen';
import { notify } from '../utils/notifications';
import { SetupTabs } from './SetupTabs';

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

type Player = ConflictPlayer;
type Kind = 'apart' | 'play';

const expiresAt = (ms: number) => (ms ? new Date(Date.now() + ms).toISOString() : null);
const shortDate = (iso: string) => new Date(iso).toLocaleDateString([], { month: 'short', day: 'numeric', year: 'numeric' });
const dateTime = (iso: string) => new Date(iso).toLocaleString([], { dateStyle: 'medium', timeStyle: 'short' });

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

const CONFLICTS = '/api/conflicts';
const BIASES = '/api/biases';

const Conflicts: React.FC = () => {
  const [tournament] = useTournament();
  // Opened again, the page shows what it last loaded while it loads the latest.
  const [conflicts, setConflicts] = useState<Conflict[] | null>(() => lastSeen<Conflict[]>(CONFLICTS)?.value ?? null);
  const [biases, setBiases] = useState<Bias[] | null>(() => lastSeen<Bias[]>(BIASES)?.value ?? null);
  const attendeesPath = `/api/attendees?tournament=${encodeURIComponent(tournament)}`;
  const [attendees, setAttendees] = useState<Attendee[]>(() => lastSeen<Attendee[]>(`${attendeesPath} sorted`)?.value ?? []);
  const [error, setError] = useState('');
  const [form, setForm] = useState(emptyConflict);
  const [biasForm, setBiasForm] = useState(emptyBias);
  const [saving, setSaving] = useState(false);
  const [showSaved, setShowSaved] = useState(false);

  const load = useCallback(async () => {
    try {
      const [c, b] = await Promise.all([
        api<ConflictsResponse>(CONFLICTS),
        api<BiasesResponse>(BIASES),
      ]);
      remember(CONFLICTS, c.conflicts ?? []);
      remember(BIASES, b.biases ?? []);
      setConflicts(c.conflicts ?? []);
      setBiases(b.biases ?? []);
      setError('');
    } catch (err) {
      setError(`Couldn't load the conflicts and biases: ${errorMessage(err)}`);
    }
  }, []);

  useEffect(() => { load(); }, [load]);

  useEffect(() => {
    setAttendees(lastSeen<Attendee[]>(`${attendeesPath} sorted`)?.value ?? []);
    api<{ attendees: Attendee[] }>(attendeesPath)
      .then(data => {
        const sorted = [...(data.attendees ?? [])].sort((a, b) => a.gamerTag.localeCompare(b.gamerTag));
        remember(`${attendeesPath} sorted`, sorted);
        setAttendees(sorted);
      })
      .catch(() => setAttendees(lastSeen<Attendee[]>(`${attendeesPath} sorted`)?.value ?? [])); // players can only be chosen from a tournament's attendees
  }, [attendeesPath]);

  /** Makes a change, then loads the lists again; says in the hub how it went. */
  const change = async (what: string, done: string, request: () => Promise<unknown>) => {
    setSaving(true);
    try {
      await request();
      notify('ok', done);
      await load();
      return true;
    } catch (err) {
      notify('error', `${what}: ${errorMessage(err)}`);
      return false;
    } finally {
      setSaving(false);
    }
  };

  const play = form.kind === 'play';
  const players = play ? form.players.slice(0, 2) : form.players;
  const canAdd = players.length >= 2 && !saving;

  const addConflict = async () => {
    const saved = await change('Conflict not saved', 'Conflict saved', () => post('/api/conflicts', {
      players,
      priority: play ? -form.strictness : form.strictness,
      reason: form.reason.trim(),
      round: form.round || null,
      expiration: expiresAt(form.expiry),
    } satisfies ConflictRequest));
    if (saved) setForm({ ...emptyConflict, kind: form.kind, strictness: form.strictness });
  };

  const spr = parseFloat(biasForm.spr);
  const biasPlayer = attendees.find(a => a.playerId === biasForm.player);
  const canSaveBias = !!biasPlayer && !!spr && Math.abs(spr) <= MAX_BIAS_SPR && !saving;

  const saveBias = async () => {
    if (!biasPlayer) return;
    const saved = await change('Bias not saved', 'Rating bias saved', () => post('/api/biases', {
      playerId: biasPlayer.playerId,
      name: biasPlayer.gamerTag,
      spr,
      reason: biasForm.reason.trim(),
      expiration: expiresAt(biasForm.expiry),
    } satisfies Bias));
    if (saved) setBiasForm(emptyBias);
  };

  const nameOf = (id: string, name: string) => name || attendees.find(a => a.playerId === id)?.gamerTag || `Player ${id}`;

  return (
    <div className="page-container conflicts-page">
      <SetupTabs />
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
        {(!play || attendees.length === 0) && (
          <p className="hint">
            {!play && 'Any number of players: none of them will meet.'}
            {attendees.length === 0 && ' Players come from the attendees of the tournament at the top of the page.'}
          </p>
        )}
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
            <input className="input" value={form.reason} placeholder="Carpool, roommates…" onChange={e => setForm({ ...form, reason: e.target.value })} />
          </label>
          <button type="button" className="btn btn-primary" disabled={!canAdd} onClick={addConflict}>
            {play ? 'Add set request' : 'Add conflict'}
          </button>
        </div>
        <p className="hint">
          Higher is stricter. {play ? 'R1' : 'P1'} gives way if keeping it would change the seeding a lot.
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
      {conflicts?.length === 0 && <p className="empty">No conflicts saved. Recent rematches are avoided without one.</p>}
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
                    <MoreMenu
                      label={`More for ${names.join(', ')}`}
                      items={[{ label: 'Delete conflict', danger: true, disabled: saving, onSelect: () => change('Conflict not deleted', 'Conflict deleted', () => api(`/api/conflicts/${c.id}`, { method: 'DELETE' })) }]}
                    />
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
          +1 seeds a player to last one more losers round than their rating says, −1 one fewer. Saving another bias
          for them replaces it.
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
                    <MoreMenu
                      label={`More for ${name}'s bias`}
                      items={[{ label: 'Delete bias', danger: true, disabled: saving, onSelect: () => change('Bias not deleted', 'Rating bias deleted', () => api(`/api/biases/${encodeURIComponent(b.playerId)}`, { method: 'DELETE' })) }]}
                    />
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

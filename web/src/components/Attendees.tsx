import React, { useState } from 'react';
import { useTournament } from '../utils/tournament';
import { api, errorMessage } from '../utils/api';
import { usePolling } from '../utils/usePolling';
import { DataTable } from './common/DataTable';
import { LoadingSpinner, ErrorMessage } from './common/LoadingError';
import { Notes } from './Notes';
import { MoreMenu } from './common/MoreMenu';
import { Freshness } from './common/Freshness';
import { PaymentBreakdown } from './PaymentBreakdown';
import { AddAttendee, REDEMPTION, TournamentEvent } from './AddAttendee';
import { Attendee, Payment, ResultsResponse } from '../types';
import './Attendees.css';

export const REFRESH_MS = 15_000;
// The server asks start.gg at most once a minute anyway.
export const SESSION_REFRESH_MS = 60_000;
/** How often the standings are read, for the names next to each prize. */
export const RESULTS_REFRESH_MS = 30_000;

// The usual payments get buttons. The rest are in a menu beside them.
const PAYMENTS: { value: Payment; label: string }[] = [
  { value: '10', label: '$10' },
  { value: '15', label: '$15' },
];
const OTHER_PAYMENTS: { value: Payment; label: string }[] = [
  { value: 'free', label: 'Free' },
  { value: 'unpaid', label: 'Unpaid' },
];

/** Which attendees the table shows. Not here yet: not checked in. */
type View = 'everyone' | 'absent' | 'redemption';

/** How long a removed player stays hidden while start.gg's list catches up. */
export const REMOVED_MS = 2 * 60_000;

interface AttendeesResponse {
  slug: string;
  events: TournamentEvent[] | null;
  attendees: Attendee[];
}

interface SessionStatus {
  connected: boolean;
  expired?: boolean;
  user?: string;
}

const Attendees: React.FC = () => {
  const [tournament] = useTournament();
  const { value, error, refresh, update, updatedAt } =
    usePolling<AttendeesResponse>(`/api/attendees?${new URLSearchParams({ tournament })}`, tournament, REFRESH_MS);
  const [view, setView] = useState<View>('everyone');
  // Changes being saved, by player ID. They cover whatever a refresh brings meanwhile.
  const [saving, setSaving] = useState<Record<string, Payment>>({});
  const [saveError, setSaveError] = useState('');
  // Players whose redemption entry is being changed, by participant ID.
  const [moving, setMoving] = useState<Record<string, boolean>>({});
  // Players removed from the tournament here, by participant ID, with when.
  const [removed, setRemoved] = useState<Record<string, number>>({});
  const { value: session, refresh: refreshSession } =
    usePolling<SessionStatus>('/api/startgg/session', 'startgg', SESSION_REFRESH_MS);
  const { value: results } = usePolling<ResultsResponse>(
    `/api/results?${new URLSearchParams({ tournament, redemption: 'false' })}`, `results ${tournament}`, RESULTS_REFRESH_MS);

  if (!value) return error ? <div className="page-container"><ErrorMessage message={error} /></div> : <LoadingSpinner />;

  const attendees = value.attendees
    .filter(a => !(Date.now() - (removed[a.id] ?? -Infinity) < REMOVED_MS))
    .map(a => (a.playerId in saving ? { ...a, payment: saving[a.playerId] } : a));
  const redemption = value.events?.find(e => e.slug === REDEMPTION);
  const views: [View, string, Attendee[]][] = [
    ['everyone', 'Everyone', attendees],
    ['absent', 'Not here yet', attendees.filter(a => !a.payment)],
    ...(redemption ? [['redemption', 'Redemption', attendees.filter(a => a.events.some(e => e.slug === REDEMPTION))] as [View, string, Attendee[]]] : []),
  ];
  // Redemption may not exist in another tournament.
  const [shownView, , shown] = views.find(([v]) => v === view) ?? views[0];

  // Save one field of an attendee, and report whether it worked.
  const save = async (attendee: Attendee, field: 'payment' | 'notes', change: Partial<Attendee>): Promise<boolean> => {
    const { playerId } = attendee;
    setSaveError('');
    try {
      await api(`/api/attendees/${field}`, {
        method: 'PUT',
        // The full slug, so that it can't be saved to another week's tournament.
        body: JSON.stringify({ tournament: value.slug, playerId, ...change }),
      });
      update(v => v.slug === value.slug
        ? { ...v, attendees: v.attendees.map(a => (a.playerId === playerId ? { ...a, ...change } : a)) }
        : v);
      refresh(); // drops any answer from before the change
      return true;
    } catch (err) {
      setSaveError(`${attendee.gamerTag}'s ${field} not saved: ${errorMessage(err)}`);
      return false;
    }
  };

  const savePayment = async (attendee: Attendee, payment: Payment) => {
    const { playerId } = attendee;
    setSaving(s => ({ ...s, [playerId]: payment }));
    await save(attendee, 'payment', { payment });
    setSaving(({ [playerId]: _, ...rest }) => rest);
  };

  // Add a player to the redemption bracket on start.gg, or take them out.
  const setRedemption = async (attendee: Attendee, inRedemption: boolean) => {
    const { id, gamerTag } = attendee;
    if (!inRedemption && !window.confirm(`Take ${gamerTag} out of ${redemption?.name}?`)) return;
    setSaveError('');
    setMoving(m => ({ ...m, [id]: inRedemption }));
    try {
      await api('/api/attendees/event', {
        method: 'PUT',
        body: JSON.stringify({ participantId: id, event: REDEMPTION, in: inRedemption }),
      });
      update(v => ({
        ...v,
        attendees: v.attendees.map(a => (a.id !== id ? a : {
          ...a,
          events: inRedemption
            ? [...a.events.filter(e => e.slug !== REDEMPTION), { name: redemption?.name ?? '', slug: REDEMPTION }]
            : a.events.filter(e => e.slug !== REDEMPTION),
        })),
      }));
      refresh();
    } catch (err) {
      setSaveError(`${gamerTag} not ${inRedemption ? 'added to' : 'taken out of'} redemption: ${errorMessage(err)}`);
      refreshSession(); // in case the failure was the login expiring
    } finally {
      setMoving(({ [id]: _, ...rest }) => rest);
    }
  };

  // Remove a player from the tournament on start.gg. Reports whether it worked.
  const remove = async (attendee: Attendee): Promise<boolean> => {
    const { id, gamerTag } = attendee;
    setSaveError('');
    try {
      await api(`/api/attendees/${encodeURIComponent(id)}`, { method: 'DELETE' });
      setRemoved(r => ({ ...r, [id]: Date.now() }));
      refresh();
      return true;
    } catch (err) {
      setSaveError(`${gamerTag} not removed: ${errorMessage(err)}`);
      refreshSession(); // in case the failure was the login expiring
      return false;
    }
  };

  return (
    <div className="page-container attendees">
      <div className="attendees-layout">
        <div className="attendees-main">
          <div className="attendees-header">
            <h1>Attendees ({shown.length})</h1>
            <Freshness updatedAt={updatedAt} error={error} />
            <div className="filter-chips attendee-views" role="group" aria-label="Show">
              {views.map(([v, label, list]) => (
                <button key={v} type="button" aria-pressed={v === shownView} onClick={() => setView(v)}>
                  {label} <span className="count">{list.length}</span>
                </button>
              ))}
            </div>
          </div>
          {error && <ErrorMessage message={`${error}. This list may be out of date.`} />}
          {session?.expired && (
            <p className="startgg-login expired" role="status">
              The website's start.gg login{session.user ? ` (${session.user})` : ''} has expired, so
              players can't be added or removed from here. To log in again, on a Mac,
              run <code>octagon login --server {window.location.origin}</code>
            </p>
          )}
          {session && !session.connected && !session.expired && (
            <p className="startgg-login">
              To add or remove players from here, log the website in to start.gg: on a Mac,
              run <code>octagon login --server {window.location.origin}</code>
            </p>
          )}
          {value.events && value.events.length > 0 && (
            <AddAttendee
              tournament={tournament}
              events={value.events}
              canAdd={!!session?.connected && !session.expired}
              onAdded={refresh}
            />
          )}
          <DataTable
            data={shown}
            columns={[
              { key: 'gamerTag', label: 'Gamer Tag' },
              {
                key: 'name',
                label: 'Name',
                render: (a) => `${a.firstName} ${a.lastName}`
              },
              {
                key: 'payment',
                label: 'Check-in',
                render: (a) => (
                  <div className="payment-options" role="group" aria-label={`Payment for ${a.gamerTag}`}>
                    {PAYMENTS.map(({ value: payment, label }) => {
                      const chosen = a.payment === payment;
                      return (
                        <button
                          key={payment}
                          type="button"
                          className={`btn btn-secondary payment-${payment} ${chosen ? 'chosen' : ''}`}
                          aria-pressed={chosen}
                          disabled={a.playerId in saving}
                          onClick={() => savePayment(a, chosen ? '' : payment)}
                        >
                          {label}
                        </button>
                      );
                    })}
                    {(() => {
                      const other = OTHER_PAYMENTS.some(p => p.value === a.payment) ? a.payment : '';
                      return (
                        <select
                          className={`input payment-other ${other ? `chosen payment-${other}` : ''}`}
                          aria-label={`Other payment for ${a.gamerTag}`}
                          value={other}
                          disabled={a.playerId in saving}
                          onChange={e => savePayment(a, e.target.value as Payment)}
                        >
                          <option value="">{other ? 'Clear' : 'More'}</option>
                          {OTHER_PAYMENTS.map(({ value: payment, label }) => (
                            <option key={payment} value={payment}>{label}</option>
                          ))}
                        </select>
                      );
                    })()}
                  </div>
                )
              },
              ...(redemption ? [{
                key: 'redemption',
                label: redemption.name,
                render: (a: Attendee) => {
                  const pending = a.id in moving;
                  const inRedemption = pending ? moving[a.id] : a.events.some(e => e.slug === REDEMPTION);
                  return (
                    <button
                      type="button"
                      role="switch"
                      className={`redemption-switch ${pending ? 'pending' : ''}`}
                      aria-checked={inRedemption}
                      aria-busy={pending}
                      aria-label={`${a.gamerTag} in ${redemption.name}`}
                      title={redemption.started
                        ? `${redemption.name} has started`
                        : inRedemption ? `Take out of ${redemption.name}` : `Add to ${redemption.name}`}
                      disabled={pending || redemption.started}
                      onClick={() => setRedemption(a, !inRedemption)}
                    >
                      <span className="knob" />
                    </button>
                  );
                }
              }] : []),
              {
                key: 'notes',
                label: 'Notes',
                render: (a) => <Notes player={a.gamerTag} saved={a.notes} onSave={notes => save(a, 'notes', { notes })} />
              },
              {
                key: 'remove',
                label: '',
                render: (a) => <RemoveAttendee key={a.id} attendee={a} onRemove={remove} />
              }
            ]}
            keyExtractor={(a) => a.id}
          />
          {saveError && <div className="save-error" role="alert"><ErrorMessage message={saveError} /></div>}
        </div>
        <PaymentBreakdown attendees={attendees} standings={results?.standings} />
      </div>
    </div>
  );
};

/** Removes a player from the tournament, after asking on the page. */
function RemoveAttendee({ attendee, onRemove }: { attendee: Attendee; onRemove: (a: Attendee) => Promise<boolean> }) {
  const [confirming, setConfirming] = useState(false);
  const [removing, setRemoving] = useState(false);
  const { gamerTag } = attendee;

  if (!confirming) {
    return (
      <MoreMenu
        label={`More for ${gamerTag}`}
        items={[{ label: 'Remove from tournament…', danger: true, onSelect: () => setConfirming(true) }]}
      />
    );
  }
  return (
    <span className="remove-confirm" role="group" aria-label={`Remove ${gamerTag} from the tournament?`}>
      <span className="remove-question">Remove from tournament?</span>
      <button
        type="button"
        className="btn remove-yes"
        disabled={removing}
        onClick={async () => {
          setRemoving(true);
          if (!(await onRemove(attendee))) {
            setRemoving(false);
            setConfirming(false);
          }
        }}
      >
        {removing ? 'Removing…' : 'Remove'}
      </button>
      <button type="button" className="btn btn-secondary" disabled={removing} onClick={() => setConfirming(false)}>
        Cancel
      </button>
    </span>
  );
}

export default Attendees;

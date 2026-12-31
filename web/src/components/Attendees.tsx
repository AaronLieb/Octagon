import React, { useState } from 'react';
import { useTournament } from '../utils/tournament';
import { api, errorCode, errorMessage } from '../utils/api';
import { usePolling } from '../utils/usePolling';
import { DataTable } from './common/DataTable';
import { LoadingSpinner, ErrorMessage } from './common/LoadingError';
import { Notes } from './Notes';
import { MoreMenu, MoreMenuItem } from './common/MoreMenu';
import { Freshness } from './common/Freshness';
import { PaymentBreakdown } from './PaymentBreakdown';
import { AddAttendee, MAIN, REDEMPTION } from './AddAttendee';
import { Attendee, AttendeesResponse, EventRequest, Payment, RedemptionOffer, RedemptionOffersResponse, ResultsResponse, SessionStatus, TournamentEvent } from '../types';
import { ordinal } from './Results';
import './Attendees.css';
import { notify } from '../utils/notifications';
import { DrinkWheelLauncher } from './wheel/DrinkWheelLauncher';

export const REFRESH_MS = 15_000;
// The server asks start.gg at most once a minute anyway.
export const SESSION_REFRESH_MS = 60_000;
/** How often the standings are read, for the names next to each prize. */
export const RESULTS_REFRESH_MS = 30_000;

const PAYMENTS: { value: Payment; label: string }[] = [
  { value: '10', label: '$10' },
  { value: '15', label: '$15' },
];
const OTHER_PAYMENTS: { value: Payment; label: string }[] = [
  { value: '5', label: '$5 - Redemption' },
  { value: 'free', label: 'Free' },
  { value: 'unpaid', label: 'Unpaid' },
];

/** 'absent' is not checked in; 'offer' is out of singles early and not in redemption. */
type View = 'everyone' | 'absent' | 'redemption' | 'offer';
const VIEWS: View[] = ['everyone', 'absent', 'redemption', 'offer'];

/** The view a link asks for, as in /attendees?view=offer. */
function linkedView(): View {
  const asked = new URLSearchParams(window.location.search).get('view');
  return VIEWS.find(v => v === asked) ?? 'everyone';
}

/** How long a removed player stays hidden while start.gg's list catches up. */
export const REMOVED_MS = 2 * 60_000;

const Attendees: React.FC = () => {
  const [tournament] = useTournament();
  const { value, error, refresh, update, updatedAt } =
    usePolling<AttendeesResponse>(`/api/attendees?${new URLSearchParams({ tournament })}`, tournament, REFRESH_MS);
  const [view, setViewState] = useState<View>(linkedView);
  // Players added to redemption from the offer view, kept in it until the view changes so no row moves under the pointer.
  const [offeredHere, setOfferedHere] = useState<RedemptionOffer[]>([]);
  const setView = (v: View) => {
    setViewState(v);
    setOfferedHere([]);
  };
  // Changes being saved, by player ID. They cover whatever a refresh brings meanwhile.
  const [saving, setSaving] = useState<Record<string, Payment>>({});
  const [savingSetup, setSavingSetup] = useState<Record<string, boolean>>({});
  // Players whose entry in an event is being changed, by participant ID: the
  // event, and whether they're going into it.
  const [moving, setMoving] = useState<Record<string, { event: string; in: boolean }>>({});
  // Players removed from the tournament here, by participant ID, with when.
  const [removed, setRemoved] = useState<Record<string, number>>({});
  const { value: session, refresh: refreshSession } =
    usePolling<SessionStatus>('/api/startgg/session', 'startgg', SESSION_REFRESH_MS);
  const { value: results } = usePolling<ResultsResponse>(
    `/api/results?${new URLSearchParams({ tournament, redemption: 'false' })}`, `results ${tournament}`, RESULTS_REFRESH_MS);
  const { value: offers, refresh: refreshOffers } = usePolling<RedemptionOffersResponse>(
    `/api/redemption/offers?${new URLSearchParams({ tournament })}`, `offers ${tournament}`, RESULTS_REFRESH_MS);

  if (!value) return error ? <div className="page-container"><ErrorMessage message={error} /></div> : <LoadingSpinner />;

  const attendees = value.attendees
    .filter(a => !(Date.now() - (removed[a.id] ?? -Infinity) < REMOVED_MS))
    .map(a => (a.playerId in saving ? { ...a, payment: saving[a.playerId] } : a))
    .map(a => (a.playerId in savingSetup ? { ...a, setup: savingSetup[a.playerId] } : a));
  const redemption = value.events?.find(e => e.slug === REDEMPTION);
  const sideBrackets = (value.events ?? []).filter(e => e.slug !== MAIN && e.slug !== REDEMPTION);
  const offerRows = [
    ...(offers?.players ?? []),
    ...offeredHere.filter(k => !offers?.players.some(p => p.playerId === k.playerId)),
  ].sort((a, b) => a.placement - b.placement || (a.name < b.name ? -1 : a.name > b.name ? 1 : 0));
  const placements = new Map(offerRows.map(p => [p.playerId, p.placement]));
  const toOffer = offerRows.flatMap(p => attendees.filter(a => a.playerId === p.playerId));
  const views: [View, string, Attendee[]][] = [
    ['everyone', 'Everyone', attendees],
    ['absent', 'Not here yet', attendees.filter(a => !a.payment)],
    ...(redemption ? [['redemption', 'Redemption', attendees.filter(a => a.events.some(e => e.slug === REDEMPTION))] as [View, string, Attendee[]]] : []),
    ...(redemption && !redemption.started ? [['offer', 'Offer redemption', toOffer] as [View, string, Attendee[]]] : []),
  ];
  const count = (v: View, list: Attendee[]) => (v === 'offer' ? list.filter(a => !inEvent(a, REDEMPTION)).length : list.length);
  // Redemption may not exist in another tournament.
  const [shownView, , shown] = views.find(([v]) => v === view) ?? views[0];

  const save = async (attendee: Attendee, field: 'payment' | 'notes' | 'setup', change: Partial<Attendee>): Promise<boolean> => {
    const { playerId } = attendee;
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
      notify('error', `${attendee.gamerTag}'s ${field} not saved: ${errorMessage(err)}`);
      return false;
    }
  };

  const savePayment = async (attendee: Attendee, payment: Payment) => {
    const { playerId } = attendee;
    setSaving(s => ({ ...s, [playerId]: payment }));
    await save(attendee, 'payment', { payment });
    setSaving(({ [playerId]: _, ...rest }) => rest);
  };

  const saveSetup = async (attendee: Attendee, setup: boolean) => {
    const { playerId } = attendee;
    setSavingSetup(s => ({ ...s, [playerId]: setup }));
    await save(attendee, 'setup', { setup });
    setSavingSetup(({ [playerId]: _, ...rest }) => rest);
  };

  const setEvent = async (attendee: Attendee, event: TournamentEvent, inEvent: boolean) => {
    const { id, gamerTag } = attendee;
    if (!inEvent && !window.confirm(`Take ${gamerTag} out of ${event.name}?`)) return;
    setMoving(m => ({ ...m, [id]: { event: event.slug, in: inEvent } }));
    try {
      await api('/api/attendees/event', {
        method: 'PUT',
        body: JSON.stringify({ participantId: id, event: event.slug, in: inEvent } satisfies EventRequest),
      });
      update(v => ({
        ...v,
        attendees: v.attendees.map(a => (a.id !== id ? a : {
          ...a,
          events: inEvent
            ? [...a.events.filter(e => e.slug !== event.slug), { name: event.name, slug: event.slug }]
            : a.events.filter(e => e.slug !== event.slug),
        })),
      }));
      notify('ok', `${inEvent ? 'Added' : 'Took'} ${gamerTag} ${inEvent ? 'to' : 'out of'} ${event.slug === REDEMPTION ? 'redemption' : event.name}`);
      refresh();
      if (event.slug === REDEMPTION) {
        const offer = offers?.players.find(p => p.playerId === attendee.playerId);
        if (inEvent && offer && view === 'offer') setOfferedHere(k => [...k, offer]);
        refreshOffers();
      }
    } catch (err) {
      notify('error', `${gamerTag} not ${inEvent ? 'added to' : 'taken out of'} ${event.slug === REDEMPTION ? 'redemption' : event.name}: ${errorMessage(err)}`);
      if (errorCode(err) === 'not_logged_in') refreshSession();
    } finally {
      setMoving(({ [id]: _, ...rest }) => rest);
    }
  };

  const inEvent = (a: Attendee, slug: string) =>
    moving[a.id]?.event === slug ? moving[a.id].in : a.events.some(e => e.slug === slug);

  const sideItems = (a: Attendee): MoreMenuItem[] => sideBrackets.map(e => {
    const isIn = inEvent(a, e.slug);
    return {
      label: `${isIn ? 'Take out of' : 'Add to'} ${e.name}${e.started ? ' (started)' : ''}`,
      disabled: e.started || a.id in moving,
      danger: isIn,
      onSelect: () => setEvent(a, e, !isIn),
    };
  });

  const remove = async (attendee: Attendee): Promise<boolean> => {
    const { id, gamerTag } = attendee;
    try {
      await api(`/api/attendees/${encodeURIComponent(id)}`, { method: 'DELETE' });
      setRemoved(r => ({ ...r, [id]: Date.now() }));
      notify('ok', `Removed ${gamerTag} from the tournament`);
      refresh();
      return true;
    } catch (err) {
      notify('error', `${gamerTag} not removed: ${errorMessage(err)}`);
      if (errorCode(err) === 'not_logged_in') refreshSession();
      return false;
    }
  };

  return (
    <div className="page-container attendees">
      <div className="attendees-layout">
        <div className="attendees-main">
          <div className="attendees-header">
            <h1>Players ({shown.length})</h1>
            <Freshness updatedAt={updatedAt} error={error} />
            <div className="filter-chips attendee-views" role="group" aria-label="Show">
              {views.map(([v, label, list]) => (
                <button key={v} type="button" aria-pressed={v === shownView} onClick={() => setView(v)}>
                  {label} <span className="count">{count(v, list)}</span>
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
          {shownView === 'offer' && offers && (
            <p className="offer-hint">
              Out of singles, not in redemption, and placed below the top {offers.deepRun}
              {' '}({offers.entrants} entrants). {count('offer', shown) ? 'Best placed first.' : 'No one right now.'}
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
              {
                key: 'gamerTag',
                label: 'Gamer Tag',
                render: (a) => a.gamerTag
              },
              {
                key: 'name',
                label: 'Name',
                render: (a) => `${a.firstName} ${a.lastName}`
              },
              ...(shownView === 'offer' ? [{
                key: 'placed',
                label: 'Placed',
                render: (a: Attendee) => ordinal(placements.get(a.playerId) ?? 0),
              }] : []),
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
                label: 'Redemption',
                render: (a: Attendee) => {
                  const pending = moving[a.id]?.event === REDEMPTION;
                  const inRedemption = inEvent(a, REDEMPTION);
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
                      onClick={() => setEvent(a, redemption, !inRedemption)}
                    >
                      <span className="knob" />
                    </button>
                  );
                }
              }] : []),
              {
                key: 'setup',
                label: 'Setup',
                render: (a) => (
                  <label className="setup-check" title="Brought a setup">
                    <input
                      type="checkbox"
                      checked={a.setup}
                      aria-label={`${a.gamerTag} brought a setup`}
                      disabled={a.playerId in savingSetup}
                      onChange={e => saveSetup(a, e.target.checked)}
                    />
                    <span className="setup-word" aria-hidden="true">Setup</span>
                  </label>
                )
              },
              {
                key: 'notes',
                label: 'Notes',
                render: (a) => <Notes player={a.gamerTag} saved={a.notes} onSave={notes => save(a, 'notes', { notes })} />
              },
              {
                key: 'remove',
                label: '',
                render: (a) => <RemoveAttendee key={a.id} attendee={a} onRemove={remove} items={sideItems(a)} />
              }
            ]}
            keyExtractor={(a) => a.id}
          />
          {shownView === 'everyone' && <DrinkWheelLauncher tournament={tournament} attendees={attendees} />}
        </div>
        <PaymentBreakdown attendees={attendees} standings={results?.standings} />
      </div>
    </div>
  );
};

function RemoveAttendee({ attendee, onRemove, items }: { attendee: Attendee; onRemove: (a: Attendee) => Promise<boolean>; items: MoreMenuItem[] }) {
  const [confirming, setConfirming] = useState(false);
  const [removing, setRemoving] = useState(false);
  const { gamerTag } = attendee;

  if (!confirming) {
    return (
      <MoreMenu
        label={`More for ${gamerTag}`}
        items={[...items, { label: 'Remove from tournament…', danger: true, onSelect: () => setConfirming(true) }]}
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

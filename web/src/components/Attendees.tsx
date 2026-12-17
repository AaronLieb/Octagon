import React, { useState } from 'react';
import { useTournament } from '../utils/tournament';
import { api, errorMessage } from '../utils/api';
import { usePolling } from '../utils/usePolling';
import { DataTable } from './common/DataTable';
import { LoadingSpinner, ErrorMessage } from './common/LoadingError';
import { PaymentBreakdown } from './PaymentBreakdown';
import { Attendee, Payment } from '../types';
import './Attendees.css';

export const REFRESH_MS = 15_000;

const PAYMENTS: { value: Payment; label: string }[] = [
  { value: '10', label: '$10' },
  { value: '15', label: '$15' },
  { value: 'free', label: 'Free' },
  { value: 'unpaid', label: 'Unpaid' },
];

interface AttendeesResponse {
  slug: string;
  attendees: Attendee[];
}

const Attendees: React.FC = () => {
  const [tournament] = useTournament();
  const { value, error, refresh, update } =
    usePolling<AttendeesResponse>(`/api/attendees?${new URLSearchParams({ tournament })}`, tournament, REFRESH_MS);
  const [eventFilter, setEventFilter] = useState('');
  // Changes being saved, by player ID. They cover whatever a refresh brings meanwhile.
  const [saving, setSaving] = useState<Record<string, Payment>>({});
  const [saveError, setSaveError] = useState('');

  if (!value) return error ? <div className="page-container"><ErrorMessage message={error} /></div> : <LoadingSpinner />;

  const attendees = value.attendees.map(a => (a.playerId in saving ? { ...a, payment: saving[a.playerId] } : a));
  const events = Array.from(new Map(attendees.flatMap(a => a.events).map(e => [e.slug, e.name])));
  // The chosen event may not exist in another tournament.
  const filter = events.some(([slug]) => slug === eventFilter) ? eventFilter : '';
  const inEvent = (slug: string) => attendees.filter(a => a.events.some(e => e.slug === slug));
  const shown = filter ? inEvent(filter) : attendees;

  const save = async (attendee: Attendee, payment: Payment) => {
    const { playerId } = attendee;
    setSaveError('');
    setSaving(s => ({ ...s, [playerId]: payment }));
    try {
      await api('/api/attendees/payment', {
        method: 'PUT',
        // The full slug, so that it can't be saved to another week's tournament.
        body: JSON.stringify({ tournament: value.slug, playerId, payment }),
      });
      update(v => v.slug === value.slug
        ? { ...v, attendees: v.attendees.map(a => (a.playerId === playerId ? { ...a, payment } : a)) }
        : v);
      refresh(); // drops any answer from before the change
    } catch (err) {
      setSaveError(`${attendee.gamerTag}'s payment wasn't saved: ${errorMessage(err)}`);
    } finally {
      setSaving(({ [playerId]: _, ...rest }) => rest);
    }
  };

  return (
    <div className="page-container attendees">
      <div className="attendees-header">
        <h1>Attendees ({shown.length})</h1>
        <label>
          Event:{' '}
          <select className="input" value={filter} onChange={e => setEventFilter(e.target.value)}>
            <option value="">All events ({attendees.length})</option>
            {events.map(([slug, name]) => (
              <option key={slug} value={slug}>{name} ({inEvent(slug).length})</option>
            ))}
          </select>
        </label>
      </div>
      {error && <ErrorMessage message={`${error}. This list may be out of date.`} />}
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
                      onClick={() => save(a, chosen ? '' : payment)}
                    >
                      {label}
                    </button>
                  );
                })}
              </div>
            )
          }
        ]}
        keyExtractor={(a) => a.id}
      />
      {saveError && <div className="save-error" role="alert"><ErrorMessage message={saveError} /></div>}
      <PaymentBreakdown attendees={attendees} />
    </div>
  );
};

export default Attendees;

import React, { useEffect } from 'react';
import { useSearchParams } from 'react-router-dom';
import { AttendeesResponse } from '../../types';
import { getTournament } from '../../utils/tournament';
import { usePolling } from '../../utils/usePolling';
import { Random } from './spin';
import { Wheel } from './Wheel';
import './Wheel.css';

export const REFRESH_MS = 15_000;
export const TITLE = 'Free drink wheel';

/** The pop-out window, for the stream, that spins for a free drink among the players who brought a setup. */
export function DrinkWheel({ random }: { random?: Random }) {
  const [params] = useSearchParams();
  const tournament = params.get('tournament') || getTournament();
  const { value, error } = usePolling<AttendeesResponse>(
    `/api/attendees?${new URLSearchParams({ tournament })}`, tournament, REFRESH_MS);

  useEffect(() => {
    document.title = TITLE;
  }, []);

  const names = (value?.attendees ?? []).filter(a => a.setup).map(a => a.gamerTag);

  return (
    <main className="drink-wheel-page">
      <header className="wheel-header">
        <p className="wheel-kicker">Brought a setup?</p>
        <h1>Spin for a free drink</h1>
      </header>
      {value ? <Wheel names={names} random={random} /> : (
        <p className="wheel-count" role={error ? 'alert' : 'status'}>
          {error ? `Can't load the players: ${error}. Trying again…` : 'Loading the players…'}
        </p>
      )}
      {value && error && <p className="wheel-stale" role="alert">Can't reach the server: the wheel may be out of date.</p>}
    </main>
  );
}

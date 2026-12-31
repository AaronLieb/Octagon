import React from 'react';
import { Attendee } from '../../types';

export const WINDOW_NAME = 'octagon-drink-wheel';
/** Square, to capture as a window source in OBS. */
const FEATURES = 'popup,width=900,height=900';

/** The Players page's way to open the drink wheel in its own window. */
export function DrinkWheelLauncher({ tournament, attendees }: { tournament: string; attendees: Attendee[] }) {
  const count = attendees.filter(a => a.setup).length;
  const open = () => {
    const win = window.open(`/wheel?${new URLSearchParams({ tournament })}`, WINDOW_NAME, FEATURES);
    win?.focus();
  };
  return (
    <section className="drink-wheel" aria-labelledby="drink-wheel-title">
      <h2 id="drink-wheel-title">Free drink</h2>
      <p>
        {count === 0 ? 'Tick “Setup” for everyone who brought one, then spin for who gets a free drink.'
          : `${count} ${count === 1 ? 'player' : 'players'} brought a setup. The wheel opens in its own window, to capture on stream.`}
      </p>
      <button type="button" className="btn btn-primary" onClick={open}>Open the free drink wheel</button>
    </section>
  );
}

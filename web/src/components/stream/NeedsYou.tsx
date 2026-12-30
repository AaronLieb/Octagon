import React from 'react';
import { Set, WatcherStatus } from '../../types';

interface Props {
  set: Set | null;
  watcher: WatcherStatus | null;
  /** Opens the report by hand at a game, counted from 1. */
  onReport: (game: number) => void;
  /** Cancels a game the watcher wasn't sure of, as one replayed: it doesn't count. */
  onReplayed: (set: Set, game: number) => void;
  /** Whether the set's entrant 1 is on the right of the screen. */
  swapped: boolean;
  /** Sets which way round the players are: also how a TO says they're right. */
  onSwap: (set: Set, swapped: boolean) => void;
}

interface Alert {
  key: string;
  tone: 'warn' | 'danger';
  title: string;
  body: string;
  actions: React.ReactNode;
}

/** A reason, like "the game took only 40 seconds: did the players reset it?", as a sentence. */
const sentence = (reason: string) =>
  reason ? `${reason[0].toUpperCase()}${reason.slice(1)}${/[.?!]$/.test(reason) ? '' : '.'} ` : '';

const time = (at: string) => new Date(at).toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' });

/** What the stream watcher can't do without a TO: a game it wasn't sure of, a score start.gg won't take. */
export function NeedsYou({ set, watcher, onReport, onReplayed, swapped, onSwap }: Props) {
  if (!watcher) return null;
  const alerts: Alert[] = [];
  const mine = set && watcher.setId === set.id;

  if (set && mine && watcher.checkSides) {
    const [left, right] = swapped ? [set.player2.name, set.player1.name] : [set.player1.name, set.player2.name];
    const [leftChar, rightChar] = watcher.characters ?? ['', ''];
    const playing = (name: string, character: string) => (character ? `${name} as ${character}` : name);
    alerts.push({
      key: 'sides',
      tone: 'warn',
      title: "Check the players' sides",
      body: `What they've played before doesn't say who is who. The watcher has ${playing(left, leftChar)} on the left and ${playing(right, rightChar)} on the right.`,
      actions: (
        <>
          <button type="button" className="btn btn-secondary" onClick={() => onSwap(set, !swapped)}>Swap sides</button>
          <button type="button" className="btn btn-primary" onClick={() => onSwap(set, swapped)}>They're right</button>
        </>
      ),
    });
  }

  if (set && mine && watcher.unsure) {
    const n = watcher.unsure;
    // The problem reads like "Game 3: a quit".
    const reason = (watcher.problem ?? '').replace(/^Game \d+: /, '').replace(/\.$/, '');
    alerts.push({
      key: 'unsure',
      tone: 'warn',
      title: `Game ${n}: the watcher isn't sure who won`,
      body: `${sentence(reason)}It carries on from game ${n + 1} once game ${n} is reported, or from game ${n} again if it's cancelled.`,
      actions: (
        <>
          <button type="button" className="btn btn-secondary" onClick={() => onReplayed(set, n)}>Cancel game</button>
          <button type="button" className="btn btn-primary" onClick={() => onReport(n)}>Report game {n}</button>
        </>
      ),
    });
  } else if (watcher.problem) {
    alerts.push({
      key: 'problem',
      tone: 'warn',
      title: 'The watcher has stopped reporting',
      body: watcher.problem,
      actions: set ? <button type="button" className="btn btn-primary" onClick={() => onReport(0)}>Report by hand</button> : null,
    });
  }

  if (watcher.retrying) {
    const { since, tries, error } = watcher.retrying;
    alerts.push({
      key: 'retrying',
      tone: 'danger',
      title: "The latest score isn't saved on start.gg yet",
      body: `It was refused at ${time(since)}: ${error}. The watcher tries again every 10 s, ${tries} ${tries === 1 ? 'try' : 'tries'} so far.`,
      actions: null,
    });
  }

  return (
    <section className="needs-you" aria-label="Needs you">
      <h2>Needs you {alerts.length > 0 && <span className="needs-count">{alerts.length}</span>}</h2>
      {alerts.length === 0 ? (
        <p className="all-clear">All clear: the watcher is sure of every game so far.</p>
      ) : (
        alerts.map(a => (
          <div key={a.key} className={`alert ${a.tone}`} role="alert">
            <span className="alert-icon" aria-hidden="true">{a.tone === 'danger' ? '!' : '?'}</span>
            <div className="alert-text">
              <strong>{a.title}</strong>
              <span>{a.body}</span>
            </div>
            {a.actions && <div className="alert-actions">{a.actions}</div>}
          </div>
        ))
      )}
    </section>
  );
}

import React, { useEffect, useRef, useState } from 'react';
import { api, errorMessage, post } from '../utils/api';
import { ErrorMessage } from './common/LoadingError';
import './AddAttendee.css';

export const MAIN = 'ultimate-singles';
export const REDEMPTION = 'redemption-bracket';
/** How long to wait after typing stops before searching. */
export const SEARCH_DELAY_MS = 300;
export const MIN_SEARCH = 1;
/** start.gg's longest tag. */
export const MAX_TAG = 25;

export interface TournamentEvent {
  name: string;
  slug: string;
  started?: boolean;
}

export type Region = 'octagon' | 'washington' | 'oregon' | 'vancouver' | 'other';

export interface FoundPlayer {
  playerId: string;
  prefix?: string;
  gamerTag: string;
  aliases?: string[];
  octagons: number;
  image?: string;
  location?: string;
  region: Region;
  registered: boolean;
}

interface SearchResponse {
  players: FoundPlayer[];
  login?: boolean;
  error?: string;
}

interface AddResponse {
  participantId: string;
  gamerTag: string;
  event: string;
}

const REGION_LABELS: Record<Region, string> = {
  octagon: 'Been to the Octagon',
  washington: 'Washington',
  oregon: 'Oregon',
  vancouver: 'Vancouver, Canada',
  other: 'Everyone else',
};

/** The event a new player joins unless the TO picks another: main, until it starts. */
export function defaultEvent(events: TournamentEvent[]): TournamentEvent | undefined {
  const open = events.filter(e => !e.started);
  return open.find(e => e.slug === MAIN) ?? open.find(e => e.slug === REDEMPTION) ?? open[0];
}

interface Props {
  tournament: string;
  events: TournamentEvent[];
  /** Whether the website is logged in to start.gg, which adding needs. */
  canAdd: boolean;
  onAdded: () => void;
}

/** Adds a player to the tournament on start.gg: one found there, or, by tag alone, one without an account. */
export function AddAttendee({ tournament, events, canAdd, onAdded }: Props) {
  const [chosen, setChosen] = useState('');
  const [adding, setAdding] = useState(false);
  const [added, setAdded] = useState('');
  const [error, setError] = useState('');
  // Players added here, until the search catches up.
  const [justAdded, setJustAdded] = useState<Record<string, boolean>>({});

  const open = events.filter(e => !e.started);
  // A chosen event that has since started can't be joined, so fall back.
  const event = open.find(e => e.slug === chosen) ?? defaultEvent(events);

  const add = async (player: { playerId?: string; prefix?: string; gamerTag: string }): Promise<boolean> => {
    if (!event) return false;
    setAdding(true);
    setError('');
    setAdded('');
    try {
      const res = await post<AddResponse>('/api/attendees', { tournament, event: event.slug, ...player });
      setAdded(`Added ${res.gamerTag} to ${res.event}`);
      if (player.playerId) setJustAdded(a => ({ ...a, [player.playerId!]: true }));
      onAdded();
      return true;
    } catch (err) {
      setError(`${player.gamerTag.trim()} not added: ${errorMessage(err)}`);
      return false;
    } finally {
      setAdding(false);
    }
  };

  return (
    <section className="add-attendee" aria-label="Add attendee">
      {event ? (
        <PlayerSearch
          tournament={tournament}
          justAdded={justAdded}
          disabled={!canAdd || adding}
          eventName={event.name}
          onAdd={add}
          events={
            <div className="add-attendee-events" role="group" aria-label="Add to">
              {events.map(e => (
                <button
                  key={e.slug}
                  type="button"
                  className={e.slug === event.slug ? 'chosen' : ''}
                  aria-pressed={e.slug === event.slug}
                  disabled={e.started}
                  title={e.started ? `${e.name} has started` : `Add to ${e.name}`}
                  onClick={() => setChosen(e.slug)}
                >
                  {e.name}{e.started ? ' (started)' : ''}
                </button>
              ))}
            </div>
          }
        />
      ) : (
        <p className="add-attendee-note">Every event has started, so no one can join.</p>
      )}

      {added && <p className="add-attendee-done" role="status">{added}</p>}
      {error && <ErrorMessage message={error} />}
    </section>
  );
}

interface PlayerSearchProps {
  tournament: string;
  justAdded: Record<string, boolean>;
  disabled: boolean;
  eventName?: string;
  /** The choice of event, shown at the end of the search box. */
  events: React.ReactNode;
  onAdd: (player: { playerId?: string; prefix?: string; gamerTag: string }) => Promise<boolean>;
}

function PlayerSearch({ tournament, justAdded, disabled, eventName, events, onAdd }: PlayerSearchProps) {
  const [text, setText] = useState('');
  const [result, setResult] = useState<SearchResponse | null>(null);
  const [searching, setSearching] = useState(false);
  const [error, setError] = useState('');
  const sequence = useRef(0);

  const query = text.trim();
  useEffect(() => {
    const n = ++sequence.current;
    if (query.length < MIN_SEARCH) {
      setResult(null);
      setSearching(false);
      return;
    }
    setSearching(true);
    const timer = setTimeout(async () => {
      try {
        const res = await api<SearchResponse>(`/api/players/search?${new URLSearchParams({ tournament, q: query })}`);
        if (n !== sequence.current) return; // a newer search is on its way
        setResult(res);
        setError('');
      } catch (err) {
        if (n === sequence.current) setError(errorMessage(err));
      } finally {
        if (n === sequence.current) setSearching(false);
      }
    }, SEARCH_DELAY_MS);
    return () => clearTimeout(timer);
  }, [query, tournament]);

  const players = result?.players ?? [];
  const guestTag = query.slice(0, MAX_TAG);
  return (
    <div className="add-attendee-search">
      <div className="add-attendee-bar">
        <span className="add-attendee-plus" aria-hidden="true">+</span>
        <input
          type="search"
          placeholder="Add a player: search start.gg, or type a new tag"
          aria-label="Add a player"
          value={text}
          onChange={e => setText(e.target.value)}
        />
        {events}
      </div>
      {searching && <span className="add-attendee-note" role="status">Searching…</span>}
      {error && <ErrorMessage message={`Search failed: ${error}`} />}
      {result?.error && <p className="add-attendee-note">{result.error}</p>}
      {result && !searching && players.length === 0 && <p className="add-attendee-note">No one on start.gg is named “{query}”</p>}
      {query && (
        <ul className="found-players" aria-label="Players found">
          {players.map((p, i) => {
            const registered = p.registered || justAdded[p.playerId];
            const heading = i === 0 || players[i - 1].region !== p.region;
            const details = [
              p.location,
              p.octagons > 0 && `${p.octagons} Octagon${p.octagons === 1 ? '' : 's'}`,
              p.aliases?.length && `formerly ${p.aliases.join(', ')}`,
            ].filter(Boolean).join(' · ');
            return (
              <React.Fragment key={p.playerId}>
                {heading && <li className="found-region" aria-hidden="true">{REGION_LABELS[p.region]}</li>}
                <li className="found-player">
                  <Avatar player={p} />
                  <div className="found-name">
                    <span>
                      {p.prefix && <span className="found-prefix">{p.prefix} </span>}
                      {p.gamerTag}
                    </span>
                    {details && <span className="found-details">{details}</span>}
                  </div>
                  {registered ? (
                    <span className="found-registered">Registered</span>
                  ) : (
                    <button
                      type="button"
                      className="btn btn-primary"
                      disabled={disabled}
                      aria-label={`Add ${p.gamerTag}`}
                      title={eventName ? `Add to ${eventName}` : undefined}
                      onClick={() => onAdd({ playerId: p.playerId, prefix: p.prefix, gamerTag: p.gamerTag })}
                    >
                      Add
                    </button>
                  )}
                </li>
              </React.Fragment>
            );
          })}
          <li className="found-player found-guest">
            <span className="found-avatar initial" aria-hidden="true">+</span>
            <div className="found-name">
              <span>{guestTag}</span>
              <span className="found-details">No start.gg account: added by tag alone</span>
            </div>
            <button
              type="button"
              className="btn btn-secondary"
              disabled={disabled}
              aria-label={`Add ${guestTag} without a start.gg account`}
              title={eventName ? `Add to ${eventName}` : undefined}
              onClick={async () => {
                if (await onAdd({ gamerTag: guestTag })) setText('');
              }}
            >
              Add
            </button>
          </li>
        </ul>
      )}
    </div>
  );
}

function Avatar({ player }: { player: FoundPlayer }) {
  const [failed, setFailed] = useState(false);
  if (player.image && !failed) {
    return <img className="found-avatar" src={player.image} alt="" loading="lazy" onError={() => setFailed(true)} />;
  }
  return <span className="found-avatar initial" aria-hidden="true">{player.gamerTag.charAt(0).toUpperCase()}</span>;
}

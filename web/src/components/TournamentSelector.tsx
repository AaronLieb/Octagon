import React, { useEffect, useId, useRef, useState } from 'react';
import { api } from '../utils/api';
import { useTournament } from '../utils/tournament';
import './TournamentSelector.css';

/** A tournament as the API names it. */
export interface TournamentInfo {
  name: string;
  /** As in its address, without "tournament/": octagon-193. */
  slug: string;
  startAt?: string;
  /** The tournament's own, so the date is the night it's on. */
  timezone?: string;
}

const RECENT_KEY = 'recent-tournaments';
const RECENT_MAX = 5;
/** start.gg sends people to this week's Octagon from this slug. */
const THIS_WEEK = 'octagon';

function recentTournaments(): TournamentInfo[] {
  try {
    const recent = JSON.parse(localStorage.getItem(RECENT_KEY) || '[]');
    return Array.isArray(recent) ? recent.filter(t => t && typeof t.slug === 'string' && typeof t.name === 'string') : [];
  } catch {
    return [];
  }
}

function remember(info: TournamentInfo) {
  const recent = [info, ...recentTournaments().filter(t => t.slug !== info.slug)].slice(0, RECENT_MAX);
  localStorage.setItem(RECENT_KEY, JSON.stringify(recent));
}

/** "Tue, Dec 22", on the tournament's own calendar. */
export function tournamentDate(info: TournamentInfo): string {
  if (!info.startAt) return '';
  const date = new Date(info.startAt);
  if (Number.isNaN(date.getTime())) return '';
  const options: Intl.DateTimeFormatOptions = { weekday: 'short', month: 'short', day: 'numeric' };
  try {
    return date.toLocaleDateString('en-US', { ...options, timeZone: info.timezone || undefined });
  } catch {
    return date.toLocaleDateString('en-US', options); // a time zone the browser doesn't know
  }
}

const describe = (info: TournamentInfo) => [tournamentDate(info), info.slug].filter(Boolean).join(' · ');

/**
 * The tournament every page is about: its name, date and slug, in a button
 * that opens a menu to change it, by slug or to one used before.
 */
export function TournamentSelector() {
  const [tournament, setTournament] = useTournament();
  const [info, setInfo] = useState<TournamentInfo>();
  const [error, setError] = useState('');
  const [open, setOpen] = useState(false);
  const [input, setInput] = useState(tournament);
  const button = useRef<HTMLButtonElement>(null);
  const menu = useRef<HTMLDivElement>(null);
  const field = useRef<HTMLInputElement>(null);
  const id = useId();

  useEffect(() => {
    let current = true;
    setInfo(undefined);
    setError('');
    api<TournamentInfo>(`/api/tournament?tournament=${encodeURIComponent(tournament)}`)
      .then(found => {
        if (!current) return;
        if (!found?.name || !found.slug) return; // nothing to show but the slug
        setInfo(found);
        remember(found);
      })
      .catch(err => current && setError(err instanceof Error ? err.message : "Couldn't find it"));
    return () => {
      current = false;
    };
  }, [tournament]);

  const close = (refocus: boolean) => {
    setOpen(false);
    if (refocus) button.current?.focus();
  };

  useEffect(() => {
    if (!open) return;
    setInput(tournament);
    field.current?.focus();
    field.current?.select();
    const onPointer = (e: PointerEvent) => {
      const target = e.target as Node;
      if (!menu.current?.contains(target) && !button.current?.contains(target)) close(false);
    };
    document.addEventListener('pointerdown', onPointer);
    return () => document.removeEventListener('pointerdown', onPointer);
  }, [open, tournament]);

  const choose = (slug: string) => {
    const next = slug.trim();
    if (next && next !== tournament) setTournament(next);
    close(true);
  };

  const onMenuKey = (e: React.KeyboardEvent) => {
    if (e.key === 'Escape') {
      e.stopPropagation();
      close(true);
    }
  };

  const recent = recentTournaments().filter(t => t.slug !== info?.slug);
  const options: { slug: string; name: string; detail: string }[] = [
    ...(tournament !== THIS_WEEK ? [{ slug: THIS_WEEK, name: "This week's Octagon", detail: THIS_WEEK }] : []),
    ...recent.map(t => ({ slug: t.slug, name: t.name, detail: describe(t) })),
  ];

  return (
    <div className="tournament-selector">
      <button
        ref={button}
        type="button"
        className="tournament-button"
        aria-label={`Tournament: ${info?.name ?? tournament}`}
        aria-haspopup="dialog"
        aria-expanded={open}
        aria-controls={open ? id : undefined}
        onClick={() => setOpen(o => !o)}
      >
        <span className="tournament-text">
          <span className="tournament-name">{info?.name ?? tournament}</span>
          <span className={`tournament-detail${error ? ' not-found' : ''}`}>
            {error ? 'Not found on start.gg' : info ? describe(info) : 'Loading…'}
          </span>
        </span>
        <svg width="14" height="14" viewBox="0 0 14 14" aria-hidden="true">
          <path d="M3 5l4 4 4-4" fill="none" stroke="currentColor" strokeWidth="1.6" />
        </svg>
      </button>
      {open && (
        <div ref={menu} id={id} className="tournament-menu" role="dialog" aria-label="Change tournament" onKeyDown={onMenuKey}>
          {info && (
            <a
              className="tournament-link"
              href={`https://www.start.gg/tournament/${encodeURIComponent(info.slug)}`}
              target="_blank"
              rel="noopener noreferrer"
            >
              <span className="tournament-link-text">
                <span className="tournament-name">Open on start.gg</span>
                <span className="tournament-detail">{info.name}</span>
              </span>
              <span aria-hidden="true">↗</span>
            </a>
          )}
          <form
            onSubmit={e => {
              e.preventDefault();
              choose(input);
            }}
          >
            <label htmlFor={`${id}-slug`}>Tournament</label>
            <input
              ref={field}
              id={`${id}-slug`}
              type="text"
              value={input}
              onChange={e => setInput(e.target.value)}
              placeholder="octagon-193"
              autoComplete="off"
              spellCheck={false}
            />
            <p className="tournament-hint">The slug in its start.gg address. Enter to switch.</p>
          </form>
          {options.length > 0 && (
            <ul className="tournament-options" aria-label="Recent tournaments">
              {options.map(o => (
                <li key={o.slug}>
                  <button type="button" onClick={() => choose(o.slug)}>
                    <span className="tournament-name">{o.name}</span>
                    <span className="tournament-detail">{o.detail}</span>
                  </button>
                </li>
              ))}
            </ul>
          )}
        </div>
      )}
    </div>
  );
}

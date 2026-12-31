import { useEffect } from 'react';
import { Link, useLocation } from 'react-router-dom';
import { TournamentSelector } from './TournamentSelector';
import { useNavSlotRef } from './common/NavSlots';

/** Each page, with the paths it covers: Setup holds seeding and conflicts. */
const PAGES: [string, string, string[]][] = [
  ['/report', 'Run', ['/report', '/']],
  ['/attendees', 'Players', ['/attendees']],
  ['/seeds', 'Setup', ['/seeds', '/conflicts']],
  ['/stream', 'Stream', ['/stream']],
  ['/results', 'Results', ['/results']],
];

/** Whether a key press is ⌘O, or Ctrl+O off a Mac: by the key's place, so any layout works. */
export const isSearchKey = (e: KeyboardEvent) =>
  (e.metaKey || e.ctrlKey) && !e.altKey && !e.shiftKey && (e.code === 'KeyO' || e.key.toLowerCase() === 'o');

export function NavBar() {
  const location = useLocation();

  // On every page, before anything else sees it, so the browser's Open File never opens.
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (!isSearchKey(e)) return;
      e.preventDefault();
      e.stopPropagation();
      const input = document.querySelector<HTMLInputElement>('.nav-slot-search input');
      input?.focus();
      input?.select();
    };
    window.addEventListener('keydown', onKey, { capture: true });
    return () => window.removeEventListener('keydown', onKey, { capture: true });
  }, []);
  const searchRef = useNavSlotRef('search');
  const statusRef = useNavSlotRef('status');

  return (
    <nav className="navbar" aria-label="Pages">
      <div className="nav-container">
        <img src="/octagon-logo.png" alt="Octagon" className="nav-logo" />
        <div className="nav-links">
          {PAGES.map(([path, label, covers]) => (
            <Link key={path} to={path} className="nav-tab" aria-current={covers.includes(location.pathname) ? 'page' : undefined}>
              {label}
            </Link>
          ))}
        </div>
      </div>
      <div className="nav-slot-search" ref={searchRef} />
      <div className="nav-slot-status" ref={statusRef} />
      <TournamentSelector />
    </nav>
  );
}

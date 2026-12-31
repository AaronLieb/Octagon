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

/** Whether keys typed now go into a field, where F is a letter, not a shortcut. */
const typingIn = (el: Element | null) =>
  el instanceof HTMLElement && (el.isContentEditable || ['INPUT', 'TEXTAREA', 'SELECT'].includes(el.tagName));

export function NavBar() {
  const location = useLocation();

  // F goes to the page's search, wherever the page is, unless typing.
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key.toLowerCase() !== 'f' || e.metaKey || e.ctrlKey || e.altKey || typingIn(document.activeElement)) return;
      const input = document.querySelector<HTMLInputElement>('.nav-slot-search input');
      if (!input) return;
      e.preventDefault();
      input.focus();
      input.select();
    };
    document.addEventListener('keydown', onKey);
    return () => document.removeEventListener('keydown', onKey);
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

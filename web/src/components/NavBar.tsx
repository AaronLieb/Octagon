import { Link, useLocation } from 'react-router-dom';
import { TournamentSelector } from './TournamentSelector';

const PAGES = [
  ['/attendees', 'Attendees'],
  ['/seeds', 'Seeds'],
  ['/report', 'Report'],
  ['/stream', 'Stream'],
  ['/results', 'Results'],
  ['/conflicts', 'Conflicts'], // the least used
];

export function NavBar() {
  const location = useLocation();
  const isActive = (path: string) => location.pathname === path || (path === '/report' && location.pathname === '/');

  return (
    <nav className="navbar" aria-label="Pages">
      <div className="nav-container">
        <img src="/octagon-logo.png" alt="Octagon" className="nav-logo" />
        <div className="nav-links">
          {PAGES.map(([path, label]) => (
            <Link key={path} to={path} className="nav-tab" aria-current={isActive(path) ? 'page' : undefined}>
              {label}
            </Link>
          ))}
        </div>
      </div>
      <TournamentSelector />
    </nav>
  );
}

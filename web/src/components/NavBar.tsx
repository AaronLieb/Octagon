import React, { useState, useEffect } from 'react';
import { Link, useLocation } from 'react-router-dom';
import { setTournament, getTournament } from '../utils/tournament';

const PAGES = [
  ['/attendees', 'Attendees'],
  ['/seeds', 'Seeds'],
  ['/report', 'Report'],
  ['/results', 'Results'],
  ['/conflicts', 'Conflicts'], // the least used
];

export function NavBar() {
  const location = useLocation();
  const [tournamentInput, setTournamentInput] = useState(getTournament());

  useEffect(() => {
    setTournamentInput(getTournament());
  }, []);

  const handleTournamentSave = () => {
    if (tournamentInput && tournamentInput !== getTournament()) {
      setTournament(tournamentInput);
    }
  };

  const handleKeyDown = (e: React.KeyboardEvent) => {
    if (e.key === 'Enter') {
      handleTournamentSave();
    }
  };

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
      <div className="tournament-selector">
        <label htmlFor="tournament">Tournament</label>
        <input
          id="tournament"
          type="text"
          value={tournamentInput}
          onChange={e => setTournamentInput(e.target.value)}
          onBlur={handleTournamentSave}
          onKeyDown={handleKeyDown}
          placeholder="octagon"
        />
      </div>
    </nav>
  );
}

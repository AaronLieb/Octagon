import React from 'react';
import { render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import App from './App';

const renderAt = (path: string) =>
  render(
    <MemoryRouter initialEntries={[path]}>
      <App />
    </MemoryRouter>
  );

const originalFetch = global.fetch;

beforeEach(() => {
  localStorage.clear();
  global.fetch = vi.fn().mockResolvedValue({
    ok: true,
    status: 200,
    json: async () => ({
      attendees: [{ id: '1', gamerTag: 'Player One', firstName: 'Test', lastName: 'User', playerId: '1', events: [], payment: '', notes: '' }],
      sets: [],
    }),
  });
});

afterEach(() => {
  global.fetch = originalFetch;
});

describe('App', () => {
  test('redirects / to the report page', async () => {
    renderAt('/');
    expect(await screen.findByText(/No open sets/)).toBeInTheDocument();
  });

  test('shows attendees for the default tournament', async () => {
    renderAt('/attendees');
    expect(await screen.findByText('Player One')).toBeInTheDocument();
    expect(global.fetch).toHaveBeenCalledWith(
      expect.stringContaining('/api/attendees?tournament=octagon'),
      expect.anything()
    );
  });

  test('opens the free drink wheel on its own, without the navigation', async () => {
    renderAt('/wheel?tournament=octagon-7');
    expect(await screen.findByText('Nobody has brought a setup yet: tick “Setup” beside them on the Players page.')).toBeInTheDocument();
    expect(screen.queryByRole('navigation')).not.toBeInTheDocument();
    expect(global.fetch).toHaveBeenCalledWith(expect.stringContaining('/api/attendees?tournament=octagon-7'), expect.anything());
  });

  test('shows the login form', () => {
    renderAt('/login');
    expect(screen.getByLabelText('Username')).toBeInTheDocument();
    expect(screen.getByLabelText('Password')).toBeInTheDocument();
  });
});

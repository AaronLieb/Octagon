import { render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { NavBar } from './NavBar';

const originalFetch = global.fetch;
beforeEach(() => {
  localStorage.clear();
  global.fetch = jest.fn().mockResolvedValue({
    ok: true,
    json: async () => ({ name: 'Octagon #193', slug: 'octagon-193', startAt: '2026-12-22T19:00:00-08:00', timezone: 'America/Los_Angeles' }),
  });
});
afterEach(() => {
  global.fetch = originalFetch;
});

function renderAt(path: string) {
  render(<MemoryRouter initialEntries={[path]}><NavBar /></MemoryRouter>);
}

test('marks the page you are on, and only that one', () => {
  renderAt('/seeds');
  const nav = screen.getByRole('navigation', { name: 'Pages' });
  expect(screen.getByRole('link', { name: 'Seeds' })).toHaveAttribute('aria-current', 'page');
  const others = ['Attendees', 'Conflicts', 'Report', 'Results'].map(name => screen.getByRole('link', { name }));
  others.forEach(link => expect(link).not.toHaveAttribute('aria-current'));
  expect(nav).toContainElement(others[0]);
});

test('lists the pages in the order of a tournament night, conflicts last', () => {
  renderAt('/report');
  expect(screen.getAllByRole('link').map(l => l.textContent)).toEqual(['Attendees', 'Seeds', 'Report', 'Stream', 'Results', 'Conflicts']);
});

test('the home page is the report page', () => {
  renderAt('/');
  expect(screen.getByRole('link', { name: 'Report' })).toHaveAttribute('aria-current', 'page');
});

test('shows which tournament the pages are about', async () => {
  renderAt('/report');
  expect(await screen.findByRole('button', { name: 'Tournament: Octagon #193' })).toHaveTextContent('Tue, Dec 22 · octagon-193');
});

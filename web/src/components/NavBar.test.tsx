import { act, createEvent, fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { NavBar } from './NavBar';
import { NavSlot, NavSlotsProvider } from './common/NavSlots';

const originalFetch = global.fetch;
beforeEach(() => {
  localStorage.clear();
  global.fetch = vi.fn().mockResolvedValue({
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
  renderAt('/attendees');
  const nav = screen.getByRole('navigation', { name: 'Pages' });
  expect(screen.getByRole('link', { name: 'Players' })).toHaveAttribute('aria-current', 'page');
  const others = ['Run', 'Setup', 'Stream', 'Results'].map(name => screen.getByRole('link', { name }));
  others.forEach(link => expect(link).not.toHaveAttribute('aria-current'));
  expect(nav).toContainElement(others[0]);
});

test('lists the pages in the order of a tournament night', () => {
  renderAt('/report');
  expect(screen.getAllByRole('link').map(l => l.textContent)).toEqual(['Run', 'Players', 'Setup', 'Stream', 'Results']);
});

test.each(['/seeds', '/conflicts'])('Setup covers %s', path => {
  renderAt(path);
  expect(screen.getByRole('link', { name: 'Setup' })).toHaveAttribute('aria-current', 'page');
});

test('the home page is the run page', () => {
  renderAt('/');
  expect(screen.getByRole('link', { name: 'Run' })).toHaveAttribute('aria-current', 'page');
});

test('a page puts its search in the navbar', () => {
  render(
    <MemoryRouter initialEntries={['/report']}>
      <NavSlotsProvider>
        <NavBar />
        <NavSlot name="search"><input aria-label="Page search" /></NavSlot>
      </NavSlotsProvider>
    </MemoryRouter>,
  );
  expect(screen.getByRole('navigation', { name: 'Pages' })).toContainElement(screen.getByRole('textbox', { name: 'Page search' }));
});

test('shows which tournament the pages are about', async () => {
  renderAt('/report');
  expect(await screen.findByRole('button', { name: 'Tournament: Octagon #193' })).toHaveTextContent('Tue, Dec 22 · octagon-193');
});

test('F goes to the page\'s search, but types an f while typing', () => {
  render(
    <MemoryRouter initialEntries={['/report']}>
      <NavSlotsProvider>
        <NavBar />
        <NavSlot name="search"><input aria-label="Page search" /></NavSlot>
        <input aria-label="Notes" />
      </NavSlotsProvider>
    </MemoryRouter>,
  );
  const search = screen.getByRole('textbox', { name: 'Page search' });
  const press = createEvent.keyDown(document.body, { key: 'f' });
  fireEvent(document.body, press);
  expect(press.defaultPrevented).toBe(true);
  expect(search).toHaveFocus();

  const notes = screen.getByRole('textbox', { name: 'Notes' });
  act(() => notes.focus());
  const typed = createEvent.keyDown(notes, { key: 'f' });
  fireEvent(notes, typed);
  expect(typed.defaultPrevented).toBe(false);
  expect(notes).toHaveFocus();
});

test('F does nothing on a page without a search, and ⌘F stays the browser\'s find', () => {
  renderAt('/stream');
  const press = createEvent.keyDown(document.body, { key: 'f' });
  fireEvent(document.body, press);
  expect(press.defaultPrevented).toBe(false);
  const find = createEvent.keyDown(document.body, { key: 'f', metaKey: true });
  fireEvent(document.body, find);
  expect(find.defaultPrevented).toBe(false);
});

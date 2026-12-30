import React from 'react';
import { act, fireEvent, render, screen, within } from '@testing-library/react';
import { NotificationHub, TOAST_MS } from './NotificationHub';
import { MAX_NOTICES, notices, notify, STORAGE_KEY } from '../../utils/notifications';

const tick = (ms: number) => act(async () => { jest.advanceTimersByTime(ms); });
const toasts = () => document.querySelectorAll('.toast');
const bell = () => screen.getByRole('button', { name: /^Notifications/ });

beforeEach(() => jest.useFakeTimers());
afterEach(() => jest.useRealTimers());

test('a notice pops up in the bottom right, and goes by itself', async () => {
  render(<NotificationHub />);
  act(() => { notify('ok', 'Reported Alice 3 - 1 Bob'); });
  expect(screen.getByRole('status')).toHaveTextContent('Reported Alice 3 - 1 Bob');
  await tick(TOAST_MS.ok - 100);
  expect(toasts()).toHaveLength(1);
  await tick(200);
  expect(toasts()).toHaveLength(0);
  // Still in the hub.
  fireEvent.click(bell());
  expect(within(screen.getByRole('region', { name: 'Notifications' })).getByText('Reported Alice 3 - 1 Bob')).toBeInTheDocument();
});

test('errors stay longer, as an alert', async () => {
  render(<NotificationHub />);
  act(() => { notify('error', 'Carol vs Dan not called: start.gg is down'); });
  expect(screen.getByRole('alert')).toHaveTextContent('start.gg is down');
  await tick(TOAST_MS.ok + 100);
  expect(toasts()).toHaveLength(1);
  await tick(TOAST_MS.error);
  expect(toasts()).toHaveLength(0);
});

test('stays while hovered, and once clicked until closed', async () => {
  render(<NotificationHub />);
  act(() => { notify('ok', 'one'); });
  fireEvent.mouseEnter(toasts()[0]);
  await tick(TOAST_MS.ok * 3);
  expect(toasts()).toHaveLength(1);
  fireEvent.mouseLeave(toasts()[0]);
  await tick(TOAST_MS.ok + 100);
  expect(toasts()).toHaveLength(0);

  act(() => { notify('ok', 'two'); });
  fireEvent.click(toasts()[0]);
  fireEvent.mouseLeave(toasts()[0]);
  await tick(TOAST_MS.ok * 3);
  expect(toasts()).toHaveLength(1);
  fireEvent.click(within(toasts()[0] as HTMLElement).getByRole('button', { name: 'Close' }));
  expect(toasts()).toHaveLength(0);
  expect(notices().map(n => n.text)).toEqual(['two', 'one']); // closing a pop-up keeps it in the hub
});

test('the bell counts new notices, lists them newest first, and clears them', async () => {
  render(<NotificationHub />);
  expect(bell()).toHaveAccessibleName('Notifications');
  act(() => {
    notify('ok', 'first');
    notify('error', 'second');
  });
  expect(bell()).toHaveAccessibleName('Notifications, 2 new');
  fireEvent.click(bell());
  const panel = screen.getByRole('region', { name: 'Notifications' });
  expect(within(panel).getAllByRole('listitem').map(li => li.querySelector('.hub-text')!.textContent)).toEqual(['second', 'first']);
  expect(toasts()).toHaveLength(0); // the panel shows them instead
  expect(bell()).toHaveAccessibleName('Notifications');
  fireEvent.click(within(panel).getByRole('button', { name: 'Clear all' }));
  expect(within(panel).getByText(/Nothing yet/)).toBeInTheDocument();
  expect(localStorage.getItem(STORAGE_KEY)).toBe('[]');
});

test("another tab's notices show in the hub, without popping up here", async () => {
  render(<NotificationHub />);
  const theirs = [{ id: 'x', at: new Date().toISOString(), tone: 'ok', text: 'Published 12 seeds' }];
  act(() => {
    localStorage.setItem(STORAGE_KEY, JSON.stringify(theirs));
    window.dispatchEvent(new StorageEvent('storage', { key: STORAGE_KEY }));
  });
  expect(toasts()).toHaveLength(0);
  expect(bell()).toHaveAccessibleName('Notifications, 1 new');
  fireEvent.click(bell());
  expect(screen.getByText('Published 12 seeds')).toBeInTheDocument();
});

test('keeps the newest, in local storage', () => {
  for (let i = 0; i < MAX_NOTICES + 5; i++) notify('info', `n${i}`);
  const kept = JSON.parse(localStorage.getItem(STORAGE_KEY)!);
  expect(kept).toHaveLength(MAX_NOTICES);
  expect(kept[0].text).toBe(`n${MAX_NOTICES + 4}`);
});

test('a broken store starts again rather than breaking the page', () => {
  localStorage.setItem(STORAGE_KEY, '{not json');
  render(<NotificationHub />);
  expect(notices()).toEqual([]);
  act(() => { notify('ok', 'works'); });
  expect(notices().map(n => n.text)).toEqual(['works']);
});

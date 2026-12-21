import { act, render, screen } from '@testing-library/react';
import { Freshness, STALE_MS, ago } from './Freshness';

beforeEach(() => {
  jest.useFakeTimers();
  jest.setSystemTime(new Date('2026-12-22T20:00:00Z'));
});

afterEach(() => jest.useRealTimers());

test('says how long ago, in seconds, then minutes', () => {
  const now = Date.now();
  expect(ago(new Date(now - 4_000), now)).toBe('4s ago');
  expect(ago(new Date(now - 125_000), now)).toBe('2 min ago');
  expect(ago(new Date(now + 2_000), now)).toBe('0s ago'); // a clock a little ahead
});

test('counts up, and turns amber once the data is old', () => {
  render(<Freshness updatedAt={new Date()} />);
  expect(screen.getByText('Live · updated 0s ago')).toHaveClass('live');
  act(() => { jest.advanceTimersByTime(5_000); });
  expect(screen.getByText('Live · updated 5s ago')).toBeInTheDocument();
  act(() => { jest.advanceTimersByTime(STALE_MS); });
  expect(screen.getByText('Updated 35s ago')).toHaveClass('stale');
});

test('says when a refresh failed', () => {
  render(<Freshness updatedAt={new Date()} error="Failed to fetch" />);
  const label = screen.getByText("Couldn't refresh · updated 0s ago");
  expect(label).toHaveClass('stale');
  expect(label).toHaveAttribute('title', expect.stringContaining('The last refresh failed: Failed to fetch'));
});

test('shows nothing before anything is loaded', () => {
  const { container } = render(<Freshness updatedAt={null} />);
  expect(container).toBeEmptyDOMElement();
});

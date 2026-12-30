// Adds jest-dom's matchers, like toBeInTheDocument, to Vitest's expect.
import '@testing-library/jest-dom/vitest';
import { forgetAll } from './utils/lastSeen';
import { resetNotices } from './utils/notifications';

// Testing Library's waitFor and findBy* advance fake timers only when they see
// Jest's: with Vitest's, they'd wait on a clock that never moves. Give them the
// one call they make.
Object.assign(globalThis, { jest: { advanceTimersByTime: (ms: number) => vi.advanceTimersByTime(ms) } });

// Each test starts with pages that have loaded nothing yet.
beforeEach(() => {
  forgetAll();
  resetNotices();
});

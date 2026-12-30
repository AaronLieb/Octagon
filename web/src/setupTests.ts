// jest-dom adds custom jest matchers for asserting on DOM nodes.
// allows you to do things like:
// expect(element).toHaveTextContent(/react/i)
// learn more: https://github.com/testing-library/jest-dom
import '@testing-library/jest-dom';
import { TextDecoder, TextEncoder } from 'util';
import { forgetAll } from './utils/lastSeen';
import { resetNotices } from './utils/notifications';

// react-router v7 needs these at import time, and Jest 27's jsdom lacks them.
Object.assign(global, { TextDecoder, TextEncoder });

// Each test starts with pages that have loaded nothing yet.
beforeEach(() => {
  forgetAll();
  resetNotices();
});

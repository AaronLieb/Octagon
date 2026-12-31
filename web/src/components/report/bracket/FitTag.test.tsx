import React from 'react';
import { render, screen } from '@testing-library/react';
import { FitTag } from './FitTag';

// jsdom has no layout: a tag here is as wide as 7px a character at full size,
// 6px a step down and 5px two down, in a space 100px wide.
const PER_CHAR = [7, 6, 5];
let restore: () => void;

beforeEach(() => {
  Object.defineProperty(HTMLElement.prototype, 'scrollWidth', {
    configurable: true,
    get(this: HTMLElement) { return (this.textContent?.length ?? 0) * PER_CHAR[Number(this.dataset.fit ?? 0)]; },
  });
  Object.defineProperty(HTMLElement.prototype, 'clientWidth', { configurable: true, get: () => 100 });
  restore = () => {
    // jsdom defines both on Element: deleting the overrides uncovers them.
    Reflect.deleteProperty(HTMLElement.prototype, 'scrollWidth');
    Reflect.deleteProperty(HTMLElement.prototype, 'clientWidth');
  };
});

afterEach(() => restore());

test.each([
  ['FourteenChars!', '0'],
  ['SixteenCharsLong', '1'],
  ['TwentyCharactersLong', '2'],
  ['ThisTagIsFarTooLongToFitAtAll', '2'],
])('%s fits at step %s', (name, step) => {
  render(<FitTag name={name} />);
  expect(screen.getByText(name).dataset.fit).toBe(step);
});

test('refits when the name changes', () => {
  const { rerender } = render(<FitTag name="TwentyCharactersLong" />);
  rerender(<FitTag name="Ace" />);
  expect(screen.getByText('Ace').dataset.fit).toBe('0');
});

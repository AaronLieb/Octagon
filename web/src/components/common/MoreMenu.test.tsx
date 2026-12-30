import type { Mock } from 'vitest';
import { fireEvent, render, screen } from '@testing-library/react';
import { MoreMenu } from './MoreMenu';

let edit: Mock;
let remove: Mock;

const renderMenu = () => {
  edit = vi.fn();
  remove = vi.fn();
  render(
    <>
      <MoreMenu label="More for Alice" items={[
        { label: 'Edit', onSelect: edit },
        { label: 'Locked', onSelect: vi.fn(), disabled: true },
        { label: 'Remove', onSelect: remove, danger: true },
      ]} />
      <p>Elsewhere</p>
    </>,
  );
  return screen.getByRole('button', { name: 'More for Alice' });
};

test('opens a menu of actions, and does the one chosen', () => {
  const button = renderMenu();
  expect(button).toHaveAttribute('aria-expanded', 'false');
  expect(screen.queryByRole('menu')).not.toBeInTheDocument();

  fireEvent.click(button);
  expect(button).toHaveAttribute('aria-expanded', 'true');
  expect(screen.getByRole('menuitem', { name: 'Edit' })).toHaveFocus();
  expect(screen.getByRole('menuitem', { name: 'Remove' })).toHaveClass('danger');

  fireEvent.click(screen.getByRole('menuitem', { name: 'Remove' }));
  expect(remove).toHaveBeenCalledTimes(1);
  expect(edit).not.toHaveBeenCalled();
  expect(screen.queryByRole('menu')).not.toBeInTheDocument();
  expect(button).toHaveFocus();
});

test('moves with the arrow keys, skipping what is disabled, and closes with Escape', () => {
  const button = renderMenu();
  fireEvent.click(button);
  const menu = screen.getByRole('menu');
  fireEvent.keyDown(menu, { key: 'ArrowDown' });
  expect(screen.getByRole('menuitem', { name: 'Remove' })).toHaveFocus();
  fireEvent.keyDown(menu, { key: 'ArrowDown' });
  expect(screen.getByRole('menuitem', { name: 'Edit' })).toHaveFocus(); // around to the top
  fireEvent.keyDown(menu, { key: 'ArrowUp' });
  expect(screen.getByRole('menuitem', { name: 'Remove' })).toHaveFocus();

  fireEvent.keyDown(menu, { key: 'Escape' });
  expect(screen.queryByRole('menu')).not.toBeInTheDocument();
  expect(button).toHaveFocus();
});

test('closes when something else is clicked', () => {
  const button = renderMenu();
  fireEvent.click(button);
  fireEvent.pointerDown(screen.getByText('Elsewhere'));
  expect(screen.queryByRole('menu')).not.toBeInTheDocument();
  expect(edit).not.toHaveBeenCalled();
});

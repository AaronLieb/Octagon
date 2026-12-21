import React, { useEffect, useId, useLayoutEffect, useRef, useState } from 'react';
import './MoreMenu.css';

export interface MoreMenuItem {
  label: string;
  onSelect: () => void;
  /** Removes or deletes something: shown in red. */
  danger?: boolean;
  disabled?: boolean;
}

interface Props {
  /** What the button is for, for screen readers: "More for Alice". */
  label: string;
  items: MoreMenuItem[];
}

/** Space kept between the menu and the edge of the window. */
const MARGIN = 8;

/**
 * A ⋯ button with a menu of actions that are rarely needed, kept out of the way.
 * The menu is placed against the window, so a table that hides its overflow
 * doesn't cut it off.
 */
export function MoreMenu({ label, items }: Props) {
  const [open, setOpen] = useState(false);
  const [position, setPosition] = useState<React.CSSProperties>({});
  const button = useRef<HTMLButtonElement>(null);
  const menu = useRef<HTMLDivElement>(null);
  const id = useId();

  const close = (refocus: boolean) => {
    setOpen(false);
    if (refocus) button.current?.focus();
  };

  // Below the button, or above it if there's no room, right-aligned with it.
  useLayoutEffect(() => {
    if (!open || !button.current || !menu.current) return;
    const b = button.current.getBoundingClientRect();
    const height = menu.current.offsetHeight;
    const below = b.bottom + 4 + height <= window.innerHeight - MARGIN;
    setPosition({
      top: below ? b.bottom + 4 : Math.max(MARGIN, b.top - 4 - height),
      right: Math.max(MARGIN, window.innerWidth - b.right),
    });
    menu.current.querySelector<HTMLButtonElement>('[role="menuitem"]:not(:disabled)')?.focus();
  }, [open]);

  // A click elsewhere, scrolling or resizing closes it.
  useEffect(() => {
    if (!open) return;
    const onPointer = (e: PointerEvent) => {
      const target = e.target as Node;
      if (!menu.current?.contains(target) && !button.current?.contains(target)) close(false);
    };
    const onMove = () => close(false);
    document.addEventListener('pointerdown', onPointer);
    window.addEventListener('resize', onMove);
    window.addEventListener('scroll', onMove, true);
    return () => {
      document.removeEventListener('pointerdown', onPointer);
      window.removeEventListener('resize', onMove);
      window.removeEventListener('scroll', onMove, true);
    };
  }, [open]);

  const onKeyDown = (e: React.KeyboardEvent) => {
    const options = Array.from(menu.current?.querySelectorAll<HTMLButtonElement>('[role="menuitem"]:not(:disabled)') ?? []);
    const at = options.indexOf(document.activeElement as HTMLButtonElement);
    const move = (i: number) => options[(i + options.length) % options.length]?.focus();
    switch (e.key) {
      case 'Escape': close(true); break;
      case 'Tab': close(false); return; // let focus move on
      case 'ArrowDown': move(at + 1); break;
      case 'ArrowUp': move(at - 1); break;
      case 'Home': move(0); break;
      case 'End': move(options.length - 1); break;
      default: return;
    }
    e.preventDefault();
    e.stopPropagation(); // keeps pages' keyboard shortcuts out of it
  };

  return (
    <>
      <button
        ref={button}
        type="button"
        className="more-button"
        aria-label={label}
        aria-haspopup="menu"
        aria-expanded={open}
        aria-controls={open ? id : undefined}
        onClick={() => setOpen(o => !o)}
      >
        <span aria-hidden="true">⋯</span>
      </button>
      {open && (
        <div ref={menu} id={id} className="more-menu" role="menu" aria-label={label} style={position} onKeyDown={onKeyDown}>
          {items.map(item => (
            <button
              key={item.label}
              type="button"
              role="menuitem"
              className={item.danger ? 'danger' : ''}
              disabled={item.disabled}
              onClick={() => {
                close(true);
                item.onSelect();
              }}
            >
              {item.label}
            </button>
          ))}
        </div>
      )}
    </>
  );
}

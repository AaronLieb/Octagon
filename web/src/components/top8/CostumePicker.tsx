import React, { useEffect, useLayoutEffect, useRef, useState } from 'react';
import { Hit, WIDTH, costumes, iconOf } from './layout';

interface Props {
  hit: Hit;
  /** Whose character it is, like "Ann’s Steve". */
  label: string;
  /** The graphic's preview, which the picker is placed in. */
  preview: HTMLElement | null;
  onPick: (costume: number) => void;
  /** Closes it; `refocus` returns focus to what opened it. */
  onClose: (refocus: boolean) => void;
}

const COLUMNS = 4;
const MARGIN = 8;

/** A character's costumes as stock icons, beside where it is drawn, to choose the one a player uses. */
export function CostumePicker({ hit, label, preview, onPick, onClose }: Props) {
  const box = useRef<HTMLDivElement>(null);
  const [position, setPosition] = useState<React.CSSProperties>({ visibility: 'hidden' });

  // Below what was clicked, or above it if there's no room, or over a card's top: always within the preview.
  useLayoutEffect(() => {
    if (!box.current || !preview) return;
    const scale = preview.clientWidth / WIDTH;
    const width = box.current.offsetWidth, height = box.current.offsetHeight;
    const x = hit.x * scale, y = hit.y * scale, w = hit.w * scale, h = hit.h * scale;
    let top = y + h + MARGIN;
    if (h > height * 1.5) top = y + MARGIN;
    else if (top + height > preview.clientHeight) top = y - MARGIN - height;
    const clamp = (value: number, high: number) => Math.max(MARGIN, Math.min(high - MARGIN, value));
    setPosition({ left: clamp(x + w / 2 - width / 2, preview.clientWidth - width), top: clamp(top, preview.clientHeight - height) });
    box.current.querySelector<HTMLButtonElement>('[aria-pressed="true"]')?.focus();
  }, [hit, preview]);

  useEffect(() => {
    const onPointer = (e: PointerEvent) => {
      if (!box.current?.contains(e.target as Node)) onClose(false);
    };
    const onResize = () => onClose(false);
    document.addEventListener('pointerdown', onPointer);
    window.addEventListener('resize', onResize);
    return () => {
      document.removeEventListener('pointerdown', onPointer);
      window.removeEventListener('resize', onResize);
    };
  }, [onClose]);

  const onKeyDown = (e: React.KeyboardEvent) => {
    const options = Array.from(box.current?.querySelectorAll<HTMLButtonElement>('button') ?? []);
    const at = options.indexOf(document.activeElement as HTMLButtonElement);
    const move = (i: number) => options[Math.max(0, Math.min(options.length - 1, i))]?.focus();
    switch (e.key) {
      case 'Escape': onClose(true); break;
      case 'Tab': onClose(false); return; // let focus move on
      case 'ArrowRight': move(at + 1); break;
      case 'ArrowLeft': move(at - 1); break;
      case 'ArrowDown': move(at + COLUMNS); break;
      case 'ArrowUp': move(at - COLUMNS); break;
      case 'Home': move(0); break;
      case 'End': move(options.length - 1); break;
      default: return;
    }
    e.preventDefault();
    e.stopPropagation(); // keeps Esc from closing the whole dialog
  };

  const count = costumes(hit.character);
  return (
    <div ref={box} className="top8-costumes" role="group" aria-label={`Costume for ${label}`} style={position} onKeyDown={onKeyDown}>
      <p className="top8-costumes-label" aria-hidden="true">{label}</p>
      <div className="top8-costumes-grid">
        {Array.from({ length: count }, (_, i) => i + 1).map(costume => (
          <button
            key={costume}
            type="button"
            aria-label={`Costume ${costume}`}
            aria-pressed={costume === hit.costume}
            onClick={() => onPick(costume)}
          >
            <img src={iconOf({ id: hit.character, costume })} alt="" width={40} height={40} />
          </button>
        ))}
      </div>
    </div>
  );
}

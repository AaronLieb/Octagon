import React, { useEffect, useState } from 'react';
import { Character } from '../../types';
import { loadCharacters } from '../../utils/characters';

interface Props {
  /** The character, by start.gg name: "" if unknown. */
  character: string;
  count: number;
  /** Says whose they are, for screen readers. */
  label: string;
  /** The icons' size in pixels. */
  size?: number;
}

/** A player's stocks as in the game: their character's stock icon, once a stock. */
export function Stocks({ character, count, label, size = 20 }: Props) {
  const [characters, setCharacters] = useState<Character[]>([]);

  useEffect(() => {
    if (!character) return;
    let active = true;
    // Without the list the stocks are shown as dots.
    loadCharacters().then(chars => active && setCharacters(chars), () => {});
    return () => { active = false; };
  }, [character]);

  const id = character ? characters.find(c => c.name === character)?.id : undefined;
  const what = `${label}: ${count} stock${count === 1 ? '' : 's'}${character ? ` of ${character}` : ''}`;
  return (
    <span className="stocks" style={{ '--stock-size': `${size}px` } as React.CSSProperties} role="img" aria-label={what} title={what}>
      {Array.from({ length: count }, (_, i) =>
        id ? <img key={i} src={`/characters/${id}.webp`} alt="" width={size} height={size} /> : <span key={i} className="stock-dot" data-testid="stock-dot" />,
      )}
    </span>
  );
}

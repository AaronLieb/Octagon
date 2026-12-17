import React, { useEffect, useState } from 'react';
import { Character } from '../../types';
import { loadCharacters } from '../../utils/characters';

/** A character's stock icon. Decorative, so always show the name next to it. */
export function CharacterIcon({ name }: { name: string }) {
  const [characters, setCharacters] = useState<Character[]>([]);

  useEffect(() => {
    let active = true;
    // Without the list there is just no icon; the picker reports the failure.
    loadCharacters().then(chars => active && setCharacters(chars), () => {});
    return () => { active = false; };
  }, []);

  const id = characters.find(c => c.name === name)?.id;
  // An empty box keeps the layout still while the icon loads.
  return <div className="char-icon">{id && <img src={`/characters/${id}.webp`} alt="" width={32} height={32} />}</div>;
}

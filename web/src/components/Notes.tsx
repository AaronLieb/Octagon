import React, { useEffect, useRef, useState } from 'react';
import { flushSync } from 'react-dom';

const SAVE_DELAY_MS = 1000;

interface NotesProps {
  player: string;
  saved: string;
  onSave: (notes: string) => Promise<boolean>;
}

/**
 * Editable notes about a player, saved shortly after typing stops and on leaving
 * the box. What was typed stays until it is saved, whatever a refresh brings.
 */
export function Notes({ player, saved, onSave }: NotesProps) {
  const [draft, setDraft] = useState<string | null>(null); // null when there is nothing to save
  const [open, setOpen] = useState(false); // only matters on phones, where empty notes are hidden
  const inputRef = useRef<HTMLInputElement>(null);
  const queue = useRef(Promise.resolve());
  // The latest values, for saves that run after a delay.
  const latest = useRef({ draft, saved, onSave });
  latest.current = { draft, saved, onSave };

  // Saves run one at a time, so that an older one can't finish last.
  const flush = () => {
    queue.current = queue.current.then(async () => {
      const { draft: text, saved, onSave } = latest.current;
      if (text === null) return;
      const ok = text.trim() === saved || await onSave(text.trim());
      if (ok && document.activeElement !== inputRef.current) setDraft(d => (d === text ? null : d));
    });
  };

  useEffect(() => {
    if (draft === null) return;
    const timer = window.setTimeout(flush, SAVE_DELAY_MS);
    return () => window.clearTimeout(timer);
  }, [draft]); // eslint-disable-line react-hooks/exhaustive-deps -- flush reads the latest props through a ref

  const value = draft ?? saved;
  return (
    <div className={`notes ${open || value ? 'open' : ''}`}>
      <button
        type="button"
        className="btn btn-secondary notes-toggle"
        aria-label={`Edit notes for ${player}`}
        onClick={() => {
          // Phones only show the keyboard if this focuses before the tap ends.
          flushSync(() => setOpen(true));
          inputRef.current?.focus();
        }}
      >
        ✎
      </button>
      <input
        ref={inputRef}
        type="text"
        className="input"
        aria-label={`Notes for ${player}`}
        maxLength={500}
        value={value}
        placeholder="Add a note"
        title={value}
        onChange={e => setDraft(e.target.value)}
        onKeyDown={e => {
          if (e.key === 'Enter') e.currentTarget.blur();
        }}
        onBlur={() => {
          setOpen(false);
          flush();
        }}
      />
    </div>
  );
}

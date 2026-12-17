import React, { useState, useEffect, useRef } from 'react';
import { rankSearch } from '../../utils/rankSearch';
import './ListSearch.css';

type Key = string | number;

interface ListSearchProps<T> {
  items: T[];
  getKey: (item: T) => Key;
  getLabel: (item: T) => string;
  onSelect: (item: T) => void;
  filterFn?: (query: string, items: T[], getLabel: (item: T) => string) => T[];
  placeholder?: string;
  emptyMessage?: string;
  /** Focus the search box even where that opens an on-screen keyboard. */
  alwaysFocus?: boolean;
}

const hasTouchScreen = () => window.matchMedia?.('(pointer: coarse)').matches ?? false;

export function ListSearch<T>({
  items, getKey, getLabel, onSelect, filterFn, placeholder, emptyMessage, alwaysFocus,
}: ListSearchProps<T>) {
  const [query, setQuery] = useState('');
  // Highlight an item rather than a position, because the list can change while
  // it is open. Null highlights the first one.
  const [selectedKey, setSelectedKey] = useState<Key | null>(null);
  const inputRef = useRef<HTMLInputElement>(null);
  const selectedRef = useRef<HTMLButtonElement>(null);

  const filtered = (filterFn || rankSearch)(query, items, getLabel);
  const selectedIndex = Math.max(0, filtered.findIndex(item => getKey(item) === selectedKey));

  useEffect(() => {
    if (alwaysFocus || !hasTouchScreen()) inputRef.current?.focus();
  }, [alwaysFocus]);

  useEffect(() => {
    if (selectedKey !== null) selectedRef.current?.scrollIntoView?.({ block: 'nearest' });
  }, [selectedKey]);

  const handleKeyDown = (e: React.KeyboardEvent) => {
    if (!['ArrowDown', 'ArrowUp', 'Enter', 'Escape'].includes(e.key)) return;
    e.preventDefault();
    e.stopPropagation();
    if (filtered.length === 0) return;

    if (e.key === 'ArrowDown') {
      setSelectedKey(getKey(filtered[Math.min(selectedIndex + 1, filtered.length - 1)]));
    } else if (e.key === 'ArrowUp') {
      setSelectedKey(getKey(filtered[Math.max(selectedIndex - 1, 0)]));
    } else if (e.key === 'Enter') {
      onSelect(filtered[selectedIndex]);
    }
  };

  return (
    <div className="list-search">
      <input
        ref={inputRef}
        type="text"
        value={query}
        onChange={e => {
          setQuery(e.target.value);
          setSelectedKey(null);
        }}
        onKeyDown={handleKeyDown}
        placeholder={placeholder || 'Search...'}
        aria-label={placeholder || 'Search'}
        autoComplete="off"
        autoCorrect="off"
        spellCheck={false}
      />
      <div className="list-search-results">
        {filtered.map((item, i) => (
          <button
            type="button"
            key={getKey(item)}
            ref={i === selectedIndex ? selectedRef : undefined}
            className={`list-search-item ${i === selectedIndex ? 'selected' : ''}`}
            onClick={() => onSelect(item)}
          >
            {getLabel(item)}
          </button>
        ))}
        {filtered.length === 0 && <div className="empty">{emptyMessage || 'No matches'}</div>}
      </div>
    </div>
  );
}

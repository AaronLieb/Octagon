import React, { useState, useEffect, useRef } from 'react';
import { rankSearch } from '../../utils/rankSearch';

interface ListSearchProps<T> {
  items: T[];
  getLabel: (item: T) => string;
  onSelect: (item: T) => void;
  filterFn?: (query: string, items: T[], getLabel: (item: T) => string) => T[];
  placeholder?: string;
}

export function ListSearch<T>({ items, getLabel, onSelect, filterFn, placeholder }: ListSearchProps<T>) {
  const [query, setQuery] = useState('');
  const [selectedIndex, setSelectedIndex] = useState(0);
  const inputRef = useRef<HTMLInputElement>(null);

  const filtered = (filterFn || rankSearch)(query, items, getLabel);

  useEffect(() => {
    setSelectedIndex(0);
  }, [query]);

  useEffect(() => {
    inputRef.current?.focus();
  }, []);

  const handleKeyDown = (e: React.KeyboardEvent) => {
    if (e.key === 'ArrowDown') {
      e.preventDefault();
      e.stopPropagation();
      setSelectedIndex(i => Math.min(i + 1, filtered.length - 1));
    } else if (e.key === 'ArrowUp') {
      e.preventDefault();
      e.stopPropagation();
      setSelectedIndex(i => Math.max(i - 1, 0));
    } else if (e.key === 'Enter' && filtered.length > 0) {
      e.preventDefault();
      e.stopPropagation();
      onSelect(filtered[selectedIndex]);
    } else if (e.key === 'Escape') {
      e.preventDefault();
      e.stopPropagation();
    }
  };

  return (
    <div className="list-search">
      <input
        ref={inputRef}
        type="text"
        value={query}
        onChange={e => setQuery(e.target.value)}
        onKeyDown={handleKeyDown}
        placeholder={placeholder || 'Search...'}
      />
      <div className="list-search-results">
        {filtered.map((item, i) => (
          <div
            key={i}
            className={`list-search-item ${i === selectedIndex ? 'selected' : ''}`}
            onClick={() => onSelect(item)}
          >
            {getLabel(item)}
          </div>
        ))}
      </div>
    </div>
  );
}

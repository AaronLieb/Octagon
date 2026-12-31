import React, { forwardRef, useEffect, useImperativeHandle, useRef } from 'react';
import './NavSearch.css';

const isMac = () => /Mac|iPhone|iPad/.test(navigator.platform || navigator.userAgent);

type InputProps = Omit<React.InputHTMLAttributes<HTMLInputElement>, 'type'>;

/**
 * The navbar's search box: ⌘O (Ctrl+O off a Mac) focuses it from anywhere on
 * the page, in place of the browser's Open File, which a TO never needs here.
 */
export const NavSearch = forwardRef<HTMLInputElement, InputProps>((props, ref) => {
  const input = useRef<HTMLInputElement>(null);
  useImperativeHandle(ref, () => input.current!);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key.toLowerCase() !== 'o' || !(e.metaKey || e.ctrlKey) || e.altKey || e.shiftKey) return;
      e.preventDefault();
      input.current?.focus();
      input.current?.select();
    };
    document.addEventListener('keydown', onKey);
    return () => document.removeEventListener('keydown', onKey);
  }, []);

  return (
    <label className="nav-search-box">
      <svg width="15" height="15" viewBox="0 0 16 16" aria-hidden="true">
        <circle cx="7" cy="7" r="5" fill="none" stroke="currentColor" strokeWidth="1.6" />
        <path d="M11 11l3.5 3.5" stroke="currentColor" strokeWidth="1.6" />
      </svg>
      <input ref={input} type="search" autoComplete="off" autoCorrect="off" spellCheck={false} {...props} />
      <kbd aria-hidden="true">{isMac() ? '⌘O' : 'Ctrl O'}</kbd>
    </label>
  );
});
NavSearch.displayName = 'NavSearch';

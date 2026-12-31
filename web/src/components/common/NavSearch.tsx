import React, { forwardRef, useImperativeHandle, useRef } from 'react';
import './NavSearch.css';

type InputProps = Omit<React.InputHTMLAttributes<HTMLInputElement>, 'type'>;

/** The navbar's search box, which F focuses: see NavBar. */
export const NavSearch = forwardRef<HTMLInputElement, InputProps>((props, ref) => {
  const input = useRef<HTMLInputElement>(null);
  useImperativeHandle(ref, () => input.current!);

  return (
    <label className="nav-search-box">
      <svg width="15" height="15" viewBox="0 0 16 16" aria-hidden="true">
        <circle cx="7" cy="7" r="5" fill="none" stroke="currentColor" strokeWidth="1.6" />
        <path d="M11 11l3.5 3.5" stroke="currentColor" strokeWidth="1.6" />
      </svg>
      <input ref={input} type="search" autoComplete="off" autoCorrect="off" spellCheck={false} {...props} />
      <kbd aria-hidden="true">F</kbd>
    </label>
  );
});
NavSearch.displayName = 'NavSearch';

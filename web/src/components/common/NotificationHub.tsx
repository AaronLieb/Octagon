import React, { useEffect, useRef, useState } from 'react';
import { clearNotices, dismiss, isFromHere, markRead, Notice, useNotices } from '../../utils/notifications';
import './NotificationHub.css';

/** How long a pop-up shows, unless hovered or clicked: errors and warnings longer. */
export const TOAST_MS = { ok: 5_000, info: 5_000, warn: 9_000, error: 9_000 };

const time = (at: string) => new Date(at).toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' });
const toneLabel = { ok: 'Done', info: 'Note', warn: 'Warning', error: 'Problem' };

/** One pop-up: it goes by itself unless hovered, or clicked, which keeps it until closed. */
function Toast({ notice, onClose }: { notice: Notice; onClose: () => void }) {
  const [hovered, setHovered] = useState(false);
  const [pinned, setPinned] = useState(false);
  useEffect(() => {
    if (hovered || pinned) return;
    const timer = window.setTimeout(onClose, TOAST_MS[notice.tone]);
    return () => window.clearTimeout(timer);
  }, [hovered, pinned, notice.tone, onClose]);
  return (
    <div
      className={`toast ${pinned ? 'pinned' : ''}`}
      data-tone={notice.tone}
      role={notice.tone === 'error' ? 'alert' : 'status'}
      onMouseEnter={() => setHovered(true)}
      onMouseLeave={() => setHovered(false)}
      onClick={() => setPinned(true)}
    >
      <span className="toast-dot" aria-hidden="true" />
      <span className="toast-text">{notice.text}</span>
      <button
        type="button"
        className="toast-close"
        aria-label="Close"
        onClick={e => {
          e.stopPropagation();
          onClose();
        }}
      >
        ×
      </button>
    </div>
  );
}

/**
 * Notices in the bottom right: each pops up in the tab that raised it, and the
 * bell opens every one kept, from every tab of the site in this browser.
 */
export function NotificationHub() {
  const { all, readAt } = useNotices();
  const [open, setOpen] = useState(false);
  // Pop-ups showing, by notice: each raised here shows once.
  const [toasts, setToasts] = useState<string[]>([]);
  const shown = useRef(new globalThis.Set<string>());
  const hub = useRef<HTMLDivElement>(null);

  useEffect(() => {
    const fresh = all.filter(n => isFromHere(n.id) && !shown.current.has(n.id)).map(n => n.id);
    if (!fresh.length) return;
    fresh.forEach(id => shown.current.add(id));
    setToasts(t => [...fresh.reverse(), ...t].slice(0, 5));
  }, [all]);

  useEffect(() => {
    if (!open) return;
    markRead();
    const onKey = (e: KeyboardEvent) => e.key === 'Escape' && setOpen(false);
    const onClick = (e: MouseEvent) => {
      if (hub.current && !hub.current.contains(e.target as Node)) setOpen(false);
    };
    document.addEventListener('keydown', onKey);
    document.addEventListener('mousedown', onClick);
    return () => {
      document.removeEventListener('keydown', onKey);
      document.removeEventListener('mousedown', onClick);
    };
  }, [open, all.length]);

  const closeToast = React.useCallback((id: string) => setToasts(t => t.filter(x => x !== id)), []);
  const unread = all.filter(n => n.at > readAt).length;
  const popups = open ? [] : toasts.map(id => all.find(n => n.id === id)).filter((n): n is Notice => !!n);

  return (
    <div className="notification-hub" ref={hub}>
      {popups.length > 0 && (
        <div className="toasts">
          {popups.map(n => <Toast key={n.id} notice={n} onClose={() => closeToast(n.id)} />)}
        </div>
      )}
      {open && (
        <section className="hub-panel" aria-label="Notifications">
          <header>
            <h2>Notifications</h2>
            {all.length > 0 && <button type="button" className="link-button" onClick={clearNotices}>Clear all</button>}
          </header>
          {all.length === 0 ? (
            <p className="hub-empty">Nothing yet. What the site tells you shows up here, from every tab open in this browser.</p>
          ) : (
            <ul>
              {all.map(n => (
                <li key={n.id} data-tone={n.tone}>
                  <span className="toast-dot" aria-label={toneLabel[n.tone]} />
                  <span className="hub-text">{n.text}</span>
                  <time dateTime={n.at}>{time(n.at)}</time>
                  <button type="button" className="toast-close" aria-label="Remove" onClick={() => dismiss(n.id)}>×</button>
                </li>
              ))}
            </ul>
          )}
        </section>
      )}
      <button
        type="button"
        className={`hub-bell ${unread ? 'unread' : ''}`}
        aria-label={unread ? `Notifications, ${unread} new` : 'Notifications'}
        aria-expanded={open}
        onClick={() => setOpen(o => !o)}
      >
        <svg viewBox="0 0 24 24" width="18" height="18" aria-hidden="true">
          <path fill="currentColor" d="M12 22a2.5 2.5 0 0 0 2.45-2h-4.9A2.5 2.5 0 0 0 12 22Zm7-6V11a7 7 0 0 0-5.5-6.84V3.5a1.5 1.5 0 0 0-3 0v.66A7 7 0 0 0 5 11v5l-2 2v1h18v-1l-2-2Z" />
        </svg>
        {unread > 0 && <span className="hub-count">{unread > 99 ? '99+' : unread}</span>}
      </button>
    </div>
  );
}

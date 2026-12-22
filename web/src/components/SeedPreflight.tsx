import React, { useEffect, useId, useState } from 'react';
import { api, errorMessage } from '../utils/api';
import { biasMeaning, biasText } from '../utils/bias';
import './SeedPreflight.css';

interface Player {
  id: string;
  name: string;
}

/** What GET /api/seed/preflight says about an event, before it is seeded. */
export interface Preflight {
  entered: number;
  checkedIn: number;
  pools: number;
  unrated: Player[];
  absent: Player[];
  conflicts: { id: string; players: Player[]; priority: number; reason: string; request: boolean; round?: string }[];
  biases: { id: string; name: string; spr: number; reason: string }[];
  skipped: number;
}

/** Longer lists of players not checked in start folded away. */
export const COLLAPSE_OVER = 5;

const plural = (n: number, one: string, many = `${one}s`) => `${n} ${n === 1 ? one : many}`;

/** The bracket's size and byes, or each pool's size: start.gg snakes seeds through pools. */
export function bracketShape(entered: number, pools: number): { value: string; sub: string } {
  if (pools > 1) {
    const sizes = Array.from({ length: pools }, (_, i) => Math.floor(entered / pools) + (i < entered % pools ? 1 : 0));
    const same = sizes.every(s => s === sizes[0]);
    return { value: `${pools} pools`, sub: same ? `of ${sizes[0]}` : `of ${sizes.join(', ')}` };
  }
  if (entered < 2) return { value: String(entered), sub: 'not enough to seed' };
  const size = 2 ** Math.ceil(Math.log2(entered));
  const byes = size - entered;
  return { value: String(size), sub: byes ? `${plural(byes, 'bye')} in round 1` : 'no byes' };
}

interface Props {
  tournament: string;
  redemption: boolean;
  /** Changes when the check should be read again, like after generating seeds. */
  refresh: number;
}

/**
 * What to look at before seeding an event: who is entered and checked in, who
 * has no rating, and the saved conflicts and biases that apply tonight. It stays
 * above the seeds once they are generated.
 */
export function SeedPreflight({ tournament, redemption, refresh }: Props) {
  const [data, setData] = useState<Preflight>();
  const [error, setError] = useState('');

  useEffect(() => {
    let current = true;
    setError('');
    api<Preflight>(`/api/seed/preflight?tournament=${encodeURIComponent(tournament)}${redemption ? '&redemption=true' : ''}`)
      .then(d => current && setData(d))
      .catch(err => current && setError(errorMessage(err)));
    return () => {
      current = false;
    };
  }, [tournament, redemption, refresh]);

  // Forget the last event's at once, rather than show it under this one.
  useEffect(() => setData(undefined), [tournament, redemption]);

  if (error) return <p className="preflight-error" role="status">Couldn't check the event before seeding: {error}</p>;
  if (!data || typeof data.entered !== 'number') {
    return <p className="preflight-loading" aria-live="polite">Checking who's entered…</p>;
  }

  const unrated = data.unrated ?? [];
  const absent = data.absent ?? [];
  const conflicts = data.conflicts ?? [];
  const biases = data.biases ?? [];
  const shape = bracketShape(data.entered, data.pools);
  const notIn = data.entered - data.checkedIn;

  return (
    <section className="preflight" aria-label="Before you seed">
      <dl className="preflight-figures">
        <div>
          <dt>Entered</dt>
          <dd className="num">{data.entered}</dd>
        </div>
        <div>
          <dt>Checked in</dt>
          <dd className={`num${notIn > 0 ? ' warn' : data.entered > 0 ? ' ok' : ''}`}>{data.checkedIn}</dd>
          <dd className="sub">{notIn > 0 ? `${notIn} not yet` : data.entered > 0 ? 'everyone' : ''}</dd>
        </div>
        <div>
          <dt>{data.pools > 1 ? 'Pools' : 'Bracket'}</dt>
          <dd className="num">{shape.value}</dd>
          <dd className="sub">{shape.sub}</dd>
        </div>
      </dl>

      <div className="preflight-cards">
        <div className="preflight-column">
          <Card title="No rating" count={unrated.length} warn={unrated.length > 0} names
            why="Seeded as if rated 0, so last." empty="Everyone has a rating.">
            {unrated.map(p => <li key={p.id}><span className="player">{p.name}</span></li>)}
          </Card>
          <Card title="Not checked in" count={absent.length} warn={absent.length > 0} collapseOver={COLLAPSE_OVER} names
            why="Seeding still counts everyone entered. If they don't show, seed again." empty="Everyone entered is checked in."
            footer={<a href="/attendees">Check in on Attendees →</a>}>
            {absent.map(p => <li key={p.id}><span className="player">{p.name}</span></li>)}
          </Card>
        </div>
        <div className="preflight-column">
          <Card title="Conflicts and set requests" count={conflicts.length}
            why={`Saved on the Conflicts page, with their players entered tonight.${data.skipped ? ` ${plural(data.skipped, 'other doesn’t', 'others don’t')} apply.` : ''}`}
            empty="None apply tonight.">
            {conflicts.map(c => (
              <li key={c.id}>
                <span className={`kind ${c.request ? 'request' : 'conflict'}`}>{c.request ? 'Must play' : 'Keep apart'}</span>
                <span className="pair">
                  {c.players.map((p, i) => (
                    <React.Fragment key={p.id}>
                      {i > 0 && <span className="and">and</span>}
                      <span className="player">{p.name}</span>
                    </React.Fragment>
                  ))}
                  {c.round && <span className="sub">in {c.round}</span>}
                </span>
                {c.reason && <span className="sub reason">{c.reason}</span>}
              </li>
            ))}
          </Card>
          <Card title="Rating biases" count={biases.length} empty="No one entered tonight has a bias.">
            {biases.map(b => (
              <li key={b.id}>
                <span className="player">{b.name}</span>
                {b.reason && <span className="sub">{b.reason}</span>}
                <span className={`bias num ${b.spr > 0 ? 'up' : 'down'}`} title={biasMeaning(b.spr)}>{biasText(b.spr)}</span>
              </li>
            ))}
          </Card>
        </div>
      </div>
    </section>
  );
}

function Card({ title, count, warn, why, empty, footer, collapseOver, names, children }: {
  title: string;
  count: number;
  warn?: boolean;
  why?: string;
  empty: string;
  footer?: React.ReactNode;
  /** Folds the list away, to start with, when it is longer than this. */
  collapseOver?: number;
  /** Only names: side by side, not a row each. */
  names?: boolean;
  children: React.ReactNode;
}) {
  const collapsible = collapseOver !== undefined;
  const [open, setOpen] = useState(!collapsible || count <= collapseOver);
  const listId = useId();
  return (
    <section className={`preflight-card${warn ? ' warn' : ''}`} aria-label={title}>
      <h2>
        {collapsible && count > 0 ? (
          <button type="button" className="fold" aria-expanded={open} aria-controls={listId} onClick={() => setOpen(o => !o)}>
            <svg width="12" height="12" viewBox="0 0 12 12" aria-hidden="true">
              <path d="M4 2.5L7.5 6L4 9.5" fill="none" stroke="currentColor" strokeWidth="1.6" />
            </svg>
            {title}
          </button>
        ) : (
          title
        )}
        <span className="count">{count}</span>
      </h2>
      {why && count > 0 && <p className="why">{why}</p>}
      {count === 0 ? <p className="empty">{empty}</p> : open && <ul id={listId} className={names ? 'names' : undefined}>{children}</ul>}
      {footer && count > 0 && <p className="footer">{footer}</p>}
    </section>
  );
}

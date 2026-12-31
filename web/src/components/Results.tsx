import React, { useState } from 'react';
import { useTournament } from '../utils/tournament';
import { usePolling } from '../utils/usePolling';
import { ErrorMessage, LoadingSpinner } from './common/LoadingError';
import { ResultStanding, ResultsResponse } from '../types';
import { Freshness } from './common/Freshness';
import { ordinal } from '../utils/ordinal';
import { Top8Graphic } from './top8/Top8Graphic';
import './Results.css';

const REFRESH_MS = 15_000;

const EVENTS = [
  { redemption: false, name: 'Ultimate Singles' },
  { redemption: true, name: 'Redemption Bracket' },
];

export { ordinal };

const signed = (n: number) => (n > 0 ? `+${n}` : n < 0 ? `−${-n}` : '0');

/** SPR as shown: final ones as they are, and for players still in only once they've beaten their seed. */
export function sprText(s: ResultStanding) {
  if (!s.placement || !s.seed) return '';
  if (s.sprFinal) return signed(s.spr);
  return s.spr > 0 ? `≥ ${signed(s.spr)}` : '';
}

const STATUS_TAGS: Partial<Record<ResultStanding['status'], string>> = {
  winners: 'Winners side',
  losers: 'Losers side',
};

function Losses({ standing }: { standing: ResultStanding }) {
  return (
    <>
      {standing.lostTo.map((l, i) => (
        <span key={i} className={`loss ${l.dq ? 'dq' : ''}`} title={l.round}>
          {l.opponent}{l.dq && <span className="loss-dq"> (DQ)</span>}
        </span>
      ))}
    </>
  );
}

const Results: React.FC = () => {
  const [tournament] = useTournament();
  const [redemption, setRedemption] = useState(false);
  const query = new URLSearchParams({ tournament, redemption: String(redemption) });
  const { value, error, refreshing, updatedAt } = usePolling<ResultsResponse>(`/api/results?${query}`, `${tournament} ${redemption}`, REFRESH_MS);

  const [graphic, setGraphic] = useState(false);
  // Singles' end is remembered while redemption is shown: the graphic is of singles.
  const [finished, setFinished] = useState({ tournament, singles: false });
  const singlesFinished = redemption ? finished.tournament === tournament && finished.singles : !!value?.finished;
  if (!redemption && value && (finished.tournament !== tournament || finished.singles !== value.finished)) {
    setFinished({ tournament, singles: value.finished });
  }

  const standings = value?.standings ?? [];
  const stillIn = standings.filter(s => s.status === 'winners' || s.status === 'losers').length;

  return (
    <div className="page-container results">
      <div className="results-header">
        <h1>Results</h1>
        {refreshing && value && <span className="refreshing" aria-label="Refreshing" />}
        <Freshness updatedAt={updatedAt} error={error} />
        <button
          type="button"
          className="btn btn-secondary top8-open"
          disabled={!singlesFinished}
          title={singlesFinished ? undefined : 'Ready once every set of Ultimate Singles is reported'}
          onClick={() => setGraphic(true)}
        >
          Top 8 graphic
        </button>
        <div className="event-switch" role="group" aria-label="Event">
          {EVENTS.map(e => (
            <button
              key={e.name}
              type="button"
              className={`btn btn-secondary ${redemption === e.redemption ? 'chosen' : ''}`}
              aria-pressed={redemption === e.redemption}
              onClick={() => setRedemption(e.redemption)}
            >
              {e.name}
            </button>
          ))}
        </div>
      </div>

      {graphic && <Top8Graphic tournament={tournament} onClose={() => setGraphic(false)} />}

      {error && <ErrorMessage message={value ? `${error}. These results may be out of date.` : error} />}
      {!value && !error && <LoadingSpinner />}

      {value && (
        <>
          <p className="results-summary" aria-label="Summary">
            {!value.started ? (
              <span>The bracket hasn't started yet{standings.length ? `: ${standings.length} seeded` : ''}.</span>
            ) : value.finished ? (
              <span>Finished, {standings.length} players.</span>
            ) : (
              <>
                <span>{stillIn} of {standings.length} still in</span>
                <span className="hint">Players still in show the worst they can finish.</span>
              </>
            )}
          </p>

          {standings.length > 0 && (
            <table className="table results-table">
              <thead>
                <tr>
                  <th className="col-num">Place</th>
                  <th>Player</th>
                  <th className="col-num">Seed</th>
                  <th className="col-num" title="Seed performance rating: how many places better than their seed, counting tied places as one">SPR</th>
                  <th className="col-num" title="Sets won and lost, not counting DQs">Record</th>
                  <th className="lost-to">Lost to</th>
                </tr>
              </thead>
              <tbody>
                {standings.map(s => {
                  const live = s.status === 'winners' || s.status === 'losers';
                  const spr = sprText(s);
                  return (
                    <tr key={s.id} className={`status-${s.status}`}>
                      <td className="col-num place" title={live && s.placement ? `Can't finish below ${ordinal(s.placement)}` : undefined}>
                        {s.placement ? ordinal(s.placement) : '—'}
                      </td>
                      <td><div className="player-cell">
                        <span className="name">{s.name}</span>
                        {STATUS_TAGS[s.status] && <span className={`tag ${s.status}`}>{STATUS_TAGS[s.status]}</span>}
                        {s.lostTo.length > 0 && <span className="lost-inline" aria-hidden="true"><Losses standing={s} /></span>}
                      </div></td>
                      <td className="col-num seed">{s.seed ?? ''}</td>
                      <td className={`col-num spr ${s.spr > 0 && spr ? 'up' : ''} ${s.spr < 0 && spr ? 'down' : ''}`}>{spr || (value.started ? '—' : '')}</td>
                      <td className="col-num">{value.started ? `${s.wins}–${s.losses}` : ''}</td>
                      <td className="lost-to"><Losses standing={s} /></td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          )}
        </>
      )}
    </div>
  );
};

export default Results;

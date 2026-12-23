import React from 'react';
import { Attendee, ResultStanding } from '../types';
import { dollars, payout } from '../utils/payout';

const ORDINALS = ['1st', '2nd', '3rd', '4th'];

interface LineProps {
  label: string;
  detail?: string;
  /** Who gets it, once that's decided. */
  who?: string;
  amount: string;
  total?: boolean;
}

const Line = ({ label, detail, who, amount, total }: LineProps) => (
  <div className={`breakdown-line ${total ? 'total' : ''}`}>
    <dt>{label}{who && <span className="winner"> {who}</span>}{detail && <span className="detail"> {detail}</span>}</dt>
    <dd>{amount}</dd>
  </div>
);

/**
 * The player who finished in a place, once it's decided: they're out, or
 * they won. Until then a placement is only the worst they can finish.
 */
function placed(standings: ResultStanding[] | undefined, place: number) {
  return standings?.find(s => s.placement === place && (s.status === 'out' || s.status === 'champion'))?.name;
}

/** Where the money goes, for the whole tournament, and who wins the prizes. */
export function PaymentBreakdown({ attendees, standings }: { attendees: Attendee[]; standings?: ResultStanding[] }) {
  const p = payout(attendees);
  return (
    <aside className="breakdown" aria-label="Payment breakdown">
      <h2>Money</h2>
      <p className="breakdown-collected">{dollars(p.collected)}</p>
      <p className="detail">
        collected · {p.checkedIn} of {attendees.length} checked in
      </p>
      <dl>
        <Line label="Prize pot" detail={`${p.entrants} in Ultimate Singles × $5`} amount={dollars(p.pot)} total />
        {p.places.map(({ percent, amount }, i) => (
          <Line key={i} label={ORDINALS[i]} who={placed(standings, i + 1)} detail={`${percent}%`} amount={dollars(amount)} />
        ))}
      </dl>
      <dl>
        <Line label="Collected" amount={dollars(p.collected)} />
        <Line label="Prize pot" amount={dollars(-p.pot)} />
        <Line label="Venue" detail={`${p.fifteens} × $5`} amount={dollars(-p.venue)} />
        <Line label="TOs take home" amount={dollars(p.tos)} total />
        {p.unpaid > 0 && (
          <Line label={`Once the ${p.unpaid} unpaid pay`} amount={dollars(p.tosOncePaid)} />
        )}
      </dl>
    </aside>
  );
}

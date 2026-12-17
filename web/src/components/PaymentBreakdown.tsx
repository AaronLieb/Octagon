import React from 'react';
import { Attendee } from '../types';
import { dollars, payout } from '../utils/payout';

const ORDINALS = ['1st', '2nd', '3rd', '4th'];

interface LineProps {
  label: string;
  detail?: string;
  amount: string;
  total?: boolean;
}

const Line = ({ label, detail, amount, total }: LineProps) => (
  <div className={`breakdown-line ${total ? 'total' : ''}`}>
    <dt>{label}{detail && <span className="detail"> {detail}</span>}</dt>
    <dd>{amount}</dd>
  </div>
);

/** Where the money goes, for the whole tournament. */
export function PaymentBreakdown({ attendees }: { attendees: Attendee[] }) {
  const p = payout(attendees);
  return (
    <section className="breakdown" aria-label="Payment breakdown">
      <h2>Payment Breakdown</h2>
      <p className="detail">
        {p.checkedIn} of {attendees.length} checked in: {p.tens} paid $10, {p.fifteens} paid $15, {p.free} free, {p.unpaid} unpaid
      </p>
      <div className="breakdown-columns">
        <dl>
          <Line label="Prize pot" detail={`${p.entrants} in Ultimate Singles × $5`} amount={dollars(p.pot)} total />
          {p.places.map(({ percent, amount }, i) => (
            <Line key={i} label={ORDINALS[i]} detail={`${percent}%`} amount={dollars(amount)} />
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
      </div>
    </section>
  );
}

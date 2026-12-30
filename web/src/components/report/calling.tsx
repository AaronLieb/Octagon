import React, { createContext, useContext } from 'react';

export interface Calling {
  ids: ReadonlySet<number>;
  /** start.gg is limiting requests, so calls wait their turn on the server. */
  busy: boolean;
}

export const CallingContext = createContext<Calling>({ ids: new Set(), busy: false });

export function useCalling(id: number) {
  const { ids, busy } = useContext(CallingContext);
  return { calling: ids.has(id), busy };
}

/** A Call button's text: a spinner while it's on its way, "Queued" while start.gg holds it. */
export function CallLabel({ calling, busy }: { calling: boolean; busy: boolean }) {
  if (!calling) return <>Call</>;
  return (
    <>
      <span className="spinner call-spinner" aria-hidden="true" />
      {busy ? 'Queued' : 'Calling…'}
    </>
  );
}

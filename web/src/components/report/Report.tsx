import React, { useState, useEffect } from 'react';
import { useSearchParams } from 'react-router-dom';
import { loadCharacters } from '../../utils/characters';
import { useTournament } from '../../utils/tournament';
import { SetList } from './SetList';
import { SetReporter } from './SetReporter';
import { useSets } from './useSets';
import { Bracket, reportable } from './bracket/Bracket';
import { COMPLETED, READY_STATES, Set, StartableEvent } from '../../types';
import { errorMessage } from '../../utils/api';
import { CallingContext } from './calling';
import { notify } from '../../utils/notifications';

export function Report() {
  const [searchParams, setSearchParams] = useSearchParams();
  const [tournament] = useTournament();
  const [includeCompleted, setIncludeCompleted] = useState(false);
  const { sets, markReported, markChanged, startSet, startBracket, streams, brackets, calling, busy, ...status } = useSets(tournament, includeCompleted);
  // The set being reported is kept as it was when opened, so that a refresh can't
  // change or close it halfway through.
  const [opened, setOpened] = useState<{ set: Set; tournament: string } | null>(null);

  const setId = searchParams.get('set');
  // A completed set opened from the bracket isn't in the lists.
  const fromBracket = () => {
    for (const b of brackets) {
      const set = b.sets.find(s => String(s.setId) === setId);
      if (set) return reportable(b, set);
    }
    return undefined;
  };
  const latest = sets?.find(s => String(s.id) === setId) ?? (sets && setId ? fromBracket() : undefined);
  const pinned = opened && String(opened.set.id) === setId && opened.tournament === tournament ? opened.set : null;
  const selected = pinned ?? latest;

  useEffect(() => {
    // Opened from the URL, e.g. after reloading the page.
    if (latest && !pinned) setOpened({ set: latest, tournament });
  }, [latest, pinned, tournament]);

  useEffect(() => {
    // Have the list ready for when a character is picked, which retries if this fails.
    loadCharacters().catch(() => {});
  }, []);

  const openSet = (set: Set) => {
    setOpened({ set, tournament });
    setSearchParams({ set: String(set.id) });
  };

  const call = async (set: Set) => {
    try {
      await startSet(set);
    } catch (err) {
      notify('error', `${set.player1.name} vs ${set.player2.name} not called: ${errorMessage(err)}`);
    }
  };

  const start = async (event: StartableEvent) => {
    try {
      await startBracket(event);
      notify('ok', `Started ${event.title}. Its sets show up once start.gg has made them, usually within a minute.`);
    } catch (err) {
      notify('error', `${event.title} not started: ${errorMessage(err)}`);
    }
  };

  const close = () => {
    setOpened(null);
    setSearchParams({}, { replace: true });
  };

  if (selected) {
    const gone = sets !== null && (!latest || (latest.state === COMPLETED && selected.state !== COMPLETED));
    // The set as start.gg has it now, not as it was when opened: once called, it isn't offered again.
    const now = latest ?? selected;
    return (
      <CallingContext.Provider value={{ ids: calling, busy }}>
      <SetReporter
        key={selected.id}
        set={selected}
        streams={streams}
        noLongerOpen={gone}
        onCall={!gone && READY_STATES.includes(now.state) ? () => startSet(now) : undefined}
        onBack={close}
        onReported={() => {
          markReported(selected.id);
          close();
        }}
        onChanged={() => {
          markChanged(selected.id);
          close();
        }}
      />
      </CallingContext.Provider>
    );
  }

  const missing = setId && sets ? 'That set is no longer open. If it was already reported, turn on Show completed to find it.' : '';
  const dismissNotice = () => {
    if (missing) setSearchParams({}, { replace: true });
  };
  return (
    <CallingContext.Provider value={{ ids: calling, busy }}>
      <SetList
        {...status}
        busy={busy}
        sets={sets}
        notice={missing}
        onDismissNotice={dismissNotice}
        includeCompleted={includeCompleted}
        onIncludeCompletedChange={setIncludeCompleted}
        onSelectSet={openSet}
        onStartSet={call}
        onStartBracket={start}
      />
      {sets && <Bracket brackets={brackets} sets={sets} onSelectSet={openSet} onStartSet={call} />}
    </CallingContext.Provider>
  );
}

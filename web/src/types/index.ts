// Set states used by start.gg.
export const COMPLETED = 3;
export const IN_PROGRESS = 2;
export const READY_STATES = [1, 4, 7]; // not started, ready, queued
export const STARTED_STATES = [IN_PROGRESS, 6]; // in progress, called

export interface Set {
  id: number;
  player1: Player;
  player2: Player;
  round: string;
  state: number;
  entrant1: number;
  entrant2: number;
  p1Char?: string;
  p2Char?: string;
  isRedemption: boolean;
  startedAt?: string; // RFC 3339, once the set is started
  waiting?: string[]; // players in a later set, waiting on this one
  stream?: Stream; // the stream the set is on
}

/** One of the tournament's streams on start.gg. */
export interface Stream {
  id: number;
  name: string;
}

export interface Player {
  name: string;
  id: number;
}

export interface GameResult {
  winner: 1 | 2;
  p1Char: string;
  p2Char: string;
}

export interface Character {
  id: number;
  name: string;
  aliases?: string[];
}

/** How a checked-in player paid. Empty means not checked in. */
export type Payment = '' | '10' | '15' | 'free' | 'unpaid';

export interface Attendee {
  id: string;
  gamerTag: string;
  firstName: string;
  lastName: string;
  playerId: string;
  events: { name: string; slug: string }[];
  payment: Payment;
  notes: string;
}

export interface SeedResult {
  name: string;
  rating: number;
  seed: number;
  id: string;
}

export interface Conflict {
  id: string;
  player1: string;
  player2: string;
  reason: string;
  priority: number;
  expiration: string | null;
  round: string | null;
}

export interface ConflictsResponse {
  conflicts: Conflict[];
}

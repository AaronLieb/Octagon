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
  /** Their seed by rating alone, before conflicts moved them. */
  ratingSeed?: number;
  /** Their rating couldn't be fetched, so it is 0. */
  unrated?: boolean;
  /** A TO's multiplier on their rating, already in `rating`. */
  bias?: { ratio: number; reason: string; expiration?: string };
}

/** A conflict, or set request, that a seeding goes against. */
export interface UnresolvedConflict {
  players: { id: string; name: string }[];
  /** 1 to 3 for a conflict, -1 to -3 for a set request. */
  priority: number;
  reason: string;
  request: boolean;
  /** The only round it applies to, like "LR1". */
  round?: string;
  /** The rounds its players meet in, earliest first. */
  meets: string[];
}

export interface Conflict {
  id: string;
  players: { id: string; name: string }[];
  reason: string;
  /** 1 to 3 keeps the players apart; -1 to -3 makes two of them play. */
  priority: number;
  /** RFC 3339, or empty for never. */
  expiration: string;
  /** RFC 3339, or empty for conflicts saved before it was recorded. */
  created: string;
  round: string | null;
}

/** A TO's multiplier on a player's rating when seeding. */
export interface Bias {
  playerId: string;
  name: string;
  ratio: number;
  reason: string;
  expiration?: string;
}

export interface ConflictsResponse {
  conflicts: Conflict[];
}

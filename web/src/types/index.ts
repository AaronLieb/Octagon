// Set states used by start.gg.
export const COMPLETED = 3;
export const READY_STATES = [1, 4]; // not started, ready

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

export interface Attendee {
  id: string;
  gamerTag: string;
  firstName: string;
  lastName: string;
  playerId: string;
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

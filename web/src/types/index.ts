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
  /** The event the set is in, like "redemption-bracket". */
  event?: string;
  /** The side bracket the set is in, like "Spacies Side Bracket": none in singles and redemption. */
  sideBracket?: string;
  pool?: string; // like "Pool 1" or "Top 16", when the bracket has more than one
  startedAt?: string; // RFC 3339, once the set is started
  waiting?: string[]; // players in a later set, waiting on this one
  stream?: Stream; // the stream the set is on
}

/** One of the tournament's streams on start.gg. */
export interface Stream {
  id: number;
  name: string;
  /** The stream is the Twitch channel called name. */
  twitch?: boolean;
}

/** What a stream watcher (`octagon stream watch`) sees. */
export interface WatcherStatus {
  streamId: number;
  /** The set it is reporting, 0 for none. */
  setId: number;
  /** Entrant 1 plays on the right of the screen. */
  swapped: boolean;
  playing: boolean;
  /** Stocks in the game being played: the left of the screen, then the right. */
  stocks: [number, number];
  /** The characters in it, by start.gg name, "" if unknown: the left, then the right. */
  characters?: [string, string];
  /** Winners of the games so far: 1 or 2, for entrant 1 or 2. */
  games: number[] | null;
  /** Each side's percent in the game being played, -1 if not shown: the left, then the right. */
  percents?: [number, number];
  /** When the game being played started, RFC 3339. */
  started?: string;
  /** How long each game took in seconds, 0 for games it didn't see. */
  lengths?: number[] | null;
  /** Why it has stopped reporting the set, for a TO to finish. */
  problem?: string;
  /** The game whose end it couldn't make out, waiting on a TO: reported, or replayed. */
  unsure?: number;
  /** A save start.gg keeps refusing, which it is retrying. */
  retrying?: { since: string; tries: number; error: string };
  /** The last set's saved clips, in the order they happened: they stay until it takes on the next set. */
  clips?: Clip[] | null;
  /** The set they are of. */
  clipsOf?: number;
  /** Replays are playing on stream. */
  replaying?: boolean;
  /** The characters don't say who is on which side, and no TO has: one should check. */
  checkSides?: boolean;
}

/** A moment of the set on stream the watcher saved, to replay. */
export interface Clip {
  id: number;
  /** The game it's from, counted from 1. */
  game: number;
  /** As it shows on stream, like "GAME 2 · CLUNE TAKES A STOCK". */
  caption: string;
  /** How long it plays. */
  seconds: number;
  /** When its moment began, RFC 3339. */
  at: string;
  /** A stock taken, the game's last, or a combo. Missing from watchers before the timeline. */
  kind?: 'stock' | 'game' | 'combo';
  /** Who did it: 1 or 2, for entrant 1 or 2. */
  entrant?: 1 | 2;
  /** The damage of the string that led to it, -1 if unknown: 0 for a stock taken by one hit. */
  dealt?: number;
  /** The percent a stock was taken at, -1 if unknown or a combo. */
  koPercent?: number;
  /** Whether koPercent, and so dealt, were estimated: the watcher wasn't sure of any read of it. */
  koEstimated?: boolean;
  /** How long the string took, first hit to last. */
  stringMs?: number;
  /** How many seconds into its game it happened. */
  inGame?: number;
}

/** GET /api/stream: what's on a stream, and what could be. */
export interface StreamPage {
  streams: Stream[];
  /** The stream shown, 0 if the tournament has none. */
  streamId: number;
  /** The set being played on the stream, or the next to be. */
  current: Set | null;
  /** The games saved on current so far. */
  games: GameResult[];
  /** The current set's entrant 1 plays on the right of the screen. */
  swapped: boolean;
  /** The sets on the stream after the current one, in order. */
  queue: Set[];
  /** The other sets not finished, to put on the stream. */
  sets: Set[];
  watcher: WatcherStatus | null;
  /** The set that just finished on the stream, shown until a minute after, before current. */
  ended?: { set: Set; games: GameResult[]; swapped: boolean; until: string };
  warning?: string;
}

export interface Player {
  name: string;
  id: number;
}

export interface GameResult {
  winner: 1 | 2;
  p1Char: string;
  p2Char: string;
  /** Stocks each player had left, 0 for the loser; missing if unknown. */
  p1Stocks?: number;
  p2Stocks?: number;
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
  /** In placement groups: +1 seeds them a group better than their rating. */
  bias?: { spr: number; reason: string; expiration?: string };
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
  /** In placement groups: +1 seeds them a group better than their rating, -1 a group worse. */
  spr: number;
  reason: string;
  expiration?: string;
}

export interface ConflictsResponse {
  conflicts: Conflict[];
}

/** Where a player is in a bracket. */
export type ResultStatus = 'champion' | 'winners' | 'losers' | 'out' | 'waiting';

export interface ResultLoss {
  opponent: string;
  round: string;
  /** The loser's games first, like "1-3"; "DQ" for a DQ. */
  score: string;
  dq?: boolean;
}

export interface ResultStanding {
  id: string;
  name: string;
  seed?: number;
  status: ResultStatus;
  /** Final once they're out or have won; until then the worst they can finish. Missing before the bracket starts. */
  placement?: number;
  /** Seed performance rating: groups of tied placements better than their seed. */
  spr: number;
  /** Whether spr is final; while they're still in, it can only go up. */
  sprFinal: boolean;
  wins: number;
  losses: number;
  lostTo: ResultLoss[];
}

export interface ResultsResponse {
  started: boolean;
  finished: boolean;
  standings: ResultStanding[];
}

/** One side of a set in a bracket: a player, or where one will come from. */
export interface BracketSlot {
  player?: Player;
  entrant?: number;
  seed?: number; // in the event's first phase
  from?: string; // the set whose winner, or loser, plays here
  seedId?: string; // for a Top 16's slot: the seed whose player plays here
  fromPool?: string; // like "Pool 1", for a Top 16's slot
  /** The pool set whose winner, or loser if fromLoser, plays in a Top 16's slot, as start.gg has it. */
  fromSet?: string;
  fromLoser?: boolean;
}

/** A set as start.gg lays out the bracket, with or without players yet. */
export interface BracketSet {
  id: string; // like "preview_1_2" until its phase starts
  setId?: number; // the set to report, once it has both players
  round: number; // negative in losers
  roundText: string; // like "WR1" or "GF"
  phase: string;
  pool?: string; // like "Pool 1", in a phase with pools
  state: number;
  winner?: 1 | 2;
  scores?: string[];
  startedAt?: string;
  stream?: Stream;
  slots: [BracketSlot, BracketSlot];
}

/** Every set of one of the tournament's events. */
export interface EventBracket {
  event: string; // like "redemption-bracket"
  title: string;
  sets: BracketSet[];
}

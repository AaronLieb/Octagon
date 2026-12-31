// Package wire holds the JSON that the API and the stream watcher exchange.
// It must not import gin, so the watcher can use it.
package wire

import "time"

// ErrorCode says what kind of error the API answered, for clients that act on it.
type ErrorCode string

const (
	CodeBadRequest      ErrorCode = "bad_request"
	CodeNotFound        ErrorCode = "not_found"
	CodeAlreadyReported ErrorCode = "already_reported"
	CodeBusy            ErrorCode = "busy"
	CodeNotLoggedIn     ErrorCode = "not_logged_in"
	// CodeResetsLaterSets means a change also resets later sets that have started:
	// send it again with ResetLater to go ahead.
	CodeResetsLaterSets ErrorCode = "resets_later_sets"
)

// Error is every error the API answers.
type Error struct {
	Error string    `json:"error"`
	Code  ErrorCode `json:"code,omitempty"`
	// Busy means start.gg's request limit is holding requests.
	Busy bool `json:"busy,omitempty"`
}

// Message acknowledges a change.
type Message struct {
	Message string `json:"message"`
}

// Entrant is one of a set's two entrants.
type Entrant int

const (
	Entrant1 Entrant = 1
	Entrant2 Entrant = 2
)

// Stream is one of a tournament's streams on start.gg.
type Stream struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
	// Twitch means the stream is the Twitch channel called Name.
	Twitch bool `json:"twitch,omitempty"`
}

type Player struct {
	Name string `json:"name"`
	ID   int    `json:"id"`
}

// Set is a set a TO can call or report.
type Set struct {
	ID           int    `json:"id"`
	Player1      Player `json:"player1"`
	Player2      Player `json:"player2"`
	Round        string `json:"round"`
	State        int    `json:"state"`
	Entrant1     int    `json:"entrant1"`
	Entrant2     int    `json:"entrant2"`
	P1Char       string `json:"p1Char,omitempty"`
	P2Char       string `json:"p2Char,omitempty"`
	IsRedemption bool   `json:"isRedemption"`
	Event        string `json:"event,omitempty"`
	// SideBracket is empty in singles and redemption.
	SideBracket string `json:"sideBracket,omitempty"`
	// Pool is empty when the bracket has one pool.
	Pool      string     `json:"pool,omitempty"`
	StartedAt *time.Time `json:"startedAt,omitempty"`
	Waiting   []string   `json:"waiting,omitempty"`
	Stream    *Stream    `json:"stream,omitempty"`
	// BestOf is 3 or 5 on the stream page, as a TO said or else by event; 0 elsewhere.
	BestOf int `json:"bestOf,omitempty"`
}

// Game is a game of a set.
type Game struct {
	Winner Entrant `json:"winner"`
	P1Char string  `json:"p1Char"`
	P2Char string  `json:"p2Char"`
	// Stocks left, 0 for the loser; both missing if unknown.
	P1Stocks int `json:"p1Stocks,omitempty"`
	P2Stocks int `json:"p2Stocks,omitempty"`
}

// ReportSetRequest carries the entrants the client saw, because winners are given as 1 or 2.
type ReportSetRequest struct {
	SetID    int  `json:"setId" binding:"required"`
	Entrant1 int  `json:"entrant1" binding:"required"`
	Entrant2 int  `json:"entrant2" binding:"required"`
	Replace  bool `json:"replace,omitempty"`
	DQ       int  `json:"dq,omitempty"` // 1 or 2; Games is then ignored
	Progress bool `json:"progress,omitempty"`
	// ResetLater lets replacing a result reset the later sets its players went on
	// to, when the winner changes and one of those has started.
	ResetLater bool   `json:"resetLater,omitempty"`
	Games      []Game `json:"games"`
	// Watcher means the stream watcher sent it: what a TO entered by hand wins over its games.
	Watcher bool `json:"watcher,omitempty"`
}

// ManualGame is what a TO entered by hand for a game of the set on stream: it wins over the watcher.
type ManualGame struct {
	// Game counts from 1.
	Game int `json:"game"`
	// Winner is 0 to leave the result to the watcher; the stocks go with it, both 0 if unknown.
	Winner   Entrant `json:"winner,omitempty"`
	P1Stocks int     `json:"p1Stocks,omitempty"`
	P2Stocks int     `json:"p2Stocks,omitempty"`
	// P1Char and P2Char are start.gg names, "" to leave them to the watcher.
	P1Char string `json:"p1Char,omitempty"`
	P2Char string `json:"p2Char,omitempty"`
}

type GamesResponse struct {
	Games []Game `json:"games"`
}

// StreamResponse is what's on a stream, and what could be.
type StreamResponse struct {
	Streams []Stream `json:"streams"`
	// StreamID is 0 if the tournament has none.
	StreamID int `json:"streamId"`
	// Current is the set the watcher reports: in progress, or next.
	Current *Set   `json:"current"`
	Games   []Game `json:"games"`
	// Manual is what a TO entered by hand for Current, which wins over Watched.
	Manual []ManualGame `json:"manual"`
	// Watched are the games Manual goes over: the watcher's last report, else
	// start.gg's before the first game entered by hand; null if neither.
	Watched []Game `json:"watched" ts:"nullable"`
	// Swapped means Current's entrant 1 plays on the right of the screen.
	Swapped bool  `json:"swapped"`
	Queue   []Set `json:"queue"`
	Sets    []Set `json:"sets"`
	// Future are the sets still waiting on a player, on any stream or none.
	Future []FutureSet `json:"future"`
	// Ended is the set that just finished on the stream, shown for a while before Current.
	Ended   *EndedSet      `json:"ended,omitempty"`
	Watcher *WatcherStatus `json:"watcher"`
	Warning string         `json:"warning,omitempty"`
}

// FutureSet is a set still waiting on a player, which can go on a stream ahead of time.
type FutureSet struct {
	ID           int    `json:"id"`
	Round        string `json:"round"`
	IsRedemption bool   `json:"isRedemption"`
	Event        string `json:"event,omitempty"`
	SideBracket  string `json:"sideBracket,omitempty"`
	Pool         string `json:"pool,omitempty"`
	// Slots are player 1's side, then player 2's.
	Slots  [2]FutureSlot `json:"slots"`
	Stream *Stream       `json:"stream,omitempty"`
	// Planned means start.gg wouldn't take Stream yet: the API puts the set on it once both players are in.
	Planned bool `json:"planned,omitempty"`
}

// FutureSlot is one side of a FutureSet.
type FutureSlot struct {
	Player *Player `json:"player,omitempty"`
	// Source is where the player comes from, like "Winner of Alice vs Bob", until they are known.
	Source string `json:"source,omitempty"`
}

type EndedSet struct {
	Set     Set       `json:"set"`
	Games   []Game    `json:"games"`
	Swapped bool      `json:"swapped"`
	Until   time.Time `json:"until"`
}

// WatcherStatus is what `octagon stream watch` sees.
type WatcherStatus struct {
	StreamID int `json:"streamId"`
	SetID    int `json:"setId"`
	// Swapped means entrant 1 plays on the right of the screen.
	Swapped bool `json:"swapped"`
	// Stocks, Characters and Percents are left side first.
	Playing    bool      `json:"playing"`
	Stocks     [2]int    `json:"stocks"`
	Characters [2]string `json:"characters"` // start.gg names, "" if unknown
	// Percents are -1 if not shown.
	Percents [2]int     `json:"percents"`
	Started  *time.Time `json:"started,omitempty"`
	// Games are the winners so far.
	Games []Entrant `json:"games" ts:"nullable"`
	// Lengths are in seconds, 0 if the game wasn't seen.
	Lengths []int  `json:"lengths" ts:"nullable"`
	Problem string `json:"problem,omitempty"`
	// Unsure is the game whose end the watcher couldn't make out, 0 for none.
	Unsure   int       `json:"unsure,omitempty"`
	Retrying *Retrying `json:"retrying,omitempty"`
	// Clips are the last set's, in the order they happened, kept until the watcher takes on the next set.
	Clips     []Clip `json:"clips" ts:"nullable"`
	ClipsOf   int    `json:"clipsOf,omitempty"`
	Replaying bool   `json:"replaying,omitempty"`
	// CheckSides is set by the API when the characters don't tell the sides and no TO has said.
	CheckSides bool `json:"checkSides,omitempty"`
	// At is when the API heard it.
	At time.Time `json:"at,omitzero"`
}

// ClipKind is what a clip shows.
type ClipKind string

const (
	ClipStock ClipKind = "stock"
	ClipGame  ClipKind = "game" // the game's last stock
	ClipCombo ClipKind = "combo"
)

// Clip is a saved clip, as the stream page shows it.
type Clip struct {
	ID      int       `json:"id"`
	Game    int       `json:"game"`
	Caption string    `json:"caption"`
	Seconds int       `json:"seconds"`
	At      time.Time `json:"at"`
	// Kind is empty from an older watcher, which sends none of what follows.
	Kind ClipKind `json:"kind,omitempty"`
	// Entrant is who did it, as the sides are now.
	Entrant Entrant `json:"entrant,omitempty"`
	// Dealt and KOPercent are -1 if unknown.
	Dealt       int  `json:"dealt"`
	KOPercent   int  `json:"koPercent"`
	KOEstimated bool `json:"koEstimated,omitempty"`
	StringMs    int  `json:"stringMs"`
	InGame      int  `json:"inGame"` // seconds
}

// Retrying is a save the watcher keeps trying.
type Retrying struct {
	Since time.Time `json:"since"`
	Tries int       `json:"tries"`
	Error string    `json:"error"`
}

// WatcherAnswer is what a TO has said about the set on stream.
type WatcherAnswer struct {
	// Swapped means entrant 1 is on the right.
	Swapped bool `json:"swapped"`
	// Replayed is a game a TO said was replayed, so didn't count: 0 for none.
	Replayed int `json:"replayed,omitempty"`
	// Play and Clear are each sent once; Clear is a set whose clips to delete.
	Play  []int `json:"play,omitempty"`
	Clear int   `json:"clear,omitempty"`
	// BestOf is 3 or 5 if a TO said what the set is played to, else 0.
	BestOf int `json:"bestOf,omitempty"`
}

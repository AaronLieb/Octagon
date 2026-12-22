package tournament

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"

	"github.com/AaronLieb/octagon/characters"
	"github.com/AaronLieb/octagon/startgg"
)

// maxGames is the most games a set can have: a best-of-5.
const maxGames = 5

// Stream is one of a tournament's streams on start.gg. The zero Stream is none.
type Stream struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
	// Twitch is whether the stream is a Twitch channel, called Name. Only
	// Streams sets it.
	Twitch bool `json:"twitch,omitempty"`
}

// Streams returns a tournament's enabled streams.
func Streams(ctx context.Context, tournamentSlug string) ([]Stream, error) {
	resp, err := startgg.GetTournamentStreams(ctx, tournamentSlug)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch streams: %w", err)
	}
	var streams []Stream
	for _, s := range resp.Tournament.Streams {
		id, err := strconv.Atoi(startgg.ToString(s.Id))
		if s.Enabled && err == nil {
			streams = append(streams, Stream{ID: id, Name: s.StreamName, Twitch: s.StreamSource == startgg.StreamSourceTwitch})
		}
	}
	return streams, nil
}

// AssignStream puts a set on a stream, or with stream 0 takes it off.
func AssignStream(ctx context.Context, setID, streamID int) error {
	if _, err := startgg.AssignStream(ctx, setID, streamID); err != nil {
		return fmt.Errorf("failed to assign stream: %w", err)
	}
	return nil
}

// ValidateProgress checks that games could be part of a set still being played.
func ValidateProgress(gameResults []GameResult) error {
	if len(gameResults) > maxGames {
		return fmt.Errorf("a set has at most %d games", maxGames)
	}
	for _, result := range gameResults {
		if result.Winner != 1 && result.Winner != 2 {
			return errors.New("every game needs a winner")
		}
	}
	if p1Wins, p2Wins := countWins(gameResults); max(p1Wins, p2Wins) > 3 {
		return errors.New("a player can't win more than 3 games")
	}
	return nil
}

// SaveProgress saves a set's games so far on start.gg without finishing the set,
// so that the score shows on stream. They replace any games saved before.
func SaveProgress(ctx context.Context, set Set, gameResults []GameResult) error {
	if err := ValidateProgress(gameResults); err != nil {
		return err
	}
	games := gameData(set, gameResults)
	if len(games) == 0 {
		// start.gg ignores an empty list, but a game with no winner replaces
		// what was saved, which takes the score back to 0 - 0.
		games = []startgg.BracketSetGameDataInput{{GameNum: 1}}
	}
	if _, err := startgg.SaveSetProgress(ctx, set.ID, games); err != nil {
		return fmt.Errorf("failed to save the score: %w", err)
	}
	return nil
}

// FetchSavedGames returns the games saved on a set so far, in order, such as
// by SaveProgress. Games with no winner are left out.
func FetchSavedGames(ctx context.Context, set Set) ([]GameResult, error) {
	resp, err := startgg.GetSetGames(ctx, set.ID)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch games: %w", err)
	}
	games := resp.Set.Games
	slices.SortFunc(games, func(a, b startgg.GetSetGamesSetGamesGame) int { return a.OrderNum - b.OrderNum })

	results := []GameResult{}
	for _, game := range games {
		result := GameResult{P1Stocks: game.Entrant1Score, P2Stocks: game.Entrant2Score}
		switch game.WinnerId {
		case set.Entrant1:
			result.Winner = 1
		case set.Entrant2:
			result.Winner = 2
		default:
			continue // not played yet, or not one of these players
		}
		for _, selection := range game.Selections {
			charID, err := strconv.Atoi(startgg.ToString(selection.Character.Id))
			if err != nil {
				continue
			}
			name, ok := characters.Name(charID)
			if !ok {
				continue
			}
			switch startgg.ToString(selection.Entrant.Id) {
			case strconv.Itoa(set.Entrant1):
				result.P1Char, result.P1CharID = name, charID
			case strconv.Itoa(set.Entrant2):
				result.P2Char, result.P2CharID = name, charID
			}
		}
		results = append(results, result)
	}
	return results, nil
}

// StreamQueues returns the sets queued on each of a tournament's streams, by
// stream ID, in the order start.gg will play them: the order they were put on
// the stream. Sets stay in it, in their place, once they're started.
func StreamQueues(ctx context.Context, tournamentSlug string) (map[int][]int, error) {
	resp, err := startgg.GetStreamQueue(ctx, tournamentSlug)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch the stream queues: %w", err)
	}
	queues := map[int][]int{}
	for _, q := range resp.Tournament.StreamQueue {
		streamID, err := strconv.Atoi(startgg.ToString(q.Stream.Id))
		if err != nil {
			continue
		}
		for _, s := range q.Sets {
			if id, err := strconv.Atoi(startgg.ToString(s.Id)); err == nil {
				queues[streamID] = append(queues[streamID], id)
			}
		}
	}
	return queues, nil
}

// StreamOrder returns the unfinished sets on a stream in the order they're
// played: one in progress first, then called ones, then the rest in queue
// order (start.gg's, from StreamQueues), and last any missing from it.
func StreamOrder(sets []Set, streamID int, queue []int) []Set {
	var out []Set
	for _, s := range sets {
		if s.Stream.ID == streamID && streamID != 0 && s.State != StateCompleted {
			out = append(out, s)
		}
	}
	rank := func(s Set) int {
		switch s.State {
		case StateInProgress:
			return 0
		case StateCalled:
			return 1
		}
		return 2
	}
	place := func(s Set) int {
		if i := slices.Index(queue, s.ID); i >= 0 {
			return i
		}
		return len(queue)
	}
	slices.SortStableFunc(out, func(a, b Set) int {
		if r := rank(a) - rank(b); r != 0 {
			return r
		}
		return place(a) - place(b)
	})
	return out
}

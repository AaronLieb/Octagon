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
			streams = append(streams, Stream{ID: id, Name: s.StreamName})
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

// Progress is how far a set has got.
type Progress struct {
	// Games are the games saved so far, in order. Games with no winner are
	// left out.
	Games []GameResult
	// BestOf is how many games the set is the best of, 3 or 5, or 0 if
	// start.gg wasn't told.
	BestOf int
}

// FetchSavedGames returns the games saved on a set so far, in order, such as
// by SaveProgress. Games with no winner are left out.
func FetchSavedGames(ctx context.Context, set Set) ([]GameResult, error) {
	p, err := FetchProgress(ctx, set)
	return p.Games, err
}

// FetchProgress returns the games saved on a set so far, as FetchSavedGames
// does, and how many games it is the best of.
func FetchProgress(ctx context.Context, set Set) (Progress, error) {
	resp, err := startgg.GetSetGames(ctx, set.ID)
	if err != nil {
		return Progress{}, fmt.Errorf("failed to fetch games: %w", err)
	}
	games := resp.Set.Games
	slices.SortFunc(games, func(a, b startgg.GetSetGamesSetGamesGame) int { return a.OrderNum - b.OrderNum })

	results := []GameResult{}
	for _, game := range games {
		var result GameResult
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
	return Progress{Games: results, BestOf: resp.Set.BestOf}, nil
}

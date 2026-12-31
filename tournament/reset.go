package tournament

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"

	"github.com/AaronLieb/octagon/startgg"
)

// LaterSetsError means a set can't be reset alone: sets its players went on to
// have started, and would be reset with it.
type LaterSetsError struct {
	Count int // how many, as start.gg counts them; 0 if it didn't say
}

func (e *LaterSetsError) Error() string {
	return fmt.Sprintf("resetting this set also resets %d later sets that have started", e.Count)
}

// start.gg refuses such a reset with only a message: "Resetting this set will
// also reset 1 dependent sets. Please pass the argument resetDependentSets: true…".
var dependentSets = regexp.MustCompile(`reset (\d+) dependent sets?`)

// ResetSet puts a set back to not started, with no winner or games, and takes its
// players out of the sets they went on to. While one of those has started, it
// returns a *LaterSetsError, unless resetLater, which resets those too.
func ResetSet(ctx context.Context, setID int, resetLater bool) error {
	_, err := startgg.ResetSet(ctx, setID, resetLater)
	if err == nil {
		return nil
	}
	if m := dependentSets.FindStringSubmatch(err.Error()); m != nil {
		n, _ := strconv.Atoi(m[1])
		return &LaterSetsError{Count: n}
	}
	return fmt.Errorf("failed to reset set: %w", err)
}

// MarkCalled marks a set called on start.gg, which tells its players to go to
// their setup, without starting it.
func MarkCalled(ctx context.Context, setID int) error {
	if _, err := startgg.MarkSetCalled(ctx, setID); err != nil {
		return fmt.Errorf("failed to mark set called: %w", err)
	}
	return nil
}

// IsLaterSets reports whether err is a *LaterSetsError, and its count.
func IsLaterSets(err error) (int, bool) {
	var later *LaterSetsError
	if errors.As(err, &later) {
		return later.Count, true
	}
	return 0, false
}

package tournament

import (
	"context"
	"fmt"
	"path"

	"github.com/AaronLieb/octagon/startgg"
)

// Event is one of a tournament's events.
type Event struct {
	Slug string // the last part of its slug, like "ultimate-singles"
	Name string // like "Ultimate Singles"
}

// SideEvents are a tournament's side brackets: every event other than its
// singles and redemption brackets, like a bracket of one character's players,
// in start.gg's order.
func SideEvents(ctx context.Context, tournamentSlug string) ([]Event, error) {
	resp, err := startgg.GetTournamentEvents(ctx, path.Base(tournamentSlug))
	if err != nil {
		return nil, fmt.Errorf("failed to fetch the tournament's events: %w", err)
	}
	var out []Event
	for _, e := range resp.Tournament.Events {
		slug := path.Base(e.Slug)
		if slug == startgg.EventUltimateSingles || slug == startgg.EventRedemptionBracket {
			continue
		}
		out = append(out, Event{Slug: slug, Name: e.Name})
	}
	return out, nil
}

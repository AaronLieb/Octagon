package startgg

import (
	"context"
	"fmt"
)

const (
	// Event names
	EventUltimateSingles   = "ultimate-singles"
	EventRedemptionBracket = "redemption-bracket"

	// URL format strings
	EventSlugFormat           = "%s/event/%s"
	TournamentEventSlugFormat = "tournament/%s/event/%s"
)

// GetTournamentSlug resolves a short slug like "octagon" to the full slug of the
// tournament it currently points at, like "tournament/octagon-136".
func GetTournamentSlug(ctx context.Context, tournamentShortSlug string) (string, error) {
	tournamentResp, err := GetTournament(ctx, tournamentShortSlug)
	if err != nil {
		return "", err
	}

	// start.gg answers an unknown slug with a null tournament, not an error.
	tournamentSlug := tournamentResp.Tournament.Slug
	if tournamentSlug == "" {
		return "", fmt.Errorf("no tournament found for %q: check the tournament slug", tournamentShortSlug)
	}
	return tournamentSlug, nil
}

// EventName returns the event a command or request should act on.
func EventName(redemption bool) string {
	if redemption {
		return EventRedemptionBracket
	}
	return EventUltimateSingles
}

// EventSlug joins a full tournament slug and an event name.
func EventSlug(tournamentSlug, event string) string {
	return fmt.Sprintf(EventSlugFormat, tournamentSlug, event)
}

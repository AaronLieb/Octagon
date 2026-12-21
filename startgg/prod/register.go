package startggprod

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// NewPlayer is someone to add to a tournament. A player with a start.gg account
// has their player ID; one without has 0 and only a tag.
type NewPlayer struct {
	PlayerID int
	Prefix   string
	GamerTag string
}

// Register adds a player to a tournament and one of its events, as "Add
// attendee" does on start.gg, and returns their participant ID.
func Register(ctx context.Context, tournamentID, eventID int, p NewPlayer) (int, error) {
	p.GamerTag = strings.TrimSpace(p.GamerTag)
	p.Prefix = strings.TrimSpace(p.Prefix)
	if p.GamerTag == "" {
		return 0, errors.New("a player needs a tag")
	}
	if _, err := currentUser(ctx); err != nil {
		return 0, err
	}

	player := RegisterPlayerPlayer{Prefix: p.Prefix, GamerTag: p.GamerTag}
	if p.PlayerID != 0 {
		player.Id = &p.PlayerID
	}
	resp, err := RegisterPlayer(ctx, tournamentID, RegisterPlayerData{
		Player: player,
		Events: []RegisterPlayerEvent{{EventId: eventID}},
	})
	if err != nil {
		return 0, explain(ctx, fmt.Errorf("start.gg refused to add %s: %w", p.GamerTag, err))
	}
	id := resp.RegisterPlayer.Id
	if id == 0 {
		return 0, fmt.Errorf("start.gg didn't say whether it added %s: check the attendees on start.gg", p.GamerTag)
	}

	// What start.gg answers isn't documented, so check where they ended up.
	after, err := GetParticipantRegistration(ctx, id)
	if err != nil {
		return id, fmt.Errorf("added %s, but couldn't check their event: %w", p.GamerTag, err)
	}
	if !slices.ContainsFunc(after.Participant.Events, func(e GetParticipantRegistrationParticipantEventsEvent) bool { return e.Id == eventID }) {
		return id, fmt.Errorf("start.gg added %s, but not to the event: check their registration on start.gg", p.GamerTag)
	}
	return id, nil
}

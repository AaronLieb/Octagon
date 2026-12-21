package startggprod

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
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
	pass, err := passType(ctx, tournamentID)
	if err != nil {
		return 0, explain(ctx, err)
	}

	player := RegisterPlayerPlayer{Prefix: p.Prefix, GamerTag: p.GamerTag}
	if p.PlayerID != 0 {
		player.Id = &p.PlayerID
	}
	resp, err := RegisterPlayer(ctx, tournamentID, RegisterPlayerData{
		Player: player,
		// Marked paid, as start.gg's page does. Payments are tracked here instead.
		Events:       []RegisterPlayerEvent{{EventId: eventID, Paid: true}},
		PassTypeId:   pass,
		VenueFeePaid: true,
	})
	if err != nil {
		return 0, explain(ctx, fmt.Errorf("start.gg refused to add %s: %w", p.GamerTag, err))
	}
	if id := resp.RegisterPlayer.Id; id != 0 {
		return id, nil
	}

	// start.gg doesn't say who it added, so look for them.
	for i, wait := range confirmWaits {
		if i > 0 {
			select {
			case <-ctx.Done():
				return 0, ctx.Err()
			case <-time.After(wait):
			}
		}
		id, err := findParticipant(ctx, tournamentID, eventID, p)
		if err != nil {
			return 0, fmt.Errorf("asked start.gg to add %s, but couldn't check that it did: %w", p.GamerTag, err)
		}
		if id != 0 {
			return id, nil
		}
	}
	return 0, fmt.Errorf("start.gg didn't add %s, or hasn't shown it yet: check the attendees on start.gg before trying again", p.GamerTag)
}

// confirmWaits are the pauses between looks for a participant just added.
var confirmWaits = []time.Duration{0, time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second}

// findParticipant returns the ID of the participant in an event that is p, by
// player ID or, for a player without an account, by tag. It is 0 if there is
// none.
func findParticipant(ctx context.Context, tournamentID, eventID int, p NewPlayer) (int, error) {
	resp, err := FindParticipants(ctx, tournamentID, eventID, p.GamerTag)
	if err != nil {
		return 0, err
	}
	for _, n := range resp.Tournament.Participants.Nodes {
		if !slices.ContainsFunc(n.Events, func(e FindParticipantsTournamentParticipantsParticipantConnectionNodesParticipantEventsEvent) bool {
			return e.Id == eventID
		}) {
			continue
		}
		if p.PlayerID != 0 && n.Player.Id == p.PlayerID || p.PlayerID == 0 && strings.EqualFold(n.GamerTag, p.GamerTag) {
			return n.Id, nil
		}
	}
	return 0, nil
}

// passType returns the pass to register a player with, as start.gg's page
// chooses it: the tournament's competitor pass, or else its first.
func passType(ctx context.Context, tournamentID int) (int, error) {
	resp, err := GetPassTypes(ctx, tournamentID)
	if err != nil {
		return 0, fmt.Errorf("failed to read the tournament's passes: %w", err)
	}
	first := 0
	for _, option := range resp.Tournament.RegistrationOptions {
		if !option.Visible {
			continue
		}
		for _, v := range option.Values {
			var additional struct {
				VenueType any `json:"venueType"`
			}
			_ = json.Unmarshal(v.Additional, &additional)
			if strings.EqualFold(fmt.Sprint(additional.VenueType), "competitor") {
				return v.Id, nil
			}
			if first == 0 {
				first = v.Id
			}
		}
	}
	if first == 0 {
		return 0, errors.New("the tournament has no registration pass to add players with: set one up in its registration settings on start.gg")
	}
	return first, nil
}

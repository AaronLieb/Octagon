package conflicts

import (
	"context"
	"fmt"

	"github.com/AaronLieb/octagon/startgg"
	"github.com/charmbracelet/log"
)

// CreateConflictsForSetsPlayed returns a conflict for every pair of players who
// played each other in an event, so that seeding avoids an immediate rematch.
func CreateConflictsForSetsPlayed(ctx context.Context, eventSlug string) []Conflict {
	log.Debug("create conflicts for set played")

	var conflicts []Conflict

	sets, err := startgg.AllSets(ctx, eventSlug)
	if err != nil {
		log.Error("unable to fetch previous sets: recent matchups won't be avoided", "event", eventSlug, "err", err)
		return conflicts
	}
	if len(sets) == 0 {
		log.Warn("no previous sets found: recent matchups won't be avoided", "event", eventSlug)
		return conflicts
	}
	log.Debug("sets", "n", len(sets))

	for _, set := range sets {
		// Skip DQ sets
		if set.DisplayScore == "DQ" {
			log.Debug("skipping DQ set", "setId", set.Id)
			continue
		}

		if len(set.Slots) != 2 || len(set.Slots[0].Entrant.Participants) == 0 || len(set.Slots[1].Entrant.Participants) == 0 {
			continue
		}
		p1 := set.Slots[0].Entrant.Participants[0].Player
		p2 := set.Slots[1].Entrant.Participants[0].Player
		log.Debug("creating recently played conflict", "p1", p1.GamerTag, "p2", p2.GamerTag)
		conflicts = append(conflicts, Conflict{
			Priority: 2,
			Players: []Player{
				{
					Name: p1.GamerTag,
					ID:   p1.Id,
				},
				{
					Name: p2.GamerTag,
					ID:   p2.Id,
				},
			},
			Reason: fmt.Sprintf("recently played in %s", eventSlug),
		})
	}

	return conflicts
}

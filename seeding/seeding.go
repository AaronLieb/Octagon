// Package seeding orders an event's entrants by rating, moves them to avoid
// conflicts, and publishes the result to start.gg.
package seeding

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/AaronLieb/octagon/brackets"
	"github.com/AaronLieb/octagon/conflicts"
	"github.com/AaronLieb/octagon/ratings"
	"github.com/AaronLieb/octagon/startgg"
	"github.com/charmbracelet/log"
)

var firstNumber = regexp.MustCompile("[0-9]+")

// previousEventSlug returns the main event whose matchups should not be repeated:
// tonight's for the redemption bracket, or last week's for any other event. It reports false
// if the tournament isn't numbered or is the first in its series.
func previousEventSlug(tournamentSlug, event string) (string, bool) {
	number, err := strconv.Atoi(firstNumber.FindString(tournamentSlug))
	if err != nil {
		return "", false
	}
	if event != startgg.EventRedemptionBracket {
		number--
	}
	if number < 1 {
		return "", false
	}
	return fmt.Sprintf(startgg.TournamentEventSlugFormat, fmt.Sprintf("octagon-%d", number), startgg.EventUltimateSingles), true
}

// GenerateSeeding creates the seeding order for an event with conflict resolution
func GenerateSeeding(ctx context.Context, tournamentSlug, event string, conflictFiles []string) ([]brackets.Player, error) {
	fullTournamentSlug, err := startgg.GetTournamentSlug(ctx, tournamentSlug)
	if err != nil {
		return nil, err
	}

	var cons []conflicts.Conflict
	if previous, ok := previousEventSlug(fullTournamentSlug, event); ok {
		cons = conflicts.CreateConflictsForSetsPlayed(ctx, previous)
	} else {
		log.Warn("can't tell which tournament came before this one: recent matchups won't be avoided", "tournament", fullTournamentSlug)
	}
	cons = append(cons, conflicts.GetConflicts(conflictFiles)...)

	eventSlug := startgg.EventSlug(fullTournamentSlug, event)
	entrants, err := startgg.AllEntrants(ctx, eventSlug)
	if err != nil {
		return nil, err
	}
	if len(entrants) == 0 {
		return nil, fmt.Errorf("no entrants found in %s", eventSlug)
	}

	players := ratePlayers(ctx, entrants)
	bracket := brackets.CreateBracket(len(players))
	return conflicts.ResolveConflicts(bracket, cons, players), nil
}

// ratePlayers looks up each entrant's rating and returns them strongest first.
// A player whose rating can't be fetched is rated 0 and named in a warning.
func ratePlayers(ctx context.Context, entrants []startgg.EventEntrant) []brackets.Player {
	var players []brackets.Player
	var unrated []string
	var lastErr error
	for _, entrant := range entrants {
		if len(entrant.Participants) == 0 {
			log.Warn("skipping entrant with no participants", "entrant", entrant.Id)
			continue
		}
		participant := entrant.Participants[0]
		rating, err := ratings.Get(ctx, participant.Player.Id)
		if err != nil {
			unrated = append(unrated, participant.GamerTag)
			lastErr = err
		}
		players = append(players, brackets.Player{
			Name:   participant.GamerTag,
			ID:     participant.Player.Id,
			Rating: rating,
		})
	}
	if len(unrated) > 0 {
		log.Warn("couldn't fetch some ratings, so these players are seeded as 0: check them before publishing",
			"players", strings.Join(unrated, ", "), "err", lastErr)
	}

	slices.SortStableFunc(players, func(a, b brackets.Player) int {
		return cmp.Compare(b.Rating, a.Rating)
	})
	return players
}

// PublishSeeding updates the seeding on start.gg
func PublishSeeding(ctx context.Context, eventSlug string, players []brackets.Player) error {
	phaseID, seeds, err := startgg.AllSeeds(ctx, eventSlug)
	if err != nil {
		return err
	}
	if phaseID == nil {
		return errors.New("no phases in event")
	}

	seedMapping, err := buildSeedMapping(seeds, players)
	if err != nil {
		return err
	}

	_, err = startgg.UpdateSeeding(ctx, phaseID, seedMapping)
	return err
}

// buildSeedMapping assigns each player's start.gg seed its new number. It fails if
// a player has no seed, which means the entrants changed after seeding was generated.
func buildSeedMapping(seeds []startgg.Seed, players []brackets.Player) ([]startgg.UpdatePhaseSeedInfo, error) {
	seedIDs := make(map[string]startgg.ID, len(seeds))
	for _, seed := range seeds {
		if len(seed.Players) > 0 {
			seedIDs[startgg.ToString(seed.Players[0].Id)] = seed.Id
		}
	}

	seedMapping := make([]startgg.UpdatePhaseSeedInfo, 0, len(players))
	var missing []string
	for i, player := range players {
		seedID, ok := seedIDs[startgg.ToString(player.ID)]
		if !ok {
			missing = append(missing, player.Name)
			continue
		}
		seedMapping = append(seedMapping, startgg.UpdatePhaseSeedInfo{SeedId: seedID, SeedNum: i + 1})
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("no longer in the bracket: %s: generate the seeding again", strings.Join(missing, ", "))
	}
	if len(seeds) > len(players) {
		log.Warn("the bracket has entrants that aren't in this seeding: generate it again to include them", "missing", len(seeds)-len(players))
	}
	return seedMapping, nil
}

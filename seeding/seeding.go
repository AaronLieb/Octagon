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

// Seed is a player's place in a seeding.
type Seed struct {
	brackets.Player
	// RatingSeed is their seed by rating alone, before conflicts moved them.
	RatingSeed int
	// Unrated says their rating couldn't be fetched, so it is 0.
	Unrated bool
}

// Result is a seeding, strongest first, and the conflicts it couldn't avoid.
type Result struct {
	Seeds      []Seed
	Unresolved []conflicts.Unresolved
}

// Players returns the seeding's players, strongest first.
func (r Result) Players() []brackets.Player {
	players := make([]brackets.Player, len(r.Seeds))
	for i, s := range r.Seeds {
		players[i] = s.Player
	}
	return players
}

// GenerateSeeding creates the seeding order for an event with conflict resolution
func GenerateSeeding(ctx context.Context, tournamentSlug, event string, conflictFiles []string) ([]brackets.Player, error) {
	result, err := Generate(ctx, tournamentSlug, event, conflictFiles)
	return result.Players(), err
}

// Generate seeds an event by rating, then moves players to avoid conflicts.
func Generate(ctx context.Context, tournamentSlug, event string, conflictFiles []string) (Result, error) {
	fullTournamentSlug, err := startgg.GetTournamentSlug(ctx, tournamentSlug)
	if err != nil {
		return Result{}, err
	}

	cons := append(RecentMatchups(ctx, fullTournamentSlug, event), conflicts.GetConflicts(conflictFiles)...)

	eventSlug := startgg.EventSlug(fullTournamentSlug, event)
	entrants, err := startgg.AllEntrants(ctx, eventSlug)
	if err != nil {
		return Result{}, err
	}
	if len(entrants) == 0 {
		return Result{}, fmt.Errorf("no entrants found in %s", eventSlug)
	}

	players, unrated := ratePlayers(ctx, entrants)
	bracket := brackets.CreateBracket(len(players))
	seeded := conflicts.ResolveConflicts(bracket, cons, players)

	ratingSeed := make(map[string]int, len(players))
	for i, p := range players {
		ratingSeed[startgg.ToString(p.ID)] = i + 1
	}
	result := Result{Unresolved: conflicts.ListUnresolved(bracket, cons, seeded)}
	for _, p := range seeded {
		id := startgg.ToString(p.ID)
		result.Seeds = append(result.Seeds, Seed{Player: p, RatingSeed: ratingSeed[id], Unrated: unrated[id]})
	}
	return result, nil
}

// RecentMatchups returns conflicts for the matchups an event's seeding should
// avoid repeating: last week's, or tonight's for the redemption bracket. It
// reads them from start.gg.
func RecentMatchups(ctx context.Context, fullTournamentSlug, event string) []conflicts.Conflict {
	previous, ok := previousEventSlug(fullTournamentSlug, event)
	if !ok {
		log.Warn("can't tell which tournament came before this one: recent matchups won't be avoided", "tournament", fullTournamentSlug)
		return nil
	}
	return conflicts.CreateConflictsForSetsPlayed(ctx, previous)
}

// Check returns the conflicts and set requests that a seeding, strongest
// first, goes against.
func Check(players []brackets.Player, cons []conflicts.Conflict) []conflicts.Unresolved {
	if len(players) < 2 {
		return nil
	}
	return conflicts.ListUnresolved(brackets.CreateBracket(len(players)), cons, players)
}

// ratePlayers looks up each entrant's rating and returns them strongest first.
// A player whose rating can't be fetched is rated 0, named in a warning, and
// returned in unrated by ID.
func ratePlayers(ctx context.Context, entrants []startgg.EventEntrant) (players []brackets.Player, unrated map[string]bool) {
	unrated = map[string]bool{}
	var unratedNames []string
	var lastErr error
	for _, entrant := range entrants {
		if len(entrant.Participants) == 0 {
			log.Warn("skipping entrant with no participants", "entrant", entrant.Id)
			continue
		}
		participant := entrant.Participants[0]
		rating, err := ratings.Get(ctx, participant.Player.Id)
		if err != nil {
			unratedNames = append(unratedNames, participant.GamerTag)
			unrated[startgg.ToString(participant.Player.Id)] = true
			lastErr = err
		}
		players = append(players, brackets.Player{
			Name:   participant.GamerTag,
			ID:     participant.Player.Id,
			Rating: rating,
		})
	}
	if len(unratedNames) > 0 {
		log.Warn("couldn't fetch some ratings, so these players are seeded as 0: check them before publishing",
			"players", strings.Join(unratedNames, ", "), "err", lastErr)
	}

	slices.SortStableFunc(players, func(a, b brackets.Player) int {
		return cmp.Compare(b.Rating, a.Rating)
	})
	return players, unrated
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

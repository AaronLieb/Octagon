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

var (
	firstNumber = regexp.MustCompile("[0-9]+")
	octagonName = regexp.MustCompile(`^Octagon #(\d+)\b`)
)

const (
	// singlesHistory is how many Octagons back a singles seeding looks for
	// matchups not to repeat.
	singlesHistory = 3
	// redemptionHistory is how many Octagons back the redemption seeding looks
	// for the last redemption bracket that was run.
	redemptionHistory = 3
	// recreations is how many times an Octagon may have been recreated on
	// start.gg, as octagon-N-1, octagon-N-2...
	recreations = 3
)

// octagonNumber is the number of a tournament like "tournament/octagon-191", or
// false if it isn't numbered.
func octagonNumber(tournamentSlug string) (int, bool) {
	n, err := strconv.Atoi(firstNumber.FindString(tournamentSlug))
	return n, err == nil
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
	bracket := brackets.CreatePools(len(players), Pools(ctx, eventSlug))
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
// avoid repeating: pairs who played each other the last time they were both in
// a recent bracket (see conflicts.MatchupConflicts). Singles looks at the last
// three Octagons' singles; redemption at tonight's singles and the last
// redemption bracket. Sets are read from start.gg.
func RecentMatchups(ctx context.Context, fullTournamentSlug, event string) []conflicts.Conflict {
	n, ok := octagonNumber(fullTournamentSlug)
	if !ok {
		log.Warn("can't tell which tournament came before this one: recent matchups won't be avoided", "tournament", fullTournamentSlug)
		return nil
	}
	var past []conflicts.PastBracket
	if event == startgg.EventRedemptionBracket {
		tonight := startgg.EventSlug(fullTournamentSlug, startgg.EventUltimateSingles)
		if sets := fetchSets(ctx, tonight); len(sets) > 0 {
			past = append(past, conflicts.PastBracket{Name: fmt.Sprintf("Octagon #%d singles", n), Sets: sets})
		}
		for k := 1; k <= redemptionHistory; k++ {
			if b, ok := pastBracket(ctx, n-k, startgg.EventRedemptionBracket); ok {
				past = append(past, b)
				break
			}
		}
	} else {
		for k := 1; k <= singlesHistory; k++ {
			if b, ok := pastBracket(ctx, n-k, startgg.EventUltimateSingles); ok {
				past = append(past, b)
			}
		}
	}
	if len(past) == 0 {
		log.Warn("no recent brackets found: recent matchups won't be avoided", "tournament", fullTournamentSlug, "event", event)
	}
	return conflicts.MatchupConflicts(past)
}

// pastBracket finds an event of Octagon #n with sets. An Octagon recreated on
// start.gg keeps its short slug, but looking it up by that finds the empty
// tournament left behind, or nothing; so octagon-n-1 to -3 are tried too, when
// named "Octagon #n".
func pastBracket(ctx context.Context, n int, event string) (conflicts.PastBracket, bool) {
	if n < 1 {
		return conflicts.PastBracket{}, false
	}
	name := fmt.Sprintf("Octagon #%d", n)
	if event == startgg.EventRedemptionBracket {
		name += " redemption"
	} else {
		name += " singles"
	}
	for i := 0; i <= recreations; i++ {
		slug := fmt.Sprintf("octagon-%d", n)
		if i > 0 {
			slug = fmt.Sprintf("octagon-%d-%d", n, i)
		}
		sets := fetchSets(ctx, fmt.Sprintf(startgg.TournamentEventSlugFormat, slug, event))
		if len(sets) == 0 {
			continue
		}
		if i > 0 {
			t, err := startgg.GetTournament(ctx, slug)
			if err != nil || !isOctagon(t.Tournament.Name, n) {
				continue
			}
		}
		return conflicts.PastBracket{Name: name, Sets: sets}, true
	}
	return conflicts.PastBracket{}, false
}

// isOctagon reports whether a tournament's name is Octagon #n's.
func isOctagon(name string, n int) bool {
	m := octagonName.FindStringSubmatch(name)
	return m != nil && m[1] == strconv.Itoa(n)
}

// fetchSets reads an event's sets, or none if it can't.
func fetchSets(ctx context.Context, eventSlug string) []startgg.EventSet {
	sets, err := startgg.AllSets(ctx, eventSlug)
	if err != nil {
		log.Error("unable to fetch past sets: their matchups won't be avoided", "event", eventSlug, "err", err)
	}
	return sets
}

// Check returns the conflicts and set requests that a seeding, strongest
// first, goes against, in a first phase of the given number of pools.
func Check(players []brackets.Player, cons []conflicts.Conflict, pools int) []conflicts.Unresolved {
	if len(players) < 2 {
		return nil
	}
	return conflicts.ListUnresolved(brackets.CreatePools(len(players), pools), cons, players)
}

// Pools is how many pools the first phase of an event has: the bracket is
// usually one, but some Octagons split it in two. If start.gg can't say, it is
// taken to be one.
func Pools(ctx context.Context, eventSlug string) int {
	resp, err := startgg.GetEventPhaseGroups(ctx, eventSlug)
	if err != nil {
		log.Warn("couldn't read the pools, so seeding as one bracket", "event", eventSlug, "err", err)
		return 1
	}
	if len(resp.Event.Phases) == 0 {
		return 1
	}
	return max(1, len(resp.Event.Phases[0].PhaseGroups.Nodes))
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
	return applyBiases(players, activeBias), unrated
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

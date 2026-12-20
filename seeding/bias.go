package seeding

import (
	"cmp"
	"math"
	"slices"

	"github.com/AaronLieb/octagon/brackets"
	"github.com/AaronLieb/octagon/config"
	"github.com/AaronLieb/octagon/startgg"
	"github.com/charmbracelet/log"
)

// applyBiases gives players with a bias a new rating, and returns everyone
// strongest first again. players must be strongest first by rating.
//
// A bias is in SPR groups of placements (see brackets.PlacementGroup): a player
// seeded 9th by rating with a +1 bias is aimed at 7th, the start of the next
// group up, and with +0.5 at 8th, halfway. Their new rating is halfway between
// the players they should land between, by everyone else's ratings.
func applyBiases(players []brackets.Player, bias func(id startgg.ID) (float64, bool)) []brackets.Player {
	out := slices.Clone(players)
	for i, p := range players {
		spr, ok := bias(p.ID)
		if !ok || spr == 0 {
			continue
		}
		target := targetSeed(i+1, spr, len(players))
		out[i].Rating = ratingAt(players, i, target)
		log.Debug("applied bias", "player", p.Name, "spr", spr, "seed", i+1, "target", target, "rating", p.Rating, "biased", out[i].Rating)
	}
	slices.SortStableFunc(out, func(a, b brackets.Player) int { return cmp.Compare(b.Rating, a.Rating) })
	return out
}

// targetSeed is where a bias of spr groups aims a player seeded seed of n. A
// whole number moves them that many groups, as far into the group as they were
// into theirs. A fraction lands between the whole numbers either side.
func targetSeed(seed int, spr float64, n int) int {
	whole := math.Floor(spr)
	from, to := moveGroups(seed, int(whole)), moveGroups(seed, int(whole)+1)
	place := float64(from) + (spr-whole)*float64(to-from)
	return min(max(int(math.Round(place)), 1), n)
}

// moveGroups is the placement k groups better than seed's (worse if negative),
// as far into that group as seed is into its own.
func moveGroups(seed, k int) int {
	g := brackets.PlacementTier(seed)
	start, width := brackets.PlacementGroup(g)
	if g-k < 0 {
		return 1
	}
	newStart, newWidth := brackets.PlacementGroup(g - k)
	return newStart + (seed-start)*newWidth/width
}

// ratingAt is a rating that sorts the player at index i into seed target, among
// everyone else's ratings.
func ratingAt(players []brackets.Player, i, target int) float64 {
	others := slices.Delete(slices.Clone(players), i, i+1)
	switch {
	case len(others) == 0:
		return players[i].Rating
	case target == 1:
		return others[0].Rating + 1 // above the strongest
	case target > len(others):
		return others[len(others)-1].Rating - 1 // below the weakest
	default:
		return (others[target-2].Rating + others[target-1].Rating) / 2
	}
}

// activeBias is the SPR of a player's saved bias, if they have one.
func activeBias(id startgg.ID) (float64, bool) {
	b, ok := config.ActiveBias(id)
	return b.SPR, ok
}

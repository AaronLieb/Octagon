package results

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/AaronLieb/octagon/startgg"
)

// Played is how many games of an event a player played a character in.
type Played struct {
	Character int // start.gg's character ID
	Games     int
}

// GameSet is a set's players and the characters chosen in its games.
type GameSet struct {
	Players map[string]string // entrant ID → player ID
	Games   []map[string]int  // entrant ID → character ID, for each game
}

// Characters counts the games each player (by player ID) played each character in,
// most games first, and the lower character ID first when two are level.
func Characters(sets []GameSet) map[string][]Played {
	games := map[string]map[int]int{}
	for _, s := range sets {
		for _, g := range s.Games {
			for entrant, character := range g {
				player, ok := s.Players[entrant]
				if !ok || character == 0 {
					continue
				}
				if games[player] == nil {
					games[player] = map[int]int{}
				}
				games[player][character]++
			}
		}
	}
	out := map[string][]Played{}
	for player, counts := range games {
		for character, n := range counts {
			out[player] = append(out[player], Played{Character: character, Games: n})
		}
		slices.SortFunc(out[player], func(a, b Played) int {
			return cmp.Or(cmp.Compare(b.Games, a.Games), cmp.Compare(a.Character, b.Character))
		})
	}
	return out
}

// FetchCharacters reads an event's games from start.gg and counts each player's characters.
func FetchCharacters(ctx context.Context, eventSlug string) (map[string][]Played, error) {
	event, err := startgg.GetEvent(ctx, eventSlug)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch the event: %w", err)
	}
	if event.Event.Id == nil {
		return map[string][]Played{}, nil
	}
	nodes, err := startgg.AllSetsWithGames(ctx, event.Event.Id)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch games: %w", err)
	}
	sets := make([]GameSet, len(nodes))
	for i, n := range nodes {
		sets[i] = GameSet{Players: map[string]string{}}
		for _, slot := range n.Slots {
			if len(slot.Entrant.Participants) > 0 {
				sets[i].Players[startgg.ToString(slot.Entrant.Id)] = startgg.ToString(slot.Entrant.Participants[0].Player.Id)
			}
		}
		for _, g := range n.Games {
			game := map[string]int{}
			for _, sel := range g.Selections {
				if id, err := strconv.Atoi(startgg.ToString(sel.Character.Id)); err == nil {
					game[startgg.ToString(sel.Entrant.Id)] = id
				}
			}
			sets[i].Games = append(sets[i].Games, game)
		}
	}
	return Characters(sets), nil
}

// Sponsor is the prefix start.gg puts before a player's tag in their entrant's name, like "TS" in "TS | JDV".
func Sponsor(name, tag string) string {
	prefix, found := strings.CutSuffix(name, " | "+tag)
	if !found {
		return ""
	}
	return prefix
}

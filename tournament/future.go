package tournament

import (
	"strings"

	"github.com/AaronLieb/octagon/startgg"
)

// FutureSet is a set start.gg has made that is still waiting on a player, like
// "Carl vs the winner of Alice vs Bob". It can be put on a stream ahead of time.
type FutureSet struct {
	ID           int
	Round        string
	Event        string
	IsRedemption bool
	SideBracket  string
	Pool         string
	Stream       Stream
	Slots        [2]FutureSlot
}

// FutureSlot is one side of a FutureSet.
type FutureSlot struct {
	Player Player // the zero Player until known
	// Source says where the player will come from, like "Winner of Alice vs Bob";
	// empty once the player is known.
	Source string
}

// futureSets are the unfinished sets with a real ID that are missing a player.
// Sets with preview IDs are left out: start.gg can't put them on a stream, and
// they get new IDs when their phase starts.
func futureSets(nodes []startgg.ReportableSet, pool, round func(startgg.ReportableSet) string) []FutureSet {
	byID := make(map[string]startgg.ReportableSet, len(nodes))
	for _, node := range nodes {
		byID[startgg.ToString(node.Id)] = node
	}
	var out []FutureSet
	for _, node := range nodes {
		id, real := node.Id.(float64)
		if !real || node.State == StateCompleted || len(node.Slots) != 2 || hasTwoPlayers(node) {
			continue
		}
		set := FutureSet{ID: int(id), Round: round(node), Pool: pool(node), Stream: parseStream(node.Stream)}
		for i, slot := range node.Slots {
			if p, ok := slotPlayer(slot); ok {
				set.Slots[i].Player = p
				continue
			}
			set.Slots[i].Source = slotSource(node, slot, byID, round)
		}
		out = append(out, set)
	}
	return out
}

func slotPlayer(slot startgg.ReportableSetSlotsSetSlot) (Player, bool) {
	if len(slot.Entrant.Participants) == 0 {
		return Player{}, false
	}
	p := slot.Entrant.Participants[0].Player
	id, _ := p.Id.(float64)
	return Player{Name: p.GamerTag, ID: int(id)}, true
}

// slotSource names the set whose winner, or loser, fills a slot. A player
// drops to losers (a negative round) from a winners set (a positive one).
func slotSource(node startgg.ReportableSet, slot startgg.ReportableSetSlotsSetSlot, byID map[string]startgg.ReportableSet, round func(startgg.ReportableSet) string) string {
	from, ok := byID[slot.PrereqId]
	if slot.PrereqType != "set" || !ok {
		return "To be decided"
	}
	who := "Winner"
	if node.Round < 0 && from.Round > 0 {
		who = "Loser"
	}
	var names []string
	for _, s := range from.Slots {
		if p, ok := slotPlayer(s); ok {
			names = append(names, p.Name)
		}
	}
	switch len(names) {
	case 2:
		return who + " of " + strings.Join(names, " vs ")
	case 1:
		return who + " of " + round(from) + " (" + names[0] + ")"
	}
	return who + " of " + round(from)
}

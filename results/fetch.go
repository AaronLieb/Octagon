package results

import (
	"context"
	"fmt"
	"strconv"

	"github.com/AaronLieb/octagon/startgg"
)

// Event is how every player in an event is doing.
type Event struct {
	Standings []Standing
	Started   bool
	Finished  bool
}

// Fetch reads an event's sets and seeds from start.gg and works out the standings.
func Fetch(ctx context.Context, eventSlug string) (Event, error) {
	nodes, state, err := startgg.AllResultSets(ctx, eventSlug)
	if err != nil {
		return Event{}, fmt.Errorf("failed to fetch sets: %w", err)
	}
	_, seedNodes, err := startgg.AllSeeds(ctx, eventSlug)
	if err != nil {
		return Event{}, fmt.Errorf("failed to fetch seeds: %w", err)
	}
	sets := make([]Set, len(nodes))
	for i, n := range nodes {
		sets[i] = convertSet(n)
	}
	var seeds []Seed
	for _, s := range seedNodes {
		if len(s.Players) == 0 {
			continue
		}
		seeds = append(seeds, Seed{PlayerID: startgg.ToString(s.Players[0].Id), Tag: s.Players[0].GamerTag, Seed: s.SeedNum})
	}
	// A bracket that has started but has no sets yet is still being built.
	started := state != startgg.ActivityStateCreated && len(sets) > 0
	return Event{
		Standings: Compute(sets, seeds, started),
		Started:   started,
		Finished:  state == startgg.ActivityStateCompleted,
	}, nil
}

func convertSet(n startgg.ResultSet) Set {
	s := Set{
		ID: startgg.ToString(n.Id), Phase: n.PhaseGroup.Phase.PhaseOrder, Round: n.Round, RoundText: n.FullRoundText, State: n.State, Score: n.DisplayScore,
	}
	if n.WinnerId != 0 {
		s.Winner = strconv.Itoa(n.WinnerId)
	}
	for i, slot := range n.Slots {
		if i > 1 {
			break
		}
		s.Slots[i] = Slot{PrereqID: slot.PrereqId, PrereqType: slot.PrereqType}
		if e := slot.Entrant; len(e.Participants) > 0 {
			p := e.Participants[0].Player
			s.Slots[i].Entrant = &Entrant{ID: startgg.ToString(e.Id), Name: e.Name, PlayerID: startgg.ToString(p.Id), Tag: p.GamerTag}
		}
	}
	return s
}

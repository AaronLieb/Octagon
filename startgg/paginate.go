package startgg

import (
	"context"
	"fmt"
	"path"
)

// Short names for the generated node types returned by the All* functions.
type (
	Participant   = GetParticipantsTournamentParticipantsParticipantConnectionNodesParticipant
	EventEntrant  = GetUsersForEventEventEntrantsEntrantConnectionNodesEntrant
	StandingEntry = GetEntrantsOutEventEntrantsEntrantConnectionNodesEntrant
	EventSet      = GetSetsEventSetsSetConnectionNodesSet
	SetWithGames  = GetEventSetsWithGamesEventSetsSetConnectionNodesSet
	Seed          = GetSeedsPaginatedEventPhasesPhaseSeedsSeedConnectionNodesSeed
)

// maxPages stops a runaway loop if start.gg reports a nonsense page count.
const maxPages = 100

func collectPages[T any](fetch func(page int) (nodes []T, totalPages int, err error)) ([]T, error) {
	var all []T
	for page := 1; page <= maxPages; page++ {
		nodes, totalPages, err := fetch(page)
		if err != nil {
			return nil, err
		}
		all = append(all, nodes...)
		if page >= totalPages || len(nodes) == 0 {
			return all, nil
		}
	}
	return nil, fmt.Errorf("start.gg returned more than %d pages", maxPages)
}

// TournamentInfo's Slug is the full one, like "tournament/octagon-136", even if looked up by a short one.
type TournamentInfo struct {
	ID, Name, Slug string
	Events         []EventInfo
}

// EventInfo's Slug is the last part of the event's slug, like "ultimate-singles".
type EventInfo struct {
	ID   string `json:"-"`
	Name string `json:"name"`
	Slug string `json:"slug"`
	// Started means new players can't join it.
	Started bool `json:"started,omitempty"`
}

// AllParticipants returns a tournament and everyone registered for it.
func AllParticipants(ctx context.Context, tournamentSlug string) (TournamentInfo, []Participant, error) {
	var info TournamentInfo
	nodes, err := collectPages(func(page int) ([]Participant, int, error) {
		resp, err := GetParticipants(ctx, tournamentSlug, page)
		if err != nil {
			return nil, 0, err
		}
		t := resp.Tournament
		info = TournamentInfo{ID: ToString(t.Id), Name: t.Name, Slug: t.Slug}
		for _, e := range t.Events {
			info.Events = append(info.Events, EventInfo{
				ID:      ToString(e.Id),
				Name:    e.Name,
				Slug:    path.Base(e.Slug),
				Started: e.State != "" && e.State != ActivityStateCreated,
			})
		}
		p := resp.Tournament.Participants
		return p.Nodes, p.PageInfo.TotalPages, nil
	})
	return info, nodes, err
}

// AllEntrants returns every entrant in an event.
func AllEntrants(ctx context.Context, eventSlug string) ([]EventEntrant, error) {
	return collectPages(func(page int) ([]EventEntrant, int, error) {
		resp, err := GetUsersForEvent(ctx, eventSlug, page)
		if err != nil {
			return nil, 0, err
		}
		e := resp.Event.Entrants
		return e.Nodes, e.PageInfo.TotalPages, nil
	})
}

// AllStandings returns every entrant in an event with their current standing.
func AllStandings(ctx context.Context, eventSlug string) ([]StandingEntry, error) {
	return collectPages(func(page int) ([]StandingEntry, int, error) {
		resp, err := GetEntrantsOut(ctx, eventSlug, page)
		if err != nil {
			return nil, 0, err
		}
		e := resp.Event.Entrants
		return e.Nodes, e.PageInfo.TotalPages, nil
	})
}

// AllSets returns every set in an event.
func AllSets(ctx context.Context, eventSlug string) ([]EventSet, error) {
	return collectPages(func(page int) ([]EventSet, int, error) {
		resp, err := GetSets(ctx, eventSlug, page)
		if err != nil {
			return nil, 0, err
		}
		s := resp.Event.Sets
		return s.Nodes, s.PageInfo.TotalPages, nil
	})
}

// setsWithGamesPerPage keeps a page of sets with their games under start.gg's 1000 objects
// a request, even if every set on it goes to game 5.
const setsWithGamesPerPage = 20

// AllSetsWithGames returns every set in an event with its games and the characters chosen in them.
func AllSetsWithGames(ctx context.Context, eventID ID) ([]SetWithGames, error) {
	return collectPages(func(page int) ([]SetWithGames, int, error) {
		resp, err := GetEventSetsWithGames(ctx, eventID, page, setsWithGamesPerPage)
		if err != nil {
			return nil, 0, err
		}
		s := resp.Event.Sets
		return s.Nodes, s.PageInfo.TotalPages, nil
	})
}

// AllReportableSets returns every set in an event in call order, with the event's state and entrant count.
func AllReportableSets(ctx context.Context, eventSlug string) (sets []ReportableSet, state ActivityState, entrants int, err error) {
	sets, err = collectPages(func(page int) ([]ReportableSet, int, error) {
		resp, err := GetReportableSets(ctx, eventSlug, page)
		if err != nil {
			return nil, 0, err
		}
		state, entrants = resp.Event.State, resp.Event.NumEntrants
		s := resp.Event.Sets
		return s.Nodes, s.PageInfo.TotalPages, nil
	})
	return sets, state, entrants, err
}

// AllResultSets returns every set in an event with its result, and the event's state.
func AllResultSets(ctx context.Context, eventSlug string) (sets []ResultSet, state ActivityState, err error) {
	sets, err = collectPages(func(page int) ([]ResultSet, int, error) {
		resp, err := GetResultSets(ctx, eventSlug, page)
		if err != nil {
			return nil, 0, err
		}
		state = resp.Event.State
		s := resp.Event.Sets
		return s.Nodes, s.PageInfo.TotalPages, nil
	})
	return sets, state, err
}

// AllSeeds returns the ID and seeds of an event's first phase; the ID is nil if it has no phases.
func AllSeeds(ctx context.Context, eventSlug string) (ID, []Seed, error) {
	var phaseID ID
	seeds, err := collectPages(func(page int) ([]Seed, int, error) {
		resp, err := GetSeedsPaginated(ctx, eventSlug, page)
		if err != nil || len(resp.Event.Phases) == 0 {
			return nil, 0, err
		}
		phase := resp.Event.Phases[0]
		phaseID = phase.Id
		return phase.Seeds.Nodes, phase.Seeds.PageInfo.TotalPages, nil
	})
	return phaseID, seeds, err
}

// AllSetProgressions returns where each set sends its winner and loser in a later phase.
func AllSetProgressions(ctx context.Context, eventSlug string) ([]GetSetProgressionsEventSetsSetConnectionNodesSet, error) {
	return collectPages(func(page int) ([]GetSetProgressionsEventSetsSetConnectionNodesSet, int, error) {
		resp, err := GetSetProgressions(ctx, eventSlug, page)
		if err != nil {
			return nil, 0, err
		}
		s := resp.Event.Sets
		return s.Nodes, s.PageInfo.TotalPages, nil
	})
}

// AllByeSets returns a phase group's sets, byes included. Its query is filtered, so it may be stale.
func AllByeSets(ctx context.Context, phaseGroupID ID) ([]GetByeSetsPhaseGroupSetsSetConnectionNodesSet, error) {
	return collectPages(func(page int) ([]GetByeSetsPhaseGroupSetsSetConnectionNodesSet, int, error) {
		resp, err := GetByeSets(ctx, phaseGroupID, page)
		if err != nil {
			return nil, 0, err
		}
		s := resp.PhaseGroup.Sets
		return s.Nodes, s.PageInfo.TotalPages, nil
	})
}

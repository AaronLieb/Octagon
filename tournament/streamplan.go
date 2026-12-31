package tournament

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"

	"github.com/AaronLieb/octagon/config"
	"github.com/AaronLieb/octagon/startgg"
	"github.com/charmbracelet/log"
)

// streamPlansFile holds stream plans by full tournament slug: "octagon" is a
// different tournament each week.
const streamPlansFile = "stream-plans.json"

var streamPlansMu sync.Mutex

// StreamPlan is a stream a future set goes on once start.gg takes it, which it
// does at the latest when both players are in.
type StreamPlan struct {
	SetID  int    `json:"setId"`
	Stream Stream `json:"stream"`
}

// ErrSetFinished means a set can't be put on a stream because it has been reported.
var ErrSetFinished = errors.New("this set has already been reported")

// StreamPlans returns a tournament's stream plans.
func StreamPlans(tournamentSlug string) ([]StreamPlan, error) {
	streamPlansMu.Lock()
	defer streamPlansMu.Unlock()
	plans, err := readStreamPlans()
	return plans[tournamentSlug], err
}

func readStreamPlans() (map[string][]StreamPlan, error) {
	plans := map[string][]StreamPlan{}
	if err := config.ReadJSON(streamPlansFile, &plans); err != nil {
		return nil, fmt.Errorf("reading stream plans: %w", err)
	}
	return plans, nil
}

// changeStreamPlans saves the plans change returns, or nothing if the file can't be read.
func changeStreamPlans(tournamentSlug string, change func([]StreamPlan) []StreamPlan) error {
	streamPlansMu.Lock()
	defer streamPlansMu.Unlock()
	plans, err := readStreamPlans()
	if err != nil {
		return err
	}
	plans[tournamentSlug] = change(plans[tournamentSlug])
	if len(plans[tournamentSlug]) == 0 {
		delete(plans, tournamentSlug)
	}
	if err := config.WriteJSON(streamPlansFile, plans); err != nil {
		return fmt.Errorf("saving stream plans: %w", err)
	}
	return nil
}

func withoutPlan(setID int) func([]StreamPlan) []StreamPlan {
	return func(plans []StreamPlan) []StreamPlan {
		return slices.DeleteFunc(plans, func(p StreamPlan) bool { return p.SetID == setID })
	}
}

// PlanStream puts a set on a stream, or with the zero Stream takes it off, even
// if it is still waiting on a player. If start.gg refuses, the stream is saved as
// a plan for ApplyStreamPlans, and planned is true.
func PlanStream(ctx context.Context, tournamentSlug string, setID int, stream Stream) (planned bool, err error) {
	resp, err := startgg.GetReportableSet(ctx, setID)
	if err != nil {
		return false, fmt.Errorf("failed to fetch set: %w", err)
	}
	// start.gg answers an unknown ID with a null set, not an error.
	if _, real := resp.Set.Id.(float64); !real {
		return false, ErrSetNotFound
	}
	if resp.Set.State == StateCompleted {
		return false, ErrSetFinished
	}
	if err := changeStreamPlans(tournamentSlug, withoutPlan(setID)); err != nil {
		return false, err
	}
	if stream.ID == 0 && parseStream(resp.Set.Stream).ID == 0 {
		return false, nil
	}
	_, assignErr := startgg.AssignStream(ctx, setID, stream.ID)
	if assignErr == nil {
		return false, nil
	}
	if stream.ID == 0 || hasTwoPlayers(resp.Set) {
		return false, fmt.Errorf("failed to assign stream: %w", assignErr)
	}
	log.Info("start.gg won't put a set on stream yet: planned for when its players are in", "set", setID, "stream", stream.Name, "err", assignErr)
	err = changeStreamPlans(tournamentSlug, func(plans []StreamPlan) []StreamPlan {
		return append(plans, StreamPlan{SetID: setID, Stream: stream})
	})
	return err == nil, err
}

// ApplyStreamPlans puts each planned set that now has both players on its stream,
// and forgets plans for sets that are finished or already on a stream. sets must include
// the finished ones. It returns the plans it applied.
func ApplyStreamPlans(ctx context.Context, tournamentSlug string, sets []Set) ([]StreamPlan, error) {
	plans, err := StreamPlans(tournamentSlug)
	if err != nil || len(plans) == 0 {
		return nil, err
	}
	var applied, done []StreamPlan
	var errs []error
	for _, plan := range plans {
		i := slices.IndexFunc(sets, func(s Set) bool { return s.ID == plan.SetID })
		switch {
		case i < 0:
			continue
		// A set already on a stream was put there since, maybe on start.gg: leave it.
		case sets[i].State == StateCompleted || sets[i].Stream.ID != 0:
			done = append(done, plan)
			continue
		}
		if err := AssignStream(ctx, plan.SetID, plan.Stream.ID); err != nil {
			errs = append(errs, fmt.Errorf("set %d: %w", plan.SetID, err))
			continue
		}
		applied = append(applied, plan)
		done = append(done, plan)
	}
	if len(done) > 0 {
		err := changeStreamPlans(tournamentSlug, func(plans []StreamPlan) []StreamPlan {
			return slices.DeleteFunc(plans, func(p StreamPlan) bool { return slices.Contains(done, p) })
		})
		errs = append(errs, err)
	}
	return applied, errors.Join(errs...)
}

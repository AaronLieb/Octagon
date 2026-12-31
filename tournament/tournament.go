// Package tournament fetches, starts, calls and reports sets on start.gg.
package tournament

import (
	"path"
	"strconv"
	"time"

	"context"
	"errors"
	"fmt"
	startggprod "github.com/AaronLieb/octagon/startgg/prod"
	"slices"
	"strings"

	"github.com/AaronLieb/octagon/brackets"
	"github.com/AaronLieb/octagon/startgg"
	"github.com/charmbracelet/log"
)

// Set states used by start.gg. These are its ActivityState values in order; 5 is
// "invalid".
const (
	StateNotStarted = 1
	StateInProgress = 2
	StateCompleted  = 3
	StateReady      = 4
	StateCalled     = 6
	StateQueued     = 7
)

// ErrSetNotFound means a set doesn't exist or can't be reported on.
var ErrSetNotFound = errors.New("set not found")

// ErrAlreadyStarted means a bracket can't be started because it has been.
var ErrAlreadyStarted = errors.New("this bracket has already been started")

type Set struct {
	ID           int
	Player1      Player
	Player2      Player
	Round        string
	Entrant1     int
	Entrant2     int
	State        int // one of the State constants
	IsRedemption bool
	// Event is the last part of the event's slug, like "redemption-bracket".
	Event string
	// SideBracket names the side bracket the set is in: empty in singles and redemption.
	SideBracket string
	// Pool is the pool or phase the set is in, like "Pool 1" or "Top 16"; empty for one bracket.
	Pool      string
	StartedAt time.Time // zero until the set is started
	Stream    Stream
	// Waiting names the players already in a later set, waiting on this one.
	Waiting []string

	round  int  // start.gg's round number: negative in losers
	winner int  // the winning entrant's ID, once completed
	dq     bool // completed by a DQ
}

type Player struct {
	Name string
	ID   int
}

type GameResult struct {
	Winner   int // 1 or 2
	P1Char   string
	P2Char   string
	P1CharID int
	P2CharID int
	// P1Stocks and P2Stocks are the stocks each player had left at the end,
	// 0 for the loser; both 0 if unknown.
	P1Stocks int
	P2Stocks int
}

// EventSets are an event's reportable sets.
type EventSets struct {
	Sets []Set
	// Building means the event has started, but start.gg is still making its sets.
	Building bool
	// Startable means the event's bracket is laid out with enough players (see
	// MinRedemptionEntrants) but not started, or that the next phase, named by
	// StartablePhase, has its players and hasn't started.
	Startable      bool
	StartablePhase string
	Bracket        []BracketSet
	// Future are the unfinished sets still waiting on a player.
	Future []FutureSet
}

// MinRedemptionEntrants is how many players a redemption bracket needs before
// it is offered to be started. With fewer, it usually isn't run.
const MinRedemptionEntrants = 4

// FetchReportableSets returns the sets in an event that have two known players
// and haven't finished, plus the finished ones if includeCompleted is set.
func FetchReportableSets(ctx context.Context, eventSlug string, includeCompleted bool) ([]Set, error) {
	sets, err := FetchEventSets(ctx, eventSlug, includeCompleted)
	return sets.Sets, err
}

// FetchEventSets is FetchReportableSets, also saying whether start.gg is still making the sets.
func FetchEventSets(ctx context.Context, eventSlug string, includeCompleted bool) (EventSets, error) {
	states := []int{StateNotStarted, StateInProgress, StateReady, StateCalled, StateQueued}
	if includeCompleted {
		states = append(states, StateCompleted)
	}

	nodes, state, entrants, err := startgg.AllReportableSets(ctx, eventSlug)
	if err != nil {
		return EventSets{}, fmt.Errorf("failed to fetch sets: %w", err)
	}

	isRedemption := strings.Contains(eventSlug, startgg.EventRedemptionBracket)

	waiting := waitingPlayers(nodes)
	pool := poolLabels(nodes)
	round := roundLabels(nodes)
	var sets []Set
	for _, node := range nodes {
		if !slices.Contains(states, node.State) {
			continue
		}
		if set, ok := parseSet(node); ok {
			set.IsRedemption = isRedemption
			set.Event = path.Base(eventSlug)
			set.Pool = pool(node)
			set.Round = round(node)
			set.Waiting = waiting[setKey(set.ID)]
			sets = append(sets, set)
		}
	}
	SortForCalling(sets)
	future := futureSets(nodes, pool, round)
	for i := range future {
		future[i].IsRedemption = isRedemption
		future[i].Event = path.Base(eventSlug)
	}

	// Once the pools are over, the next phase's sets have players but keep preview IDs until it starts.
	next := ""
	if state == startgg.ActivityStateActive {
		for _, node := range nodes {
			if _, made := node.Id.(float64); !made && hasTwoPlayers(node) {
				next = node.PhaseGroup.Phase.Name
				break
			}
		}
	}

	log.Debug("Found reportable sets", "event", eventSlug, "n", len(sets), "skipped", len(nodes)-len(sets), "state", state)
	return EventSets{
		Sets: sets,
		// start.gg takes up to a minute to make the sets of a started bracket.
		Building: state == startgg.ActivityStateActive && len(nodes) == 0,
		// start.gg lays out some brackets before anyone is in them, so a set with two
		// players is needed for there to be anything to call once started.
		Startable: state == startgg.ActivityStateCreated && slices.ContainsFunc(nodes, hasTwoPlayers) &&
			(!isRedemption || entrants >= MinRedemptionEntrants) || next != "",
		StartablePhase: next,
		Bracket:        bracketSets(nodes, pool, round),
		Future:         future,
	}, nil
}

// poolLabels labels a set "Pool 1" in a phase split into pools, by its phase's
// name ("Top 16") otherwise, and not at all in an event of one bracket.
func poolLabels(nodes []startgg.ReportableSet) func(startgg.ReportableSet) string {
	groups := map[string]map[string]bool{} // phase → its pools
	count := 0
	for _, node := range nodes {
		phase, id := node.PhaseGroup.Phase.Name, node.PhaseGroup.DisplayIdentifier
		if groups[phase] == nil {
			groups[phase] = map[string]bool{}
		}
		if !groups[phase][id] {
			groups[phase][id] = true
			count++
		}
	}
	return func(node startgg.ReportableSet) string {
		phase := node.PhaseGroup.Phase.Name
		switch {
		case count < 2:
			return ""
		case len(groups[phase]) > 1:
			return "Pool " + node.PhaseGroup.DisplayIdentifier
		}
		return phase
	}
}

func hasTwoPlayers(node startgg.ReportableSet) bool {
	return len(node.Slots) == 2 && len(node.Slots[0].Entrant.Participants) > 0 && len(node.Slots[1].Entrant.Participants) > 0
}

// StartBracket starts an event's bracket without calling a set or publishing it,
// through startggprod's login. With phase empty it starts the first phase only if the
// event hasn't started, so a late click on an old page can't start the Top 16;
// otherwise it starts the named phase.
func StartBracket(ctx context.Context, eventSlug, phase string) error {
	resp, err := startgg.GetEventPhaseGroups(ctx, eventSlug)
	if err != nil {
		return fmt.Errorf("failed to read the bracket: %w", err)
	}
	phases := resp.Event.Phases
	if len(phases) == 0 {
		return fmt.Errorf("%s has no bracket on start.gg", eventSlug)
	}
	created := resp.Event.State == startgg.ActivityStateCreated
	i := 0
	switch {
	case phase == "" && !created:
		return ErrAlreadyStarted
	case phase != "":
		i = slices.IndexFunc(phases, func(p startgg.GetEventPhaseGroupsEventPhasesPhase) bool { return p.Name == phase })
		if i < 0 {
			return fmt.Errorf("%s has no phase named %q", eventSlug, phase)
		}
		if created {
			return fmt.Errorf("start the bracket before %s", phase)
		}
	}
	started := 0
	for _, group := range phases[i].PhaseGroups.Nodes {
		if group.State != StateNotStarted {
			continue
		}
		id, err := strconv.Atoi(startgg.ToString(group.Id))
		if err != nil {
			return fmt.Errorf("unexpected pool ID %v", group.Id)
		}
		if err := startggprod.StartPhaseGroup(ctx, id); err != nil {
			return err
		}
		started++
	}
	if started == 0 {
		return ErrAlreadyStarted
	}
	log.Info("Started bracket", "event", eventSlug, "phase", phases[i].Name, "pools", started)
	return nil
}

// FetchSet returns the current state of one set. IsRedemption is not filled in.
func FetchSet(ctx context.Context, setID int) (Set, error) {
	resp, err := startgg.GetReportableSet(ctx, setID)
	if err != nil {
		return Set{}, fmt.Errorf("failed to fetch set: %w", err)
	}
	// start.gg answers an unknown ID with a null set, not an error.
	set, ok := parseSet(resp.Set)
	if !ok {
		return Set{}, ErrSetNotFound
	}
	return set, nil
}

// parseSet converts a start.gg set, reporting false if it can't be reported on:
// it is missing a player, or has a preview ID because the bracket hasn't started.
func parseSet(node startgg.ReportableSet) (Set, bool) {
	if len(node.Slots) != 2 {
		return Set{}, false
	}
	e1, e2 := node.Slots[0].Entrant, node.Slots[1].Entrant
	if len(e1.Participants) == 0 || len(e2.Participants) == 0 {
		return Set{}, false
	}
	p1, p2 := e1.Participants[0].Player, e2.Participants[0].Player

	var ids [5]int
	for i, id := range []startgg.ID{node.Id, e1.Id, e2.Id, p1.Id, p2.Id} {
		f, ok := id.(float64)
		if !ok {
			log.Debug("Skipping set with a non-numeric ID", "set", node.Id, "id", id)
			return Set{}, false
		}
		ids[i] = int(f)
	}

	return Set{
		ID:        ids[0],
		Entrant1:  ids[1],
		Entrant2:  ids[2],
		Player1:   Player{Name: p1.GamerTag, ID: ids[3]},
		Player2:   Player{Name: p2.GamerTag, ID: ids[4]},
		Round:     brackets.RoundLabel(node.FullRoundText, node.Round),
		State:     node.State,
		StartedAt: unixTime(node.StartedAt),
		round:     node.Round,
		winner:    node.WinnerId,
		dq:        node.DisplayScore == "DQ",
		Stream:    parseStream(node.Stream),
	}, true
}

func parseStream(s startgg.ReportableSetStreamStreams) Stream {
	id, err := strconv.Atoi(startgg.ToString(s.Id))
	if err != nil || id == 0 {
		return Stream{}
	}
	return Stream{ID: id, Name: s.StreamName}
}

// unixTime reads a start.gg timestamp, in seconds.
func unixTime(ts any) time.Time {
	if seconds, ok := ts.(float64); ok && seconds > 0 {
		return time.Unix(int64(seconds), 0)
	}
	return time.Time{}
}

func countWins(gameResults []GameResult) (p1Wins, p2Wins int) {
	for _, result := range gameResults {
		switch result.Winner {
		case 1:
			p1Wins++
		case 2:
			p2Wins++
		}
	}
	return p1Wins, p2Wins
}

// ValidateSetScore checks that the games add up to a finished best-of-3 or
// best-of-5. Results with no winner are ignored.
func ValidateSetScore(gameResults []GameResult) error {
	p1Wins, p2Wins := countWins(gameResults)
	winner, loser := max(p1Wins, p2Wins), min(p1Wins, p2Wins)
	if (winner != 2 && winner != 3) || loser >= winner {
		return errors.New("invalid score: must be best-of-3 (2-0, 2-1) or best-of-5 (3-0, 3-1, 3-2)")
	}
	// The set ends when its winner wins their last game, so no game comes after
	// it: WWL or WWWLL can't happen.
	setWinner := 1
	if p2Wins > p1Wins {
		setWinner = 2
	}
	for _, result := range slices.Backward(gameResults) {
		if result.Winner == 0 {
			continue // unplayed
		}
		if result.Winner != setWinner {
			return errors.New("invalid score: the set's winner must win the last game, as the set was over once they won")
		}
		break
	}
	return nil
}

// ReportSet reports a set's result to start.gg. A completed set with the same
// winner only has its games replaced, which leaves the sets after it alone.
// Otherwise a completed set is reset first, with the later sets its players
// went on to if resetLater: see ResetSet.
func ReportSet(ctx context.Context, set Set, gameResults []GameResult, resetLater bool) error {
	// Validate before resetting, so a bad score can't wipe an existing result.
	if err := ValidateSetScore(gameResults); err != nil {
		return err
	}

	winnerID := set.Entrant2
	if p1Wins, p2Wins := countWins(gameResults); p1Wins > p2Wins {
		winnerID = set.Entrant1
	}

	if set.State == StateCompleted && !set.dq && set.winner != 0 && set.winner == winnerID {
		if _, err := startgg.UpdateSetGames(ctx, set.ID, winnerID, gameData(set, gameResults)); err != nil {
			return fmt.Errorf("failed to update set: %w", err)
		}
		return nil
	}
	if err := resetIfCompleted(ctx, set, resetLater); err != nil {
		return err
	}

	if _, err := startgg.ReportSet(ctx, set.ID, winnerID, gameData(set, gameResults)); err != nil {
		return fmt.Errorf("failed to report set: %w", err)
	}
	return nil
}

// ReportDQ reports that a player, 1 or 2, was disqualified from a set, so the other
// one wins it. A completed set is reset first, as in ReportSet.
func ReportDQ(ctx context.Context, set Set, player int, resetLater bool) error {
	var winnerID int
	switch player {
	case 1:
		winnerID = set.Entrant2
	case 2:
		winnerID = set.Entrant1
	default:
		return fmt.Errorf("can't disqualify player %d: must be 1 or 2", player)
	}
	if err := resetIfCompleted(ctx, set, resetLater); err != nil {
		return err
	}
	if _, err := startgg.ReportDQ(ctx, set.ID, winnerID); err != nil {
		return fmt.Errorf("failed to report DQ: %w", err)
	}
	return nil
}

// StartSet marks a set as in progress on start.gg, which is how a TO calls it.
func StartSet(ctx context.Context, setID int) error {
	if _, err := startgg.StartSet(ctx, setID); err != nil {
		return fmt.Errorf("failed to start set: %w", err)
	}
	return nil
}

func resetIfCompleted(ctx context.Context, set Set, resetLater bool) error {
	if set.State != StateCompleted {
		return nil
	}
	log.Infof("Set %d is already completed, resetting before reporting", set.ID)
	return ResetSet(ctx, set.ID, resetLater)
}

func gameData(set Set, gameResults []GameResult) []startgg.BracketSetGameDataInput {
	var games []startgg.BracketSetGameDataInput
	for i, result := range gameResults {
		if result.Winner == 0 {
			continue
		}

		winnerID := set.Entrant2
		if result.Winner == 1 {
			winnerID = set.Entrant1
		}

		var selections []startgg.BracketSetGameSelectionInput
		if result.P1CharID != 0 {
			selections = append(selections, startgg.BracketSetGameSelectionInput{EntrantId: set.Entrant1, CharacterId: result.P1CharID})
		}
		if result.P2CharID != 0 {
			selections = append(selections, startgg.BracketSetGameSelectionInput{EntrantId: set.Entrant2, CharacterId: result.P2CharID})
		}

		games = append(games, startgg.BracketSetGameDataInput{
			GameNum:       i + 1,
			WinnerId:      winnerID,
			Entrant1Score: result.P1Stocks,
			Entrant2Score: result.P2Stocks,
			Selections:    selections,
		})
	}
	return games
}

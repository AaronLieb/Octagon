package tournament

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/AaronLieb/octagon/brackets"
	"github.com/AaronLieb/octagon/startgg"
	"github.com/charmbracelet/log"
)

// BracketSet is one set of a bracket as start.gg lays it out, for drawing the
// bracket: whether or not it has players yet, and whether or not it's done.
type BracketSet struct {
	// ID is start.gg's: a number, or like "preview_123_1" until its phase starts.
	ID string
	// SetID is the number, once the set can be reported: both players are in.
	SetID     int
	Round     int    // start.gg's round number: negative in losers
	RoundText string // short, like "WR1" or "GF": see brackets.RoundLabel
	Phase     string // like "Bracket" or "Top 16"
	// Pool is "Pool 1" in a phase with pools, and otherwise empty.
	Pool      string
	State     int // one of the State constants
	Winner    int // 1 or 2, once someone has won
	Scores    [2]string
	StartedAt time.Time
	Stream    Stream
	Slots     [2]BracketSlot
}

// BracketSlot is one side of a BracketSet.
type BracketSlot struct {
	Player  Player // the zero Player until known
	Entrant int
	// Seed is the player's seed in the event's first phase: 0 until known.
	Seed int
	// From is the set whose winner, or loser, plays here.
	From string
	// SeedID names the seed whose player plays here, in a later phase like a
	// Top 16; FromPool is then where that player comes from, like "Pool 1".
	SeedID   string
	FromPool string
	// FromSet is the earlier phase's set whose winner, or loser if FromLoser,
	// plays here, as start.gg has it: through a seed, or a bye it doesn't list.
	FromSet   string
	FromLoser bool
}

// bracketSets reads every set of an event, for drawing its bracket.
func bracketSets(nodes []startgg.ReportableSet, pool func(startgg.ReportableSet) string, round func(startgg.ReportableSet) string) []BracketSet {
	out := make([]BracketSet, 0, len(nodes))
	for _, node := range nodes {
		set := BracketSet{
			ID:        startgg.ToString(node.Id),
			Round:     node.Round,
			RoundText: round(node),
			Phase:     node.PhaseGroup.Phase.Name,
			State:     node.State,
			StartedAt: unixTime(node.StartedAt),
			Stream:    parseStream(node.Stream),
		}
		if pool(node) != "" && pool(node) != set.Phase {
			set.Pool = pool(node)
		}
		if parsed, ok := parseSet(node); ok {
			set.SetID = parsed.ID
		}
		tags := [2]string{}
		for i, slot := range node.Slots {
			if i > 1 {
				break
			}
			s := &set.Slots[i]
			switch slot.PrereqType {
			case "set":
				s.From = slot.PrereqId
			case "seed":
				s.SeedID = slot.PrereqId
			}
			if id, ok := slot.Entrant.Id.(float64); ok {
				s.Entrant = int(id)
			}
			if len(slot.Entrant.Participants) > 0 {
				p := slot.Entrant.Participants[0].Player
				id, _ := p.Id.(float64)
				s.Player = Player{Name: p.GamerTag, ID: int(id)}
				tags[i] = p.GamerTag
			}
			if node.WinnerId != 0 && s.Entrant == node.WinnerId {
				set.Winner = i + 1
			}
		}
		if node.State == StateCompleted {
			set.Scores = parseScores(node.DisplayScore, tags)
		}
		out = append(out, set)
	}
	return out
}

var scorePattern = regexp.MustCompile(`^(.+) (-?\d+|DQ|W|L) - (.+) (-?\d+|DQ|W|L)$`)

// parseScores reads each player's score from start.gg's displayScore, like
// "TS | JDV 3 - Cid 0", which has sponsor prefixes, so isn't shown as it is.
// It names the players in either order, so they are matched by tag. Without
// a score, as when a set was reported with only a winner, it returns none.
func parseScores(display string, tags [2]string) [2]string {
	m := scorePattern.FindStringSubmatch(display)
	if m == nil {
		return [2]string{}
	}
	// A name is the tag, or the tag after a sponsor prefix ("TS | JDV").
	named := func(name, tag string) bool {
		return tag != "" && (name == tag || strings.HasSuffix(name, " "+tag))
	}
	// The second player is named first, unless the names fit either way round
	// and the first player's fits first. One tag can end another (Bob, TBob).
	a, b := tags[0], tags[1]
	if named(m[1], b) && !(named(m[1], a) && named(m[3], b)) && (!named(m[3], b) || named(m[3], a)) {
		return [2]string{m[4], m[2]}
	}
	return [2]string{m[2], m[4]}
}

// Seeds are an event's seeds, for its bracket: everyone's seed in the first
// phase, and where the players of a later phase come from.
type Seeds struct {
	byEntrant map[int]int       // entrant → seed in the first phase
	fromPool  map[string]string // seed ID → the pool its player comes from
	feeds     map[string]feed   // seed ID, or bye set ID → the set its player comes from
}

// feed is the set a later phase's slot takes its player from.
type feed struct {
	set   string
	loser bool
}

// FetchSeeds reads an event's seeds from start.gg. A phase's first 100 are
// read, more than an Octagon has ever had.
func FetchSeeds(ctx context.Context, eventSlug string) (Seeds, error) {
	resp, err := startgg.GetEventSeeds(ctx, eventSlug)
	if err != nil {
		return Seeds{}, fmt.Errorf("failed to fetch seeds: %w", err)
	}
	seeds := Seeds{byEntrant: map[int]int{}, fromPool: map[string]string{}, feeds: map[string]feed{}}
	phases := resp.Event.Phases
	first := -1
	for i, phase := range phases {
		if first < 0 || phase.PhaseOrder < phases[first].PhaseOrder {
			first = i
		}
	}
	// A pool's name, by its ID, from the phases split into pools.
	pools := map[string]string{}
	for _, phase := range phases {
		groups := map[string]string{}
		for _, seed := range phase.Seeds.Nodes {
			groups[startgg.ToString(seed.PhaseGroup.Id)] = seed.PhaseGroup.DisplayIdentifier
		}
		for id, name := range groups {
			if len(groups) > 1 {
				pools[id] = "Pool " + name
			} else {
				pools[id] = phase.Name
			}
		}
	}
	for i, phase := range phases {
		if len(phase.Seeds.Nodes) == 100 {
			log.Warn("Only the first 100 seeds of a phase are read", "event", eventSlug, "phase", phase.Name)
		}
		for _, seed := range phase.Seeds.Nodes {
			if i == first {
				if id, ok := seed.Entrant.Id.(float64); ok {
					seeds.byEntrant[int(id)] = seed.SeedNum
				}
			}
			if origin := seed.ProgressionSource.OriginPhaseGroup.Id; origin != nil {
				seeds.fromPool[startgg.ToString(seed.Id)] = pools[startgg.ToString(origin)]
			}
		}
	}
	if len(phases) > 1 {
		// Exactly which set each later slot takes its player from. Without it the
		// bracket view guesses, by seed.
		if err := seeds.readFeeds(ctx, eventSlug, phases[first].Name); err != nil {
			log.Warn("Couldn't read where the pools' players go", "event", eventSlug, "err", err)
		}
	}
	return seeds, nil
}

// Stale reports whether a later phase's slot takes its player from a set
// start.gg doesn't list (a bye) that these seeds don't know: they were read
// before the phase started, when its bye sets had other IDs.
func (s Seeds) Stale(sets []BracketSet) bool {
	if len(s.feeds) == 0 {
		return false
	}
	listed := make(map[string]bool, len(sets))
	for _, set := range sets {
		listed[set.ID] = true
	}
	for _, set := range sets {
		if set.Pool != "" {
			continue
		}
		for _, slot := range set.Slots {
			if _, known := s.feeds[slot.From]; slot.From != "" && !listed[slot.From] && !known {
				return true
			}
		}
	}
	return false
}

// readFeeds reads where each set of an earlier phase sends its winner and
// loser in a later one, like a pool's to a Top 16: into a seed, which a set
// takes, or a bye set start.gg leaves out of its lists, which a set takes from.
// On #200, half of the Top 16's first losers sets were guessed wrong without it.
func (s Seeds) readFeeds(ctx context.Context, eventSlug, firstPhase string) error {
	progressions, err := startgg.AllSetProgressions(ctx, eventSlug)
	if err != nil {
		return fmt.Errorf("progressions: %w", err)
	}
	for _, set := range progressions {
		id := startgg.ToString(set.Id)
		if seed := set.WinnerProgressionSeed.Id; seed != nil {
			s.feeds[startgg.ToString(seed)] = feed{set: id}
		}
		if seed := set.LoserProgressionSeed.Id; seed != nil {
			s.feeds[startgg.ToString(seed)] = feed{set: id, loser: true}
		}
	}
	groups, err := startgg.GetEventPhaseGroups(ctx, eventSlug)
	if err != nil {
		return fmt.Errorf("phase groups: %w", err)
	}
	for _, phase := range groups.Event.Phases {
		if phase.Name == firstPhase {
			continue
		}
		for _, group := range phase.PhaseGroups.Nodes {
			sets, err := startgg.AllByeSets(ctx, group.Id)
			if err != nil {
				return fmt.Errorf("byes of %s: %w", phase.Name, err)
			}
			for _, set := range sets {
				// Only a bye set: a seed against a bye. A Top 16's first winners
				// sets hold two seeds, and are listed: the sets after them take
				// their winners, not the pools'.
				if !slices.ContainsFunc(set.Slots, func(slot startgg.GetByeSetsPhaseGroupSetsSetConnectionNodesSetSlotsSetSlot) bool {
					return slot.PrereqType == "bye"
				}) {
					continue
				}
				for _, slot := range set.Slots {
					if f, ok := s.feeds[slot.PrereqId]; ok && slot.PrereqType == "seed" {
						s.feeds[startgg.ToString(set.Id)] = f
					}
				}
			}
		}
	}
	return nil
}

// Apply returns the sets with each player's seed, and where each slot of a
// later phase takes its player from.
func (s Seeds) Apply(sets []BracketSet) []BracketSet {
	out := make([]BracketSet, len(sets))
	for i, set := range sets {
		for j := range set.Slots {
			slot := &set.Slots[j]
			if slot.Entrant != 0 {
				slot.Seed = s.byEntrant[slot.Entrant]
			}
			if slot.SeedID != "" {
				slot.FromPool = s.fromPool[slot.SeedID]
			}
			for _, key := range []string{slot.SeedID, slot.From} {
				if f, ok := s.feeds[key]; ok && key != "" {
					slot.FromSet, slot.FromLoser = f.set, f.loser
				}
			}
		}
		out[i] = set
	}
	return out
}

var losersRound = regexp.MustCompile(`^LR(\d+)$`)

// roundLabels returns a set's round, like "WR1" or "LR2": brackets.RoundLabel,
// except where start.gg leaves out a bracket's first losers round. A top
// bracket's losers side starts with sets of a player and a bye, which
// start.gg doesn't list, and it names the round after them "Losers Round 1".
// A round is missing before one with a set whose players both come from sets
// that aren't listed.
func roundLabels(nodes []startgg.ReportableSet) func(startgg.ReportableSet) string {
	listed := map[string]bool{}
	for _, node := range nodes {
		listed[startgg.ToString(node.Id)] = true
	}
	group := func(node startgg.ReportableSet) string {
		return node.PhaseGroup.Phase.Name + "/" + node.PhaseGroup.DisplayIdentifier
	}
	first := map[string]int{} // group → its first listed losers round, like -3
	for _, node := range nodes {
		if r, g := node.Round, group(node); r < 0 && (first[g] == 0 || r > first[g]) {
			first[g] = r
		}
	}
	missing := map[string]bool{}
	for _, node := range nodes {
		if node.Round == 0 || node.Round != first[group(node)] || len(node.Slots) == 0 {
			continue
		}
		hidden := true
		for _, slot := range node.Slots {
			if slot.PrereqType != "set" || slot.PrereqId == "" || listed[slot.PrereqId] {
				hidden = false
			}
		}
		if hidden {
			missing[group(node)] = true
		}
	}
	// Those sets hold players who start in losers, like a Top 16's seeds 9-16,
	// only if every winners set's loser goes to a listed set. Otherwise they
	// are first-round losers with a bye, and start.gg's Losers Round 1 is the
	// first round (#191's redemption).
	taken := map[string]bool{}    // sets whose loser a listed losers set takes
	advances := map[string]bool{} // winners sets whose winner a winners set takes
	for _, node := range nodes {
		// Grand finals reset takes both players from grand finals, whose
		// loser goes nowhere else.
		if len(node.Slots) == 2 && node.Slots[0].PrereqId == node.Slots[1].PrereqId {
			continue
		}
		for _, slot := range node.Slots {
			if slot.PrereqType != "set" {
				continue
			}
			if node.Round < 0 {
				taken[slot.PrereqId] = true
			} else {
				advances[slot.PrereqId] = true
			}
		}
	}
	for _, node := range nodes {
		id := startgg.ToString(node.Id)
		if node.Round > 0 && advances[id] && !taken[id] {
			delete(missing, group(node))
		}
	}
	// A pool's last rounds aren't the bracket's: start.gg names a pool's last
	// winners round "Winners Quarter-Final", like the Top 16's first. Rounds
	// of a phase with pools are numbered instead.
	pools := map[string]map[string]bool{} // phase → its pools
	for _, node := range nodes {
		phase := node.PhaseGroup.Phase.Name
		if pools[phase] == nil {
			pools[phase] = map[string]bool{}
		}
		pools[phase][node.PhaseGroup.DisplayIdentifier] = true
	}
	return func(node startgg.ReportableSet) string {
		label := brackets.RoundLabel(node.FullRoundText, node.Round)
		g := group(node)
		if len(pools[node.PhaseGroup.Phase.Name]) > 1 && !losersRound.MatchString(label) && node.Round != 0 {
			if node.Round > 0 {
				return "WR" + strconv.Itoa(node.Round)
			}
			label = "LR" + strconv.Itoa(first[g]-node.Round+1)
		}
		if m := losersRound.FindStringSubmatch(label); m != nil && missing[g] {
			n, _ := strconv.Atoi(m[1])
			return "LR" + strconv.Itoa(n+1)
		}
		return label
	}
}

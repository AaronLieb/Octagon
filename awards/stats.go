package awards

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Set times outside these are left out: a set reported without being started
// takes no time, and one left open after it ended takes hours.
const (
	shortestSet = 3 * time.Minute
	longestSet  = 60 * time.Minute
)

// setLength is how long a set took, and whether that can be believed.
func setLength(s Set) (time.Duration, bool) {
	if s.StartedAt.IsZero() || s.CompletedAt.IsZero() {
		return 0, false
	}
	d := s.CompletedAt.Sub(s.StartedAt)
	return d, d >= shortestSet && d <= longestSet
}

// Options are the rules for the awards.
type Options struct {
	// MinAttended is how many Octagons a player needs for every award but attendance.
	MinAttended int
	// MinBo5Sets is how many best-of-5 sets a player needs for the game 5 award.
	MinBo5Sets int
	// MinCharacterSets is how many sets a character must be played in to count.
	MinCharacterSets int
	// MaxRivalWinRate is the most sets either player of a rivalry may have won.
	MaxRivalWinRate float64
	// MinDeciders is how many deciding games a player needs for the clutch award.
	MinDeciders int
	// MinTimedSets is how many timed best-of-5 sets a player needs for the
	// longest sets award.
	MinTimedSets int
	// MinComebackSets is how many sets a player needs to have been behind in
	// for the comeback award.
	MinComebackSets int
	// MinImprovedAttended is how many Octagons a player needs for most improved,
	// and ImprovedWindow how many of their first and last are compared.
	MinImprovedAttended, ImprovedWindow int
	// Resolve maps a player's alternate account to their main one.
	Resolve func(playerID string) string
}

// DefaultOptions are the rules for Octagon #200.
var DefaultOptions = Options{
	MinAttended: 10, MinBo5Sets: 5, MinCharacterSets: 2, MaxRivalWinRate: 0.7,
	MinDeciders: 10, MinComebackSets: 10, MinTimedSets: 10, MinImprovedAttended: 15, ImprovedWindow: 10,
}

// Player is what a player did over the Octagons.
type Player struct {
	ID  string
	Tag string // the latest one they used
	// Attended is how many Octagons they played a set at.
	Attended int
	// Bo5Sets and Game5s are their best-of-5 sets, and how many went to game 5.
	Bo5Sets, Game5s int
	// CharacterSets is how many sets they played each character in, by character ID.
	CharacterSets map[int]int
	// Behind is the sets they were one game from losing at the start: they lost
	// game 1 of a best-of-3, or games 1 and 2 of a best-of-5. Comebacks are the
	// ones they won anyway.
	Comebacks, Behind int
	// DecidersWon of Deciders: the last possible game of a set, like game 5 of a best-of-5.
	Deciders, DecidersWon int
	// TimedBo5s are their best-of-5 sets with believable times, which took
	// Bo5Time in all.
	TimedBo5s int
	Bo5Time   time.Duration
	// Nights are the Octagons they played at, oldest first.
	Nights []Night
	// BestLosersRun is the most losers bracket sets they won in one bracket.
	BestLosersRun LosersRun
}

// Night is how a player did at one Octagon.
type Night struct {
	Octagon    int
	Wins, Sets int
}

// LosersRun is a player's losers bracket sets won in one bracket.
type LosersRun struct {
	Wins    int
	Octagon int
	Kind    Kind
}

// Game5Rate is the share of their best-of-5 sets that went to game 5.
func (p *Player) Game5Rate() float64 {
	if p.Bo5Sets == 0 {
		return 0
	}
	return float64(p.Game5s) / float64(p.Bo5Sets)
}

// Characters returns the characters they played in at least min sets, most played first.
func (p *Player) Characters(min int) []int {
	var out []int
	for c, n := range p.CharacterSets {
		if n >= min {
			out = append(out, c)
		}
	}
	slices.SortFunc(out, func(a, b int) int {
		return cmp.Or(cmp.Compare(p.CharacterSets[b], p.CharacterSets[a]), cmp.Compare(a, b))
	})
	return out
}

// Rivalry is every set two players played against each other.
type Rivalry struct {
	Players [2]*Player
	Sets    int
	Games   int
	Wins    [2]int // sets won by each
}

// Stats is everything the awards are worked out from.
type Stats struct {
	Options     Options
	Tournaments int
	Players     map[string]*Player
	rivalries   map[[2]string]*Rivalry
}

// Compute works out the statistics from downloaded Octagons, oldest first.
func Compute(tournaments []Tournament, opts Options) *Stats {
	if opts.Resolve == nil {
		opts.Resolve = func(id string) string { return id }
	}
	st := &Stats{Options: opts, Tournaments: len(tournaments), Players: map[string]*Player{}, rivalries: map[[2]string]*Rivalry{}}
	for _, t := range tournaments {
		nights := map[string]*Night{}
		for _, e := range t.Events {
			losers := map[string]int{}
			for _, s := range e.Sets {
				st.addSet(s, nights, losers)
			}
			for id, wins := range losers {
				if p := st.Players[id]; wins > p.BestLosersRun.Wins {
					p.BestLosersRun = LosersRun{Wins: wins, Octagon: t.Number, Kind: e.Kind}
				}
			}
		}
		for id, night := range nights {
			p := st.Players[id]
			p.Attended++
			night.Octagon = t.Number
			p.Nights = append(p.Nights, *night)
		}
	}
	return st
}

func (st *Stats) player(e Entrant) *Player {
	id := st.Options.Resolve(e.PlayerID)
	p, ok := st.Players[id]
	if !ok {
		p = &Player{ID: id, CharacterSets: map[int]int{}}
		st.Players[id] = p
	}
	if e.Tag != "" {
		p.Tag = e.Tag
	}
	return p
}

// addSet counts a set. nights collects how players did at its Octagon, and
// losers the losers bracket sets they won in its bracket.
func (st *Stats) addSet(s Set, nights map[string]*Night, losers map[string]int) {
	if s.State != 3 || len(s.Entrants) != 2 || s.Entrants[0].PlayerID == "" || s.Entrants[1].PlayerID == "" {
		return
	}
	a, b, ok := scores(s)
	if !ok {
		return // a DQ, or a score that can't be read
	}
	players := [2]*Player{st.player(s.Entrants[0]), st.player(s.Entrants[1])}
	if players[0] == players[1] {
		return
	}
	won := 0
	if s.Entrants[1].ID == s.Winner {
		won = 1
	}
	for i, p := range players {
		n, ok := nights[p.ID]
		if !ok {
			n = &Night{}
			nights[p.ID] = n
		}
		n.Sets++
		if i == won {
			n.Wins++
		}
	}
	// start.gg numbers losers rounds below zero.
	if s.Round < 0 {
		losers[players[won].ID]++
	}
	st.addGames(s, players, won, a+b, bestOf(a, b))

	if bestOf(a, b) == 5 {
		length, timed := setLength(s)
		for _, p := range players {
			p.Bo5Sets++
			if a+b == 5 {
				p.Game5s++
			}
			if timed {
				p.TimedBo5s++
				p.Bo5Time += length
			}
		}
	}

	for i, e := range s.Entrants {
		played := map[int]bool{}
		for _, g := range s.Games {
			if c, ok := g.Characters[e.ID]; ok && c != random {
				played[c] = true
			}
		}
		for c := range played {
			players[i].CharacterSets[c]++
		}
	}

	key := [2]string{players[0].ID, players[1].ID}
	order := [2]int{0, 1}
	if key[0] > key[1] {
		key, order = [2]string{key[1], key[0]}, [2]int{1, 0}
	}
	r, ok := st.rivalries[key]
	if !ok {
		r = &Rivalry{Players: [2]*Player{players[order[0]], players[order[1]]}}
		st.rivalries[key] = r
	}
	r.Sets++
	r.Games += a + b
	for i, e := range s.Entrants {
		if e.ID == s.Winner {
			r.Wins[slices.Index(order[:], i)]++
		}
	}
}

// scores returns the games each entrant won, in entrant order where it's
// known. It reports false for a DQ.
func scores(s Set) (a, b int, ok bool) {
	if strings.Contains(strings.ToUpper(s.Score), "DQ") {
		return 0, 0, false
	}
	if len(s.Games) > 0 && !slices.ContainsFunc(s.Games, func(g Game) bool { return g.Winner == "" }) {
		for _, g := range s.Games {
			switch g.Winner {
			case s.Entrants[0].ID:
				a++
			case s.Entrants[1].ID:
				b++
			}
		}
		if a+b == len(s.Games) {
			return a, b, true
		}
	}
	return parseScore(s.Score)
}

// parseScore reads a score like "Alice 3 - TS | Bob 2". Tags may contain
// " - " and numbers, so it finds the one split where both sides end in a number.
func parseScore(score string) (a, b int, ok bool) {
	found := false
	for i := 0; ; {
		j := strings.Index(score[i:], " - ")
		if j < 0 {
			break
		}
		left, right := score[:i+j], score[i+j+3:]
		x, okx := lastNumber(left)
		y, oky := lastNumber(right)
		if okx && oky {
			if found {
				return 0, 0, false // ambiguous
			}
			a, b, found = x, y, true
		}
		i += j + 3
	}
	if !found || a < 0 || b < 0 {
		return 0, 0, false
	}
	return a, b, true
}

func lastNumber(s string) (int, bool) {
	i := strings.LastIndex(s, " ")
	if i < 0 {
		return 0, false
	}
	n, err := strconv.Atoi(s[i+1:])
	return n, err == nil
}

// bestOf is 3 or 5, from the games the winner needed, or 0 if the score
// doesn't say. start.gg's totalGames can't be used: it is 5 for every set.
func bestOf(a, b int) int {
	switch max(a, b) {
	case 3:
		return 5
	case 2:
		return 3
	}
	return 0
}

// random is start.gg's "character" for picking at random: not a character played.
const random = 1746

func (st *Stats) eligible(p *Player) bool {
	return p.Attended >= st.Options.MinAttended
}

func byTag(a, b *Player) int {
	return cmp.Compare(strings.ToLower(a.Tag), strings.ToLower(b.Tag))
}

// MostAttended returns every player, most Octagons first.
func (st *Stats) MostAttended() []*Player {
	out := make([]*Player, 0, len(st.Players))
	for _, p := range st.Players {
		out = append(out, p)
	}
	slices.SortFunc(out, func(a, b *Player) int {
		return cmp.Or(cmp.Compare(b.Attended, a.Attended), byTag(a, b))
	})
	return out
}

// HighestGame5Rate returns eligible players with enough best-of-5 sets, the
// highest share of them going to game 5 first.
func (st *Stats) HighestGame5Rate() []*Player {
	var out []*Player
	for _, p := range st.Players {
		if st.eligible(p) && p.Bo5Sets >= st.Options.MinBo5Sets {
			out = append(out, p)
		}
	}
	slices.SortFunc(out, func(a, b *Player) int {
		return cmp.Or(cmp.Compare(b.Game5Rate(), a.Game5Rate()), cmp.Compare(b.Bo5Sets, a.Bo5Sets), byTag(a, b))
	})
	return out
}

// MostCharacters returns eligible players, the most characters played first.
func (st *Stats) MostCharacters() []*Player {
	var out []*Player
	min := st.Options.MinCharacterSets
	for _, p := range st.Players {
		if st.eligible(p) && len(p.Characters(min)) > 0 {
			out = append(out, p)
		}
	}
	slices.SortFunc(out, func(a, b *Player) int {
		return cmp.Or(cmp.Compare(len(b.Characters(min)), len(a.Characters(min))), byTag(a, b))
	})
	return out
}

// HeatedRivalries returns rivalries between eligible players where neither won
// more than MaxRivalWinRate of the sets, the most games played first.
func (st *Stats) HeatedRivalries() []*Rivalry {
	var out []*Rivalry
	for _, r := range st.rivalries {
		if !st.eligible(r.Players[0]) || !st.eligible(r.Players[1]) {
			continue
		}
		if float64(max(r.Wins[0], r.Wins[1])) > st.Options.MaxRivalWinRate*float64(r.Sets) {
			continue
		}
		out = append(out, r)
	}
	slices.SortFunc(out, func(a, b *Rivalry) int {
		return cmp.Or(cmp.Compare(b.Games, a.Games), cmp.Compare(b.Sets, a.Sets),
			byTag(a.Players[0], b.Players[0]), byTag(a.Players[1], b.Players[1]))
	})
	return out
}

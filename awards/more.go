package awards

import (
	"cmp"
	"slices"
	"time"
)

// addGames counts comebacks, and deciding games.
func (st *Stats) addGames(s Set, players [2]*Player, won, played, bestOf int) {
	games := slices.Clone(s.Games)
	if len(games) == 0 || slices.ContainsFunc(games, func(g Game) bool { return g.Winner == "" }) {
		return
	}
	slices.SortFunc(games, func(a, b Game) int { return cmp.Compare(a.Order, b.Order) })
	// A player is behind if they lost game 1 of a best-of-3, or games 1 and 2
	// of a best-of-5: one game from losing the set.
	behind := map[int]int{3: 1, 5: 2}[bestOf]
	if behind > 0 && len(games) >= behind {
		// Who won the opening games: 0 or 1, as entrants are numbered.
		leader := slices.IndexFunc(s.Entrants, func(e Entrant) bool { return e.ID == games[0].Winner })
		for _, g := range games[1:behind] {
			if g.Winner != games[0].Winner {
				leader = -1
			}
		}
		if leader >= 0 {
			players[1-leader].Behind++
			if leader != won {
				players[won].Comebacks++
			}
		}
	}
	if bestOf != 0 && played == bestOf {
		for i, p := range players {
			p.Deciders++
			if i == won {
				p.DecidersWon++
			}
		}
	}
}

// DeciderRate is the share of deciding games they won.
func (p *Player) DeciderRate() float64 {
	if p.Deciders == 0 {
		return 0
	}
	return float64(p.DecidersWon) / float64(p.Deciders)
}

// ComebackRate is the share of sets they were behind in that they won anyway.
func (p *Player) ComebackRate() float64 {
	if p.Behind == 0 {
		return 0
	}
	return float64(p.Comebacks) / float64(p.Behind)
}

// ComebackKids returns eligible players who were behind in enough sets, the
// highest share of them won anyway first.
func (st *Stats) ComebackKids() []*Player {
	var out []*Player
	for _, p := range st.Players {
		if st.eligible(p) && p.Behind >= st.Options.MinComebackSets {
			out = append(out, p)
		}
	}
	slices.SortFunc(out, func(a, b *Player) int {
		return cmp.Or(cmp.Compare(b.ComebackRate(), a.ComebackRate()), cmp.Compare(b.Behind, a.Behind), byTag(a, b))
	})
	return out
}

// ClutchPlayers returns eligible players with enough deciding games, the best
// at winning them first.
func (st *Stats) ClutchPlayers() []*Player {
	var out []*Player
	for _, p := range st.Players {
		if st.eligible(p) && p.Deciders >= st.Options.MinDeciders {
			out = append(out, p)
		}
	}
	slices.SortFunc(out, func(a, b *Player) int {
		return cmp.Or(cmp.Compare(b.DeciderRate(), a.DeciderRate()), cmp.Compare(b.Deciders, a.Deciders), byTag(a, b))
	})
	return out
}

// LosersRuns returns eligible players by their best losers bracket run, the
// most sets won in one bracket first.
func (st *Stats) LosersRuns() []*Player {
	var out []*Player
	for _, p := range st.Players {
		if st.eligible(p) && p.BestLosersRun.Wins > 0 {
			out = append(out, p)
		}
	}
	slices.SortFunc(out, func(a, b *Player) int {
		return cmp.Or(cmp.Compare(b.BestLosersRun.Wins, a.BestLosersRun.Wins), byTag(a, b))
	})
	return out
}

// Improvement is a player's set win rate over their first and last Octagons.
type Improvement struct {
	Player      *Player
	First, Last float64
}

// Change is how much their win rate rose, in percentage points.
func (i Improvement) Change() float64 { return 100 * (i.Last - i.First) }

func winRate(nights []Night) float64 {
	wins, sets := 0, 0
	for _, n := range nights {
		wins += n.Wins
		sets += n.Sets
	}
	if sets == 0 {
		return 0
	}
	return float64(wins) / float64(sets)
}

// MostImproved returns players who came to enough Octagons, the biggest rise
// in set win rate from their first to their last Octagons first.
func (st *Stats) MostImproved() []Improvement {
	w := st.Options.ImprovedWindow
	var out []Improvement
	for _, p := range st.Players {
		if p.Attended < st.Options.MinImprovedAttended || len(p.Nights) < w {
			continue
		}
		out = append(out, Improvement{Player: p, First: winRate(p.Nights[:w]), Last: winRate(p.Nights[len(p.Nights)-w:])})
	}
	slices.SortFunc(out, func(a, b Improvement) int {
		return cmp.Or(cmp.Compare(b.Change(), a.Change()), byTag(a.Player, b.Player))
	})
	return out
}

// CharacterPlayers is a character and the players who played it, the most
// sets on it first.
type CharacterPlayers struct {
	Character int
	Players   []*Player
}

// Characters returns every character played, by everyone who played it in at
// least MinCharacterSets sets, the most players first.
func (st *Stats) Characters() []CharacterPlayers {
	by := map[int][]*Player{}
	for _, p := range st.Players {
		for _, c := range p.Characters(st.Options.MinCharacterSets) {
			by[c] = append(by[c], p)
		}
	}
	out := make([]CharacterPlayers, 0, len(by))
	for c, players := range by {
		slices.SortFunc(players, func(a, b *Player) int {
			return cmp.Or(cmp.Compare(b.CharacterSets[c], a.CharacterSets[c]), byTag(a, b))
		})
		out = append(out, CharacterPlayers{Character: c, Players: players})
	}
	slices.SortFunc(out, func(a, b CharacterPlayers) int {
		return cmp.Or(cmp.Compare(len(b.Players), len(a.Players)), cmp.Compare(a.Character, b.Character))
	})
	return out
}

// RarestCharacters returns the characters played by the fewest players.
func (st *Stats) RarestCharacters() []CharacterPlayers {
	all := st.Characters()
	if len(all) == 0 {
		return nil
	}
	fewest := len(all[len(all)-1].Players)
	var out []CharacterPlayers
	for _, c := range slices.Backward(all) {
		if len(c.Players) == fewest {
			out = append(out, c)
		}
	}
	slices.SortFunc(out, func(a, b CharacterPlayers) int {
		return cmp.Or(cmp.Compare(b.Players[0].CharacterSets[b.Character], a.Players[0].CharacterSets[a.Character]), cmp.Compare(a.Character, b.Character))
	})
	return out
}

// AverageBo5 is how long their timed best-of-5 sets took on average.
func (p *Player) AverageBo5() time.Duration {
	if p.TimedBo5s == 0 {
		return 0
	}
	return p.Bo5Time / time.Duration(p.TimedBo5s)
}

// LongestSets returns eligible players with enough timed best-of-5 sets, the
// longest on average first.
func (st *Stats) LongestSets() []*Player {
	var out []*Player
	for _, p := range st.Players {
		if st.eligible(p) && p.TimedBo5s >= st.Options.MinTimedSets {
			out = append(out, p)
		}
	}
	slices.SortFunc(out, func(a, b *Player) int {
		return cmp.Or(cmp.Compare(b.AverageBo5(), a.AverageBo5()), cmp.Compare(b.TimedBo5s, a.TimedBo5s), byTag(a, b))
	})
	return out
}

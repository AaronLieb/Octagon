package awards

import (
	"fmt"
	"io"
	"strings"

	"github.com/AaronLieb/octagon/characters"
)

// Report says how many of each award to list.
type Report struct {
	Top         int // players listed for each award
	Rivalries   int // rivalries listed
	First, Last int // the Octagons asked for
}

// Write prints the awards as Markdown.
func (st *Stats) Write(w io.Writer, r Report) {
	o := st.Options
	fmt.Fprintf(w, "# Octagon awards: #%d to #%d\n\n", r.First, r.Last)
	fmt.Fprintf(w, "From %d Octagons downloaded. Every award but attendance needs at least %d Octagons attended.\n\n", st.Tournaments, o.MinAttended)

	fmt.Fprintf(w, "## Most Octagons attended\n\n")
	ranked(w, st.MostAttended(), r.Top, func(p *Player) any { return p.Attended }, func(p *Player) string {
		return fmt.Sprintf("%d", p.Attended)
	})

	fmt.Fprintf(w, "\n## Highest game 5 rate\n\nOf best-of-5 sets, the share that went to game 5. Needs at least %d best-of-5 sets.\n\n", o.MinBo5Sets)
	ranked(w, st.HighestGame5Rate(), r.Top, func(p *Player) any { return [2]int{p.Game5s * 1000 / p.Bo5Sets, p.Bo5Sets} }, func(p *Player) string {
		return fmt.Sprintf("%.0f%% (%d of %d)", 100*p.Game5Rate(), p.Game5s, p.Bo5Sets)
	})

	fmt.Fprintf(w, "\n## Most characters played\n\nA character counts if they played it in at least %d sets.\n\n", o.MinCharacterSets)
	ranked(w, st.MostCharacters(), r.Top, func(p *Player) any { return len(p.Characters(o.MinCharacterSets)) }, func(p *Player) string {
		chars := p.Characters(o.MinCharacterSets)
		names := make([]string, len(chars))
		for i, c := range chars {
			name, ok := characters.Name(c)
			if !ok {
				name = fmt.Sprintf("character %d", c)
			}
			names[i] = fmt.Sprintf("%s (%d)", name, p.CharacterSets[c])
		}
		return fmt.Sprintf("%d: %s", len(chars), strings.Join(names, ", "))
	})

	fmt.Fprintf(w, "\n## Most heated rivalries\n\nThe most games played between two players, where neither won more than %.0f%% of their sets.\n\n", 100*o.MaxRivalWinRate)
	for i, rv := range st.HeatedRivalries() {
		if i >= r.Rivalries {
			break
		}
		a, b := rv.Players[0], rv.Players[1]
		fmt.Fprintf(w, "%d. %s vs %s: %d games in %d sets (%s %d - %d %s)\n", i+1, a.Tag, b.Tag, rv.Games, rv.Sets, a.Tag, rv.Wins[0], rv.Wins[1], b.Tag)
	}
}

// ranked lists the first top players, and anyone tied with the last of them.
// Tied players share a place.
func ranked(w io.Writer, players []*Player, top int, key func(*Player) any, describe func(*Player) string) {
	if len(players) == 0 {
		fmt.Fprintln(w, "Nobody qualifies.")
		return
	}
	place := 0
	for i, p := range players {
		if i == 0 || key(p) != key(players[i-1]) {
			if i >= top {
				return
			}
			place = i + 1
		}
		fmt.Fprintf(w, "%d. %s: %s\n", place, p.Tag, describe(p))
	}
}

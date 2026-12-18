package awards

import (
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/AaronLieb/octagon/characters"
)

// Report says how many of each award to list.
type Report struct {
	Top         int // players listed for each award
	Rivalries   int // rivalries listed
	Popular     int // characters listed as most popular
	Reps        int // players listed for each popular character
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
			names[i] = fmt.Sprintf("%s (%d)", characterName(c), p.CharacterSets[c])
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

	fmt.Fprintf(w, "\n## Comeback Kid\n\nOf the sets where they lost game 1 of a best-of-3 or games 1 and 2 of a best-of-5, the share they won anyway (LWW or LLWWW). Needs at least %d such sets.\n\n", o.MinComebackSets)
	ranked(w, st.ComebackKids(), r.Top, func(p *Player) any { return [2]int{p.Comebacks * 1000 / p.Behind, p.Behind} }, func(p *Player) string {
		return fmt.Sprintf("%.0f%% (%d of %d)", 100*p.ComebackRate(), p.Comebacks, p.Behind)
	})

	fmt.Fprintf(w, "\n## Clutch Player\n\nThe best at winning deciding games: game 5 of a best-of-5, or game 3 of a best-of-3. Needs at least %d.\n\n", o.MinDeciders)
	ranked(w, st.ClutchPlayers(), r.Top, func(p *Player) any { return [2]int{p.DecidersWon * 1000 / p.Deciders, p.Deciders} }, func(p *Player) string {
		return fmt.Sprintf("%.0f%% (%d of %d)", 100*p.DeciderRate(), p.DecidersWon, p.Deciders)
	})

	fmt.Fprintf(w, "\n## Losers Run\n\nThe most losers bracket sets won in one bracket on one night.\n\n")
	ranked(w, st.LosersRuns(), r.Top, func(p *Player) any { return p.BestLosersRun.Wins }, func(p *Player) string {
		run := p.BestLosersRun
		bracket := "Ultimate Singles"
		if run.Kind == Redemption {
			bracket = "Redemption"
		}
		return fmt.Sprintf("%d sets, at Octagon #%d (%s)", run.Wins, run.Octagon, bracket)
	})

	fmt.Fprintf(w, "\n## Most Improved\n\nSet win rate over their first %[1]d Octagons and their last %[1]d. Needs at least %[2]d Octagons.\n\n", o.ImprovedWindow, o.MinImprovedAttended)
	improved := st.MostImproved()
	for i, imp := range improved {
		if i >= r.Top {
			break
		}
		fmt.Fprintf(w, "%d. %s: %.0f%% to %.0f%% (%+.0f)\n", i+1, imp.Player.Tag, 100*imp.First, 100*imp.Last, imp.Change())
	}
	if len(improved) == 0 {
		fmt.Fprintln(w, "Nobody qualifies.")
	}

	fmt.Fprintf(w, "\n## Longest sets\n\nThe longest best-of-5 sets on average, from when they were started to when they were reported. Needs at least %d. Sets under %d minutes or over %d are left out, as they weren't timed properly.\n\n", o.MinTimedSets, int(shortestSet.Minutes()), int(longestSet.Minutes()))
	ranked(w, st.LongestSets(), r.Top, func(p *Player) any { return p.AverageBo5().Round(time.Second) }, func(p *Player) string {
		return fmt.Sprintf("%s (%d sets)", minutes(p.AverageBo5()), p.TimedBo5s)
	})

	fmt.Fprintf(w, "\n## Most popular characters\n\nPlayed by the most players, in at least %d sets each, with the players who played them most.\n\n", o.MinCharacterSets)
	for i, c := range st.Characters() {
		if i >= r.Popular {
			break
		}
		reps := make([]string, 0, r.Reps)
		for _, p := range c.Players[:min(r.Reps, len(c.Players))] {
			reps = append(reps, fmt.Sprintf("%s (%d sets)", p.Tag, p.CharacterSets[c.Character]))
		}
		fmt.Fprintf(w, "%d. %s: %d players. %s\n", i+1, characterName(c.Character), len(c.Players), strings.Join(reps, ", "))
	}

	fmt.Fprintf(w, "\n## Rarest characters\n\nPlayed by the fewest players, in at least %d sets.\n\n", o.MinCharacterSets)
	for _, c := range st.RarestCharacters() {
		names := make([]string, len(c.Players))
		for i, p := range c.Players {
			names[i] = fmt.Sprintf("%s (%d sets)", p.Tag, p.CharacterSets[c.Character])
		}
		fmt.Fprintf(w, "- %s: %s\n", characterName(c.Character), strings.Join(names, ", "))
	}
}

// minutes formats a duration like "18 min 30 s".
func minutes(d time.Duration) string {
	d = d.Round(time.Second)
	return fmt.Sprintf("%d min %d s", int(d.Minutes()), int(d.Seconds())%60)
}

func characterName(id int) string {
	if name, ok := characters.Name(id); ok {
		return name
	}
	return fmt.Sprintf("character %d", id)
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

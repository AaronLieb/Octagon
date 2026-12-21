package players

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"time"

	"github.com/AaronLieb/octagon/startgg"
	"github.com/charmbracelet/log"
)

var octagonName = regexp.MustCompile(`^Octagon #(\d+)\b`)

// Number is the number of an Octagon from its name, like "Octagon #193", or
// false if the tournament isn't an Octagon.
func Number(tournamentName string) (int, bool) {
	m := octagonName.FindStringSubmatch(tournamentName)
	if m == nil {
		return 0, false
	}
	n, err := strconv.Atoi(m[1])
	return n, err == nil
}

// Entries are the players registered for a tournament.
func Entries(participants []startgg.Participant) []Entry {
	entries := make([]Entry, 0, len(participants))
	for _, p := range participants {
		entries = append(entries, Entry{
			ID:      startgg.ToString(p.Player.Id),
			Tag:     p.GamerTag,
			Current: p.Player.GamerTag,
		})
	}
	return entries
}

// RecordTournament records the players of a tournament if it is an Octagon.
func RecordTournament(info startgg.TournamentInfo, participants []startgg.Participant) error {
	n, ok := Number(info.Name)
	if !ok {
		return nil
	}
	return Record(n, Entries(participants))
}

// recreations is how many times an Octagon may have been recreated on start.gg,
// as octagon-N-1, octagon-N-2...
const recreations = 3

// pause keeps to start.gg's rate limit between Octagons.
var pause = time.Second

// Sync records the players of Octagons from to through to, read from start.gg.
// Octagons it can't find are skipped. It reports how many it recorded.
func Sync(ctx context.Context, from, to int) (int, error) {
	recorded := 0
	for n := from; n <= to; n++ {
		if n > from {
			select {
			case <-ctx.Done():
				return recorded, ctx.Err()
			case <-time.After(pause):
			}
		}
		info, participants, err := octagon(ctx, n)
		if err != nil {
			return recorded, err
		}
		if len(participants) == 0 {
			log.Warn("no Octagon found: skipping it", "number", n)
			continue
		}
		if err := Record(n, Entries(participants)); err != nil {
			return recorded, fmt.Errorf("save players: %w", err)
		}
		log.Info("recorded players", "tournament", info.Name, "players", len(participants))
		recorded++
	}
	return recorded, nil
}

// octagon reads the registrations of Octagon number n. A recreated Octagon has
// a slug like octagon-N-1, and may leave an empty placeholder at octagon-N.
func octagon(ctx context.Context, n int) (startgg.TournamentInfo, []startgg.Participant, error) {
	for i := 0; i <= recreations; i++ {
		slug := fmt.Sprintf("octagon-%d", n)
		if i > 0 {
			slug = fmt.Sprintf("octagon-%d-%d", n, i)
		}
		info, participants, err := startgg.AllParticipants(ctx, slug)
		if err != nil {
			return info, nil, fmt.Errorf("read %s: %w", slug, err)
		}
		if got, ok := Number(info.Name); ok && got == n && len(participants) > 0 {
			return info, participants, nil
		}
	}
	return startgg.TournamentInfo{}, nil, nil
}

// Latest is the number of the current Octagon on start.gg.
func Latest(ctx context.Context) (int, error) {
	info, _, err := startgg.AllParticipants(ctx, "octagon")
	if err != nil {
		return 0, err
	}
	n, ok := Number(info.Name)
	if !ok {
		return 0, fmt.Errorf("the current Octagon on start.gg is named %q, without a number", info.Name)
	}
	return n, nil
}

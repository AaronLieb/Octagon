package awards

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/AaronLieb/octagon/startgg"
	"github.com/charmbracelet/log"
)

const (
	ultimate = 1386 // start.gg's videogame ID for Smash Ultimate
	singles  = 1    // start.gg's event type for one player per entrant

	// setsPerPage keeps a page of sets with games under start.gg's limit of
	// 1000 objects a query: 25 come to 909.
	setsPerPage = 25

	retries = 3

	// recreations is how many recreated slugs (octagon-154-1, -2...) are tried
	// when an Octagon's own slug has no tournament.
	recreations = 3
)

// Downloader saves Octagons from start.gg, one request at a time.
type Downloader struct {
	// Delay is the least time between requests. start.gg allows 80 a minute.
	Delay time.Duration
	// RateLimitWait is how long to wait when start.gg says to slow down.
	RateLimitWait time.Duration
	// Refresh downloads Octagons again even if they were saved before.
	Refresh bool

	last time.Time
}

// Download saves Octagons first to last. Octagons saved before are skipped
// unless Refresh is set, and ones that haven't finished aren't saved, so it can
// be run again to fetch only the new ones.
func (d *Downloader) Download(ctx context.Context, first, last int) error {
	for n := first; n <= last; n++ {
		if !d.Refresh {
			if _, ok, err := Load(n); err != nil {
				return err
			} else if ok {
				log.Debug("already downloaded", "octagon", n)
				continue
			}
		}
		t, err := d.tournament(ctx, n)
		if errors.Is(err, errSkip) {
			continue
		}
		if err != nil {
			return fmt.Errorf("octagon %d: %w", n, err)
		}
		if err := save(t); err != nil {
			return fmt.Errorf("couldn't save Octagon %d: %w", n, err)
		}
	}
	return nil
}

var errSkip = errors.New("skipped")

// find looks an Octagon up by its slug, like octagon-104. A recreated
// tournament's slug usually leads to it, but not always: then the recreated
// slugs are tried, and accepted if the tournament is named for the Octagon.
func (d *Downloader) find(ctx context.Context, n int) (startgg.GetTournamentEventsTournament, error) {
	for i := 0; i <= recreations; i++ {
		slug := fmt.Sprintf("octagon-%d", n)
		if i > 0 {
			slug = fmt.Sprintf("octagon-%d-%d", n, i)
		}
		var resp *startgg.GetTournamentEventsResponse
		err := d.call(ctx, func() (err error) {
			resp, err = startgg.GetTournamentEvents(ctx, slug)
			return err
		})
		if err != nil {
			return startgg.GetTournamentEventsTournament{}, err
		}
		info := resp.Tournament
		if info.Slug == "" {
			continue
		}
		if i == 0 || octagonNumber(info.Name) == n {
			return info, nil
		}
	}
	return startgg.GetTournamentEventsTournament{}, nil
}

func (d *Downloader) tournament(ctx context.Context, n int) (Tournament, error) {
	info, err := d.find(ctx, n)
	if err != nil {
		return Tournament{}, err
	}
	if info.Slug == "" {
		log.Warn("start.gg has no such tournament", "octagon", n)
		return Tournament{}, errSkip
	}
	if info.State != 3 {
		log.Info("not finished yet, so not saved", "octagon", n)
		return Tournament{}, errSkip
	}

	t := Tournament{Number: n, Name: info.Name, Slug: info.Slug, StartAt: unixTime(info.StartAt), DownloadedAt: time.Now()}
	kinds := map[Kind]int{}
	for _, e := range info.Events {
		kind, ok := eventKind(e.Name, e.Type, e.Videogame.Id, string(e.State))
		if !ok {
			log.Debug("leaving out", "octagon", n, "event", e.Name)
			continue
		}
		kinds[kind]++
		sets, err := d.sets(ctx, e.Id)
		if err != nil {
			return Tournament{}, fmt.Errorf("sets of %s: %w", e.Name, err)
		}
		t.Events = append(t.Events, Event{Slug: e.Slug, Name: e.Name, Kind: kind, Sets: sets})
	}

	names := make([]string, len(t.Events))
	for i, e := range t.Events {
		names[i] = fmt.Sprintf("%s (%d sets)", e.Name, len(e.Sets))
	}
	log.Info("downloaded", "octagon", n, "events", strings.Join(names, ", "))
	if len(t.Events) == 0 && len(info.Events) > 0 {
		log.Warn("no bracket was played: saved as empty", "octagon", n)
	} else if kinds[Singles] != 1 {
		log.Warn("expected one singles bracket: check the events above", "octagon", n, "found", kinds[Singles])
	}
	if kinds[Redemption] > 1 {
		log.Warn("more than one redemption bracket: check the events above", "octagon", n)
	}
	return t, nil
}

// eventKind says whether an event counts for the awards, and as what: finished
// Ultimate singles brackets named for singles or redemption. Doubles, side
// brackets and abandoned brackets don't count.
func eventKind(name string, eventType int, videogame any, state string) (Kind, bool) {
	if eventType != singles || startgg.ToString(videogame) != fmt.Sprint(ultimate) || state != "COMPLETED" {
		return "", false
	}
	name = strings.ToLower(name)
	switch {
	case strings.Contains(name, "redemption"):
		return Redemption, true
	case strings.Contains(name, "ultimate singles"):
		return Singles, true
	}
	return "", false
}

func (d *Downloader) sets(ctx context.Context, eventID startgg.ID) ([]Set, error) {
	var out []Set
	for page := 1; ; page++ {
		var resp *startgg.GetEventSetsWithGamesResponse
		err := d.call(ctx, func() (err error) {
			resp, err = startgg.GetEventSetsWithGames(ctx, eventID, page, setsPerPage)
			return err
		})
		if err != nil {
			return nil, err
		}
		nodes := resp.Event.Sets.Nodes
		for _, n := range nodes {
			out = append(out, convertSet(n))
		}
		if page >= resp.Event.Sets.PageInfo.TotalPages || len(nodes) == 0 {
			return out, nil
		}
	}
}

func convertSet(n startgg.GetEventSetsWithGamesEventSetsSetConnectionNodesSet) Set {
	s := Set{
		ID: startgg.ToString(n.Id), Round: n.Round, RoundText: n.FullRoundText, State: n.State,
		Winner: idString(n.WinnerId), Score: n.DisplayScore, BestOf: n.TotalGames,
	}
	for _, slot := range n.Slots {
		e := Entrant{ID: startgg.ToString(slot.Entrant.Id)}
		if len(slot.Entrant.Participants) > 0 {
			p := slot.Entrant.Participants[0].Player
			e.PlayerID, e.Tag = startgg.ToString(p.Id), p.GamerTag
		}
		s.Entrants = append(s.Entrants, e)
	}
	for _, g := range n.Games {
		game := Game{Order: g.OrderNum, Winner: idString(g.WinnerId), Characters: map[string]int{}}
		for _, sel := range g.Selections {
			if id, err := charID(sel.Character.Id); err == nil && id != 0 {
				game.Characters[startgg.ToString(sel.Entrant.Id)] = id
			}
		}
		s.Games = append(s.Games, game)
	}
	return s
}

func idString(id int) string {
	if id == 0 {
		return ""
	}
	return fmt.Sprint(id)
}

func charID(id startgg.ID) (int, error) {
	var n int
	_, err := fmt.Sscan(startgg.ToString(id), &n)
	return n, err
}

// call makes one request, spaced from the last, retrying when start.gg says to slow down.
func (d *Downloader) call(ctx context.Context, request func() error) error {
	for attempt := 0; ; attempt++ {
		if wait := time.Until(d.last.Add(d.Delay)); wait > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(wait):
			}
		}
		d.last = time.Now()
		err := request()
		if err == nil || !retryable(err) || attempt >= retries {
			return err
		}
		log.Warn("start.gg didn't answer, waiting to try again", "for", d.RateLimitWait, "err", err)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(d.RateLimitWait):
		}
	}
}

// retryable says whether a request failed because start.gg was busy: it
// asked us to slow down, didn't answer in time, or had an error of its own.
func retryable(err error) bool {
	msg := strings.ToLower(err.Error())
	for _, s := range []string{"429", "rate limit", "timeout", "deadline exceeded", "connection reset", "eof", "502", "503", "504"} {
		if strings.Contains(msg, s) {
			return true
		}
	}
	return false
}

func unixTime(ts any) time.Time {
	if seconds, ok := ts.(float64); ok && seconds > 0 {
		return time.Unix(int64(seconds), 0)
	}
	return time.Time{}
}

var octagonName = regexp.MustCompile(`^Octagon #(\d+)\b`)

// octagonNumber returns the number in a name like "Octagon #154", or 0.
func octagonNumber(name string) int {
	m := octagonName.FindStringSubmatch(name)
	if m == nil {
		return 0
	}
	n, _ := strconv.Atoi(m[1])
	return n
}

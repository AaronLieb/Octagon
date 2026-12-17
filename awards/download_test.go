package awards

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/AaronLieb/octagon/startgg/startggtest"
)

const event = `{"id":%d,"slug":"tournament/%s/event/%s","name":%q,"state":%q,"type":%d,"videogame":{"id":1386}}`

// tournaments answers GetTournamentEvents like start.gg, by short slug.
func tournaments(byShortSlug map[string]string) startggtest.Handler {
	return func(vars map[string]any) (string, error) {
		if t, ok := byShortSlug[vars["slug"].(string)]; ok {
			return `{"tournament":` + t + `}`, nil
		}
		return `{"tournament":null}`, nil
	}
}

func tournamentJSON(fullSlug string, state int, events ...string) string {
	return fmt.Sprintf(`{"name":"Octagon","slug":"tournament/%s","startAt":1740535200,"state":%d,"events":[%s]}`, fullSlug, state, strings.Join(events, ","))
}

const set = `{"id":%d,"round":1,"fullRoundText":"Winners Round 1","state":3,"winnerId":11,"displayScore":"Alice 2 - Bob 1","totalGames":3,
	"slots":[{"entrant":{"id":11,"participants":[{"player":{"id":1,"gamerTag":"Alice"}}]}},{"entrant":{"id":22,"participants":[{"player":{"id":2,"gamerTag":"Bob"}}]}}],
	"games":[{"orderNum":1,"winnerId":11,"selections":[{"entrant":{"id":11},"character":{"id":1293}},{"entrant":{"id":22},"character":{"id":1302}}]}]}`

// sets answers with two pages for event 1, and one for any other.
func sets(vars map[string]any) (string, error) {
	page := int(vars["page"].(float64))
	total := 1
	if vars["eventId"].(float64) == 1 {
		total = 2
	}
	return fmt.Sprintf(`{"event":{"sets":{"pageInfo":{"totalPages":%d},"nodes":[`+set+`]}}}`, total, 100*int(vars["eventId"].(float64))+page), nil
}

func downloader() *Downloader { return &Downloader{} }

func TestDownload(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	fake := startggtest.Install(t, map[string]startggtest.Handler{
		"GetTournamentEvents": tournaments(map[string]string{
			"octagon-101": tournamentJSON("octagon-101", 3,
				fmt.Sprintf(event, 1, "octagon-101", "ultimate-singles-1", "Ultimate Singles", "COMPLETED", 1),
				fmt.Sprintf(event, 2, "octagon-101", "redemption-bracket", "Redemption Bracket", "COMPLETED", 1),
				fmt.Sprintf(event, 3, "octagon-101", "ultimate-singles-bad", "Ultimate Singles - bad", "ACTIVE", 1),
				fmt.Sprintf(event, 4, "octagon-101", "doubles", "Ultimate Doubles", "COMPLETED", 5),
				fmt.Sprintf(event, 5, "octagon-101", "side", "6pm - Zug Birthday Side Bracket", "COMPLETED", 1)),
			// Recreated, so its full slug isn't its short one.
			"octagon-102": tournamentJSON("octagon-102-1", 3,
				fmt.Sprintf(event, 6, "octagon-102-1", "ultimate-singles", "7pm - Ultimate Singles (ALTERNATE STAGE LIST)", "COMPLETED", 1)),
			// Recreated, and its own slug leads nowhere.
			"octagon-105-1": strings.Replace(tournamentJSON("octagon-105-1", 3,
				fmt.Sprintf(event, 8, "octagon-105-1", "ultimate-singles", "Ultimate Singles", "COMPLETED", 1)), `"Octagon"`, `"Octagon #105"`, 1),
			// Not an Octagon, though its slug looks like a recreated one.
			"octagon-106-1": strings.Replace(tournamentJSON("octagon-106-1", 3), `"Octagon"`, `"Octagon Arcadian #6"`, 1),
			"octagon-104": tournamentJSON("octagon-104", 1,
				fmt.Sprintf(event, 7, "octagon-104", "ultimate-singles", "Ultimate Singles", "ACTIVE", 1)),
		}),
		"GetEventSetsWithGames": sets,
	})
	if err := downloader().Download(context.Background(), 101, 106); err != nil {
		t.Fatal(err)
	}

	t101, ok, err := Load(101)
	if err != nil || !ok {
		t.Fatalf("101: %v, %v", ok, err)
	}
	if len(t101.Events) != 2 || t101.Events[0].Kind != Singles || t101.Events[1].Kind != Redemption {
		t.Fatalf("events = %+v, want singles and redemption only", t101.Events)
	}
	if n := len(t101.Events[0].Sets); n != 2 {
		t.Errorf("singles has %d sets, want both pages", n)
	}
	s := t101.Events[0].Sets[0]
	if s.Winner != "11" || s.BestOf != 3 || s.Entrants[1].PlayerID != "2" || s.Entrants[1].Tag != "Bob" || s.Games[0].Characters["22"] != 1302 {
		t.Errorf("set = %+v", s)
	}

	t102, ok, _ := Load(102)
	if !ok || t102.Number != 102 || t102.Slug != "tournament/octagon-102-1" || len(t102.Events) != 1 {
		t.Errorf("recreated Octagon = %+v", t102)
	}
	if t105, ok, _ := Load(105); !ok || t105.Slug != "tournament/octagon-105-1" {
		t.Errorf("Octagon 105 = %+v, want the one at octagon-105-1", t105)
	}
	for _, n := range []int{103, 104, 106} {
		if _, ok, _ := Load(n); ok {
			t.Errorf("saved Octagon %d, which doesn't exist or hasn't finished", n)
		}
	}
	for _, c := range fake.Calls("GetEventSetsWithGames") {
		if c.Vars["perPage"].(float64) > setsPerPage {
			t.Errorf("asked for %v sets a page", c.Vars["perPage"])
		}
	}

	// Running again only asks about the ones not saved.
	before := len(fake.Calls("GetTournamentEvents"))
	if err := downloader().Download(context.Background(), 101, 104); err != nil {
		t.Fatal(err)
	}
	// 103 and its recreated slugs, then 104.
	if asked := fake.Calls("GetTournamentEvents")[before:]; len(asked) != 5 || asked[0].Vars["slug"] != "octagon-103" || asked[4].Vars["slug"] != "octagon-104" {
		t.Errorf("asked again about %v", asked)
	}
	// Unless asked to refresh.
	before = len(fake.Calls("GetTournamentEvents"))
	d := downloader()
	d.Refresh = true
	if err := d.Download(context.Background(), 101, 101); err != nil {
		t.Fatal(err)
	}
	if len(fake.Calls("GetTournamentEvents")) != before+1 {
		t.Error("refresh didn't download again")
	}
}

func TestDownloadWaitsWhenRateLimited(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	refusals := 2
	startggtest.Install(t, map[string]startggtest.Handler{
		"GetTournamentEvents": func(map[string]any) (string, error) {
			if refusals > 0 {
				refusals--
				return "", []error{errors.New("returned error 429 Too Many Requests"), errors.New(`Post "https://api.start.gg/gql/alpha": context deadline exceeded`)}[refusals%2]
			}
			return `{"tournament":` + tournamentJSON("octagon-101", 3) + `}`, nil
		},
	})
	if err := downloader().Download(context.Background(), 101, 101); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := Load(101); !ok {
		t.Error("not saved after start.gg let us through")
	}

	refusals = 10
	err := (&Downloader{Refresh: true}).Download(context.Background(), 101, 101)
	if err == nil || !strings.Contains(err.Error(), "429") && !strings.Contains(err.Error(), "deadline") {
		t.Errorf("err = %v, want it to give up and say why", err)
	}
}

func TestOctagonNumber(t *testing.T) {
	for name, want := range map[string]int{"Octagon #154": 154, "Octagon #167 🤷": 167, "Octagon #15": 15, "Octagon Arcadian #6": 0, "Octagon #154b": 0} {
		if got := octagonNumber(name); got != want {
			t.Errorf("octagonNumber(%q) = %d, want %d", name, got, want)
		}
	}
}

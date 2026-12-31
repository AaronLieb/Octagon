package server

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/AaronLieb/octagon/startgg/startggtest"
)

// poolsDone is 16 players in four finished pools of four, waiting on the top 8's
// first round. In each pool its first player wins, its third comes back through
// losers, its second is knocked out 9th and its fourth 13th.
func poolsDone() string {
	entrant := func(n int) string {
		return fmt.Sprintf(`{"id":%d,"name":"P%d","participants":[{"player":{"id":%d,"gamerTag":"P%d"}}]}`, n, n, n*10, n)
	}
	set := func(id string, phase, round, a, b, winner int) string {
		from := "set"
		if round == 1 {
			from = "seed"
		}
		slot := func(n int) string {
			if n == 0 {
				return fmt.Sprintf(`{"prereqType":%q,"entrant":null}`, from)
			}
			return fmt.Sprintf(`{"prereqType":%q,"entrant":%s}`, from, entrant(n))
		}
		state := 1
		if winner != 0 {
			state = 3
		}
		return fmt.Sprintf(`{"id":%q,"round":%d,"fullRoundText":"Round %d","state":%d,"winnerId":%d,"displayScore":"",
			"phaseGroup":{"phase":{"phaseOrder":%d}},"slots":[%s,%s]}`, id, round, round, state, winner, phase, slot(a), slot(b))
	}
	var sets []string
	for p := range 4 {
		a, b, c, d := p*4+1, p*4+2, p*4+3, p*4+4
		id := func(s string) string { return fmt.Sprint(p, s) }
		sets = append(sets,
			set(id("w1"), 1, 1, a, d, a), set(id("w2"), 1, 1, b, c, b), set(id("wf"), 1, 2, a, b, a),
			set(id("l1"), 1, -1, d, c, c), set(id("lf"), 1, -2, b, c, c))
	}
	for i := range 4 {
		sets = append(sets, set(fmt.Sprint("top", i), 2, 1, 0, 0, 0))
	}
	return `{"event":{"state":"ACTIVE","sets":{"pageInfo":{"totalPages":1},"nodes":[` + strings.Join(sets, ",") + `]}}}`
}

func TestRedemptionOffers(t *testing.T) {
	var seeds []string
	for n := 1; n <= 16; n++ {
		seeds = append(seeds, fmt.Sprintf(`{"id":%d,"seedNum":%d,"players":[{"id":%d,"gamerTag":"P%d"}]}`, n, n, n*10, n))
	}
	// P4 is in redemption already; P2 only in singles.
	participants := `{"tournament":{"id":900,"name":"Octagon #136","slug":"tournament/octagon-136","events":[
		{"id":31,"name":"Ultimate Singles","slug":"tournament/octagon-136/event/ultimate-singles","state":"ACTIVE"},
		{"id":32,"name":"Redemption Bracket","slug":"tournament/octagon-136/event/redemption-bracket","state":"CREATED"}],
		"participants":{"pageInfo":{"totalPages":1},"nodes":[
		{"id":504,"gamerTag":"P4","player":{"id":40,"gamerTag":"P4"},"events":[
			{"name":"Ultimate Singles","slug":"tournament/octagon-136/event/ultimate-singles"},
			{"name":"Redemption Bracket","slug":"tournament/octagon-136/event/redemption-bracket"}]},
		{"id":502,"gamerTag":"P2","player":{"id":20,"gamerTag":"P2"},"events":[
			{"name":"Ultimate Singles","slug":"tournament/octagon-136/event/ultimate-singles"}]}]}}}`
	fake := setup(t, handlers{
		"GetResultSets":     startggtest.JSON(poolsDone()),
		"GetSeedsPaginated": startggtest.JSON(`{"event":{"phases":[{"id":1,"seeds":{"pageInfo":{"totalPages":1},"nodes":[` + strings.Join(seeds, ",") + `]}}]}}`),
		"GetParticipants":   startggtest.JSON(participants),
	})

	var got redemptionOffersResponse
	request(t, "GET", "/api/redemption/offers?tournament=octagon", "", http.StatusOK, &got)
	want := "16 entrants, deep run 8: P10 9, P14 9, P2 9, P6 9, P12 13, P16 13, P8 13"
	var players []string
	for _, p := range got.Players {
		if p.PlayerID != strings.TrimPrefix(p.Name, "P")+"0" {
			t.Errorf("%s has player ID %s", p.Name, p.PlayerID)
		}
		players = append(players, fmt.Sprintf("%s %d", p.Name, p.Placement))
	}
	if s := fmt.Sprintf("%d entrants, deep run %d: %s", got.Entrants, got.DeepRun, strings.Join(players, ", ")); s != want {
		t.Errorf("got  %s\nwant %s", s, want)
	}
	if slug := fake.Calls("GetResultSets")[0].Vars["slug"]; slug != "tournament/octagon-136/event/ultimate-singles" {
		t.Errorf("fetched %v", slug)
	}
}

func TestRedemptionOffersBeforeTheBracket(t *testing.T) {
	setup(t, handlers{
		"GetResultSets":     startggtest.JSON(`{"event":{"state":"CREATED","sets":{"pageInfo":{"totalPages":1},"nodes":[]}}}`),
		"GetSeedsPaginated": startggtest.JSON(`{"event":{"phases":[]}}`),
		"GetParticipants":   startggtest.JSON(octagon(false)),
	})
	if body := request(t, "GET", "/api/redemption/offers", "", http.StatusOK, nil); body != `{"entrants":0,"deepRun":8,"players":[]}` {
		t.Errorf("got %s", body)
	}
}

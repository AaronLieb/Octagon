package server

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/AaronLieb/octagon/startgg/startggtest"
)

func TestResults(t *testing.T) {
	// Two players: one set, finished, with a bye-less losers set waiting.
	entrant := func(id int, name string) string {
		return fmt.Sprintf(`{"id":%d,"name":%q,"participants":[{"player":{"id":%d,"gamerTag":%q}}]}`, id, name, id*10, name)
	}
	fake := setup(t, handlers{
		"GetResultSets": startggtest.JSON(`{"event":{"state":"ACTIVE","sets":{"pageInfo":{"totalPages":1},"nodes":[
			{"id":7,"round":1,"fullRoundText":"Winners Round 1","state":3,"winnerId":1,"displayScore":"Ann 3 - Bo 1",
			 "slots":[{"prereqType":"seed","entrant":` + entrant(1, "Ann") + `},{"prereqType":"seed","entrant":` + entrant(2, "Bo") + `}]},
			{"id":8,"round":-1,"fullRoundText":"Losers Round 1","state":1,
			 "slots":[{"prereqId":"7","prereqType":"set","entrant":` + entrant(2, "Bo") + `},{"prereqType":"set","entrant":null}]}
		]}}}`),
		"GetSeedsPaginated": startggtest.JSON(`{"event":{"phases":[{"id":1,"seeds":{"pageInfo":{"totalPages":1},"nodes":[
			{"id":1,"seedNum":2,"players":[{"id":10,"gamerTag":"Ann"}]},{"id":2,"seedNum":1,"players":[{"id":20,"gamerTag":"Bo"}]}]}}]}}`),
	})

	var got resultsResponse
	request(t, "GET", "/api/results?tournament=octagon&redemption=true", "", http.StatusOK, &got)
	if !got.Started || got.Finished || len(got.Standings) != 2 {
		t.Fatalf("got %+v", got)
	}
	bo := got.Standings[0] // both are guaranteed 3rd, and Bo is seeded higher
	if bo.Name != "Bo" || bo.Seed != 1 || bo.Status != "losers" || bo.Losses != 1 || len(bo.LostTo) != 1 ||
		bo.LostTo[0] != (resultLoss{Opponent: "Ann", Round: "Winners Round 1", Score: "1-3"}) {
		t.Errorf("Bo = %+v", bo)
	}
	if slug := fake.Calls("GetResultSets")[0].Vars["slug"]; slug != "tournament/octagon-136/event/redemption-bracket" {
		t.Errorf("fetched %v", slug)
	}
}

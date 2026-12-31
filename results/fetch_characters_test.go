package results

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/AaronLieb/octagon/startgg/startggtest"
)

const gamesSlug = "tournament/octagon-136/event/ultimate-singles"

func gamesPage(totalPages int, sets string) string {
	return `{"event":{"sets":{"pageInfo":{"totalPages":` + string(rune('0'+totalPages)) + `},"nodes":[` + sets + `]}}}`
}

func TestFetchCharacters(t *testing.T) {
	slots := `"slots":[{"entrant":{"id":1,"participants":[{"player":{"id":10,"gamerTag":"Ann"}}]}},
		{"entrant":{"id":2,"participants":[{"player":{"id":20,"gamerTag":"Bo"}}]}}]`
	game := func(ann, bo string) string {
		return `{"selections":[{"entrant":{"id":1},"character":{"id":` + ann + `}},{"entrant":{"id":2},"character":{"id":` + bo + `}}]}`
	}
	fake := startggtest.Install(t, map[string]startggtest.Handler{
		"GetEvent": startggtest.JSON(`{"event":{"id":501,"name":"Ultimate Singles"}}`),
		"GetEventSetsWithGames": startggtest.Pages(
			gamesPage(2, `{"id":1,`+slots+`,"games":[`+game("1766", "1331")+`,`+game("1747", "1331")+`]}`),
			// A DQ has no games, and a game may have no characters.
			gamesPage(2, `{"id":2,`+slots+`,"games":null},{"id":3,`+slots+`,"games":[`+game("1766", "1295")+`,{"selections":null}]}`),
		),
	})

	got, err := FetchCharacters(context.Background(), gamesSlug)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][]Played{
		"10": {{Character: 1766, Games: 2}, {Character: 1747, Games: 1}},
		"20": {{Character: 1331, Games: 2}, {Character: 1295, Games: 1}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	if slug := fake.Calls("GetEvent")[0].Vars["slug"]; slug != gamesSlug {
		t.Errorf("looked up %v", slug)
	}
	for i, call := range fake.Calls("GetEventSetsWithGames") {
		if call.Vars["eventId"] != float64(501) || call.Vars["page"] != float64(i+1) || call.Vars["perPage"] != float64(20) {
			t.Errorf("page %d asked with %v", i+1, call.Vars)
		}
	}
}

func TestFetchCharactersOfAnEventThatDoesNotExist(t *testing.T) {
	fake := startggtest.Install(t, map[string]startggtest.Handler{"GetEvent": startggtest.JSON(`{"event":null}`)})
	got, err := FetchCharacters(context.Background(), gamesSlug)
	if err != nil || len(got) != 0 {
		t.Errorf("got %v, %v, want nobody", got, err)
	}
	if calls := fake.Calls("GetEventSetsWithGames"); len(calls) != 0 {
		t.Errorf("asked for the games of no event: %v", calls)
	}
}

func TestFetchCharactersFails(t *testing.T) {
	down := errors.New("start.gg is down")
	for name, handlers := range map[string]map[string]startggtest.Handler{
		"the event": {"GetEvent": startggtest.Error(down)},
		"its games": {"GetEvent": startggtest.JSON(`{"event":{"id":501}}`), "GetEventSetsWithGames": startggtest.Error(down)},
	} {
		t.Run(name, func(t *testing.T) {
			startggtest.Install(t, handlers)
			if _, err := FetchCharacters(context.Background(), gamesSlug); !errors.Is(err, down) {
				t.Errorf("got %v, want %v", err, down)
			}
		})
	}
}

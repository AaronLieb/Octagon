package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/AaronLieb/octagon/players"
	startggprod "github.com/AaronLieb/octagon/startgg/prod"
	"github.com/AaronLieb/octagon/startgg/startggtest"
)

// octagon is Octagon #193 with Alice registered, and its main bracket started
// or not.
func octagon(mainStarted bool) string {
	state := "CREATED"
	if mainStarted {
		state = "ACTIVE"
	}
	return fmt.Sprintf(`{"tournament":{"id":900,"name":"Octagon #193","slug":"tournament/octagon-193","events":[
		{"id":31,"name":"Ultimate Singles","slug":"tournament/octagon-193/event/ultimate-singles","state":%q},
		{"id":32,"name":"Redemption Bracket","slug":"tournament/octagon-193/event/redemption-bracket","state":"CREATED"}],
		"participants":{"pageInfo":{"totalPages":1},"nodes":[
		{"id":501,"gamerTag":"Alice","player":{"id":1,"gamerTag":"Alice"},"events":[]}]}}}`, state)
}

func found(id int, tag, city, state, country string, registered bool) string {
	return fmt.Sprintf(`{"id":%d,"prefix":"","gamerTag":%q,"isInTournament":%v,"user":{"id":%d,"images":[{"url":"https://img/%d.png"}],"location":{"city":%q,"state":%q,"country":%q}}}`,
		id, tag, registered, id+1000, id, city, state, country)
}

func TestSearchPlayers(t *testing.T) {
	setup(t, handlers{"GetParticipants": startggtest.JSON(octagon(false))})
	// Bobby has been to Octagons, under another tag before.
	if err := players.Record(190, []players.Entry{{ID: "7", Tag: "Bob"}}); err != nil {
		t.Fatal(err)
	}
	if err := players.Record(191, []players.Entry{{ID: "7", Tag: "Bobby", Current: "Bobby"}}); err != nil {
		t.Fatal(err)
	}
	prod := startggtest.InstallProd(t, map[string]startggtest.Handler{
		"SearchPlayers": startggtest.JSON(`{"players":{"nodes":[` + strings.Join([]string{
			found(20, "Bobcat", "Paris", "", "France", false),
			found(21, "Bobo", "Portland", "OR", "United States", false),
			found(7, "Bobby", "Seattle", "WA", "United States", false),
			found(22, "Bobert", "Vancouver", "BC", "Canada", false),
			found(23, "Boba", "Tacoma", "WA", "United States", true),
			found(24, "Bobbin", "Vancouver", "WA", "United States", false),
		}, ",") + `]}}`),
		"GetPlayers": startggtest.JSON(`{"players":{"nodes":[` + found(7, "Bobby", "Seattle", "WA", "United States", false) + `]}}`),
	})

	var resp struct {
		Players []foundPlayer `json:"players"`
		Login   bool          `json:"login"`
	}
	request(t, "GET", "/api/players/search?q=bob", "", http.StatusOK, &resp)
	var got []string
	for _, p := range resp.Players {
		got = append(got, fmt.Sprintf("%s:%s", p.GamerTag, p.Region))
	}
	want := "Bobby:octagon Boba:washington Bobbin:washington Bobo:oregon Bobert:vancouver Bobcat:other"
	if strings.Join(got, " ") != want {
		t.Errorf("found %s, want %s", strings.Join(got, " "), want)
	}
	bobby := resp.Players[0]
	if bobby.Octagons != 2 || len(bobby.Aliases) != 1 || bobby.Aliases[0] != "Bob" || bobby.Image != "https://img/7.png" || bobby.Location != "Seattle, WA" {
		t.Errorf("Bobby = %+v", bobby)
	}
	if !resp.Players[1].Registered || resp.Players[2].Registered {
		t.Errorf("registered: Boba %v, Bobbin %v; want true, false", resp.Players[1].Registered, resp.Players[2].Registered)
	}
	if resp.Players[5].Location != "Paris, France" {
		t.Errorf("Bobcat's location = %q", resp.Players[5].Location)
	}
	if calls := prod.Calls("GetPlayers"); len(calls) != 1 || fmt.Sprint(calls[0].Vars["ids"]) != "[7]" {
		t.Errorf("GetPlayers calls = %v, want one for player 7", calls)
	}

	// Nothing to search.
	request(t, "GET", "/api/players/search?q=+", "", http.StatusOK, &resp)
	if len(resp.Players) != 0 || len(prod.Calls("SearchPlayers")) != 1 {
		t.Errorf("an empty search found %v", resp.Players)
	}

	// One character is enough: there is a player called 1.
	request(t, "GET", "/api/players/search?q=b", "", http.StatusOK, &resp)
	if len(prod.Calls("SearchPlayers")) != 2 {
		t.Errorf("a one-letter search wasn't sent to start.gg")
	}
}

func TestSearchPlayersLoggedOut(t *testing.T) {
	setup(t, handlers{"GetParticipants": startggtest.JSON(octagon(false))})
	if err := players.Record(190, []players.Entry{{ID: "1", Tag: "Alice"}, {ID: "7", Tag: "Alicia"}}); err != nil {
		t.Fatal(err)
	}
	startggtest.InstallProd(t, map[string]startggtest.Handler{
		"SearchPlayers": startggtest.Error(startggprod.ErrNotLoggedIn),
		"GetPlayers":    startggtest.Error(startggprod.ErrNotLoggedIn),
	})
	var resp struct {
		Players []foundPlayer `json:"players"`
		Login   bool          `json:"login"`
	}
	request(t, "GET", "/api/players/search?q=ali", "", http.StatusOK, &resp)
	if !resp.Login || len(resp.Players) != 2 {
		t.Fatalf("got %+v, want both saved players and a login prompt", resp)
	}
	if !resp.Players[0].Registered || resp.Players[1].Registered {
		t.Errorf("registered = %v, %v; want Alice only", resp.Players[0].Registered, resp.Players[1].Registered)
	}
}

func TestAddAttendee(t *testing.T) {
	tests := []struct {
		name        string
		mainStarted bool
		body        string
		want        int
		wantBody    string
		// wantPlayer is the player sent to start.gg, or empty if nothing is.
		wantPlayer string
		wantEvent  float64
	}{
		{"player with an account", false, `{"playerId":"7","gamerTag":"Bobby","event":"ultimate-singles"}`,
			http.StatusOK, `"participantId":"600"`, `map[gamerTag:Bobby id:7]`, 31},
		{"player without an account", false, `{"prefix":"SEA","gamerTag":" New Guy ","event":"redemption-bracket"}`,
			http.StatusOK, `"event":"Redemption Bracket"`, `map[gamerTag:New Guy prefix:SEA]`, 32},
		{"main bracket started", true, `{"playerId":"7","gamerTag":"Bobby","event":"ultimate-singles"}`,
			http.StatusConflict, "already started", "", 0},
		{"redemption once main started", true, `{"playerId":"7","gamerTag":"Bobby","event":"redemption-bracket"}`,
			http.StatusOK, `"participantId":"600"`, `map[gamerTag:Bobby id:7]`, 32},
		{"already registered", false, `{"playerId":"1","gamerTag":"Alice","event":"ultimate-singles"}`,
			http.StatusConflict, "Alice is already registered", "", 0},
		{"guest with a registered tag", false, `{"gamerTag":"alice","event":"ultimate-singles"}`,
			http.StatusConflict, "someone named Alice", "", 0},
		{"unknown event", false, `{"gamerTag":"Bobby","event":"doubles"}`, http.StatusBadRequest, "no event", "", 0},
		{"no tag", false, `{"gamerTag":" ","event":"ultimate-singles"}`, http.StatusBadRequest, "tag", "", 0},
		{"bad player ID", false, `{"playerId":"x","gamerTag":"Bobby","event":"ultimate-singles"}`, http.StatusBadRequest, "unknown player", "", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dev := setup(t, handlers{"GetParticipants": startggtest.JSON(octagon(tt.mainStarted))})
			prod := startggtest.InstallProd(t, map[string]startggtest.Handler{
				"GetCurrentUser": startggtest.JSON(`{"currentUser":{"id":5}}`),
				"GetPassTypes":   startggtest.JSON(`{"tournament":{"registrationOptions":[{"visible":true,"values":[{"id":70}]}]}}`),
				"RegisterPlayer": startggtest.JSON(`{"registerPlayer":{"id":600}}`),
			})
			got := request(t, "POST", "/api/attendees", tt.body, tt.want, nil)
			if !strings.Contains(got, tt.wantBody) {
				t.Errorf("got %s, want it to contain %s", got, tt.wantBody)
			}
			calls := prod.Calls("RegisterPlayer")
			if tt.wantPlayer == "" {
				if len(calls) != 0 {
					t.Errorf("registered %v, want nothing sent", calls)
				}
				return
			}
			if len(calls) != 1 {
				t.Fatalf("%d registrations, want 1", len(calls))
			}
			fields := calls[0].Vars["fields"].(map[string]any)
			if fmt.Sprint(fields["player"]) != tt.wantPlayer {
				t.Errorf("sent player %v, want %s", fields["player"], tt.wantPlayer)
			}
			events, _ := json.Marshal(fields["events"])
			if want := fmt.Sprintf(`[{"eventId":%v,"paid":true}]`, tt.wantEvent); string(events) != want {
				t.Errorf("sent events %s, want %s", events, want)
			}
			if calls[0].Vars["tournamentId"] != float64(900) {
				t.Errorf("sent tournament %v, want 900", calls[0].Vars["tournamentId"])
			}
			// The new attendee shows without waiting for the list to expire.
			before := len(dev.Calls("GetParticipants"))
			request(t, "GET", "/api/attendees", "", http.StatusOK, nil)
			if len(dev.Calls("GetParticipants")) != before+1 {
				t.Error("the attendees weren't read again after adding")
			}
		})
	}
}

func TestAddAttendeeLoggedOut(t *testing.T) {
	setup(t, handlers{"GetParticipants": startggtest.JSON(octagon(false))})
	prod := startggtest.InstallProd(t, map[string]startggtest.Handler{
		"GetCurrentUser": startggtest.JSON(`{"currentUser":null}`),
	})
	got := request(t, "POST", "/api/attendees", `{"gamerTag":"New","event":"ultimate-singles"}`, http.StatusForbidden, nil)
	if !strings.Contains(got, `"login":true`) || len(prod.Calls("RegisterPlayer")) != 0 {
		t.Errorf("got %s, want a login prompt and nothing registered", got)
	}
}

func TestAttendeesRecordsPlayers(t *testing.T) {
	setup(t, handlers{"GetParticipants": startggtest.JSON(octagon(false))})
	request(t, "GET", "/api/attendees", "", http.StatusOK, nil)
	saved, err := players.All()
	if err != nil || len(saved) != 1 || saved[0].Tag != "Alice" || saved[0].Octagons[0] != 193 {
		t.Errorf("saved %+v, %v; want Alice in Octagon #193", saved, err)
	}
}

func TestSearchPlayersKeepsNearbyPastTheCut(t *testing.T) {
	setup(t, handlers{"GetParticipants": startggtest.JSON(octagon(false))})
	var nodes []string
	for i := range searchSize - 1 {
		nodes = append(nodes, found(100+i, fmt.Sprintf("Jay%d", i), "Paris", "", "France", false))
	}
	nodes = append(nodes, found(99, "Jay Seattle", "Seattle", "WA", "United States", false))
	prod := startggtest.InstallProd(t, map[string]startggtest.Handler{
		"SearchPlayers": startggtest.JSON(`{"players":{"nodes":[` + strings.Join(nodes, ",") + `]}}`),
	})
	var resp struct {
		Players []foundPlayer `json:"players"`
	}
	request(t, "GET", "/api/players/search?q=jay", "", http.StatusOK, &resp)
	if len(resp.Players) != maxFound || resp.Players[0].GamerTag != "Jay Seattle" {
		t.Errorf("got %d players, first %q; want %d, Jay Seattle first", len(resp.Players), resp.Players[0].GamerTag, maxFound)
	}
	if got := prod.Calls("SearchPlayers")[0].Vars["perPage"]; got != float64(searchSize) {
		t.Errorf("asked start.gg for %v players, want %d", got, searchSize)
	}
}

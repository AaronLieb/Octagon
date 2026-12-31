package server

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/AaronLieb/octagon/api/wire"
	"github.com/AaronLieb/octagon/characters"
	"github.com/AaronLieb/octagon/startgg/startggtest"
)

// sent describes the games of a save to start.gg as "winner p1Char-p2Char stocks-stocks", game by game.
func sent(t *testing.T, call startggtest.Call) string {
	t.Helper()
	data, _ := call.Vars["gameData"].([]any)
	var out []string
	for _, d := range data {
		g := d.(map[string]any)
		chars := map[float64]string{}
		selections, _ := g["selections"].([]any)
		for _, s := range selections {
			sel := s.(map[string]any)
			chars[sel["entrantId"].(float64)], _ = characters.Name(int(sel["characterId"].(float64)))
		}
		out = append(out, fmt.Sprintf("%v %s-%s %v-%v", g["winnerId"], chars[11], chars[22], g["entrant1Score"], g["entrant2Score"]))
	}
	return strings.Join(out, ", ")
}

func lastCall(t *testing.T, fake *startggtest.Fake, op string) startggtest.Call {
	t.Helper()
	calls := fake.Calls(op)
	if len(calls) == 0 {
		t.Fatalf("no %s", op)
	}
	return calls[len(calls)-1]
}

func manualFake(t *testing.T, state int) *startggtest.Fake {
	t.Helper()
	return streamFake(t, handlers{
		"GetReportableSet": startggtest.JSON(`{"set":` + onStream(1, state, 5) + `}`),
		"SaveSetProgress":  startggtest.JSON(`{}`),
		"ReportSet":        startggtest.JSON(`{}`),
	})
}

func watcherReport(games string, final bool) string {
	return fmt.Sprintf(`{"setId":1,"entrant1":11,"entrant2":22,"watcher":true,"progress":%v,"games":[%s]}`, !final, games)
}

func manualBody(games string) string {
	return `{"setId":1,"entrant1":11,"entrant2":22,"games":[` + games + `]}`
}

func TestManualGamesWinOverTheWatcher(t *testing.T) {
	fake := manualFake(t, 2)
	r := New()
	const game1 = `{"winner":1,"p1Char":"Mario","p2Char":"Fox","p1Stocks":2}`
	const game2 = `{"winner":2,"p1Char":"Mario","p2Char":"Fox","p2Stocks":1}`

	serve(t, r, "POST", "/api/sets/report", watcherReport(game1, false), http.StatusOK, nil)
	if got := sent(t, lastCall(t, fake, "SaveSetProgress")); got != "11 Mario-Fox 2-0" {
		t.Fatalf("watcher saved %s", got)
	}

	answer := manualResponse{}
	serve(t, r, "POST", "/api/stream/manual", manualBody(`{"game":1,"p2Char":"Pikachu"}`), http.StatusOK, &answer)
	if fmt.Sprint(answer.Games) != "[{1 Mario Pikachu 2 0}]" {
		t.Errorf("answered %v, want the TO's Pikachu over the watcher's Fox", answer.Games)
	}
	if got := sent(t, lastCall(t, fake, "SaveSetProgress")); got != "11 Mario-Pikachu 2-0" {
		t.Errorf("saved %s, want the TO's Pikachu", got)
	}

	serve(t, r, "POST", "/api/sets/report", watcherReport(game1+","+game2, false), http.StatusOK, nil)
	if got := sent(t, lastCall(t, fake, "SaveSetProgress")); got != "11 Mario-Pikachu 2-0, 22 Mario-Fox 0-1" {
		t.Errorf("after the watcher's next report, saved %s; want the TO's Pikachu kept", got)
	}

	serve(t, r, "POST", "/api/stream/manual", manualBody(`{"game":1,"p2Char":"Pikachu"},{"game":2,"winner":1,"p1Stocks":1}`), http.StatusOK, nil)
	serve(t, r, "POST", "/api/sets/report", watcherReport(game1+","+game2, false), http.StatusOK, nil)
	if got := sent(t, lastCall(t, fake, "SaveSetProgress")); got != "11 Mario-Pikachu 2-0, 11 Mario-Fox 1-0" {
		t.Errorf("saved %s, want game 2 won by player 1 with 1 stock, as the TO said", got)
	}

	var page wire.StreamResponse
	serve(t, r, "GET", "/api/stream?stream=5", "", http.StatusOK, &page)
	if fmt.Sprint(page.Manual) != "[{1 0 0 0  Pikachu} {2 1 1 0  }]" || fmt.Sprint(page.Watched) != "[{1 Mario Fox 2 0} {2 Mario Fox 0 1}]" {
		t.Errorf("stream page manual %v, watched %v", page.Manual, page.Watched)
	}

	answer = manualResponse{}
	serve(t, r, "POST", "/api/stream/manual", manualBody(`{"game":2,"winner":1,"p1Stocks":1}`), http.StatusOK, &answer)
	if fmt.Sprint(answer.Games) != "[{1 Mario Fox 2 0} {1 Mario Fox 1 0}]" {
		t.Errorf("after clearing the character, answered %v; want the watcher's Fox back", answer.Games)
	}
	answer = manualResponse{}
	serve(t, r, "POST", "/api/stream/manual", manualBody(``), http.StatusOK, &answer)
	if fmt.Sprint(answer.Games) != "[{1 Mario Fox 2 0} {2 Mario Fox 0 1}]" || len(answer.Manual) != 0 {
		t.Errorf("after clearing the result, answered %v %v; want the watcher's game 2 back", answer.Games, answer.Manual)
	}
	if got := sent(t, lastCall(t, fake, "SaveSetProgress")); got != "11 Mario-Fox 2-0, 22 Mario-Fox 0-1" {
		t.Errorf("saved %s, want the watcher's games", got)
	}
}

func TestManualGamesInTheFinalReport(t *testing.T) {
	const won1 = `{"winner":1,"p1Char":"Mario","p2Char":"Fox","p1Stocks":1}`
	const won2 = `{"winner":2,"p1Char":"Mario","p2Char":"Fox","p2Stocks":1}`
	tests := []struct {
		name, first, manual, watched string
		final                        bool
		want                         string // ReportSet, else SaveSetProgress
		reported                     bool
	}{
		{"the TO's result finishes the set", won1 + "," + won2, `{"game":2,"winner":1}`, won1 + "," + won2 + "," + won1, false,
			"11 Mario-Fox 1-0, 11 Mario-Fox 0-0, 11 Mario-Fox 1-0", true},
		{"the TO's result unfinishes the set", won1 + "," + won1, `{"game":3,"winner":2}`, won1 + "," + won1 + "," + won1, true,
			"11 Mario-Fox 1-0, 11 Mario-Fox 1-0, 22 Mario-Fox 0-0", false},
		{"the TO's characters are reported", won1, `{"game":1,"p1Char":"Luigi"},{"game":3,"p2Char":"Falco"}`, won1 + "," + won1 + "," + won1, true,
			"11 Luigi-Fox 1-0, 11 Mario-Fox 1-0, 11 Mario-Falco 1-0", true},
		{"games after the TO's win are dropped", won1 + "," + won1, `{"game":3,"winner":1}`, won1 + "," + won1 + "," + won2 + "," + won1, true,
			"11 Mario-Fox 1-0, 11 Mario-Fox 1-0, 11 Mario-Fox 0-0", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := manualFake(t, 2)
			r := New()
			serve(t, r, "POST", "/api/sets/report", watcherReport(tt.first, false), http.StatusOK, nil)
			serve(t, r, "POST", "/api/stream/manual", manualBody(tt.manual), http.StatusOK, nil)
			serve(t, r, "POST", "/api/sets/report", watcherReport(tt.watched, tt.final), http.StatusOK, nil)
			if reported := len(fake.Calls("ReportSet")) == 1; reported != tt.reported {
				t.Fatalf("reported %v, want %v", reported, tt.reported)
			}
			op := "SaveSetProgress"
			if tt.reported {
				op = "ReportSet"
			}
			if got := sent(t, lastCall(t, fake, op)); got != tt.want {
				t.Errorf("%s %s, want %s", op, got, tt.want)
			}
			var page wire.StreamResponse
			serve(t, r, "GET", "/api/stream?stream=5", "", http.StatusOK, &page)
			if forgot := len(page.Manual) == 0; forgot != tt.reported {
				t.Errorf("manual games %v after the report", page.Manual)
			}
		})
	}
}

func TestManualGamesBeforeTheWatcher(t *testing.T) {
	fake := manualFake(t, 2)
	r := New()
	answer := manualResponse{}
	serve(t, r, "POST", "/api/stream/manual", manualBody(`{"game":1,"p1Char":"Mario"},{"game":3,"winner":2,"p2Stocks":2}`), http.StatusOK, &answer)
	if fmt.Sprint(answer.Games) != "[{1 Mario  1 0} {2   0 1} {2   0 2}]" {
		t.Errorf("answered %v, want start.gg's games with the TO's over them", answer.Games)
	}
	answer = manualResponse{}
	serve(t, r, "POST", "/api/stream/manual", manualBody(``), http.StatusOK, &answer)
	if fmt.Sprint(answer.Games) != "[{1   1 0} {2   0 1}]" {
		t.Errorf("after clearing, answered %v; want start.gg's games as they were", answer.Games)
	}
	if got := sent(t, lastCall(t, fake, "SaveSetProgress")); got != "11 - 1-0, 22 - 0-1" {
		t.Errorf("saved %s", got)
	}
	if n := len(fake.Calls("GetSetGames")); n != 1 {
		t.Errorf("read start.gg's games %d times, want once", n)
	}
}

func TestManualGamesRejects(t *testing.T) {
	tests := []struct {
		name, body  string
		state, want int
	}{
		{"a game after a gap", manualBody(`{"game":4,"winner":1}`), 2, http.StatusBadRequest},
		{"a game after the set was won", manualBody(`{"game":3,"winner":1},{"game":4,"winner":1},{"game":5,"winner":1}`), 2, http.StatusBadRequest},
		{"game 6", manualBody(`{"game":6,"p1Char":"Mario"}`), 2, http.StatusBadRequest},
		{"a game twice", manualBody(`{"game":1,"p1Char":"Mario"},{"game":1,"p2Char":"Fox"}`), 2, http.StatusBadRequest},
		{"a misspelt character", manualBody(`{"game":1,"p1Char":"Marioo"}`), 2, http.StatusBadRequest},
		{"stocks without a winner", manualBody(`{"game":1,"p1Stocks":2}`), 2, http.StatusBadRequest},
		{"a winner with no stocks", manualBody(`{"game":1,"winner":1,"p2Stocks":2}`), 2, http.StatusBadRequest},
		{"a winner who is no one", manualBody(`{"game":1,"winner":3}`), 2, http.StatusBadRequest},
		{"a reported set", manualBody(`{"game":1,"p1Char":"Mario"}`), 3, http.StatusConflict},
		{"other players", `{"setId":1,"entrant1":11,"entrant2":33,"games":[]}`, 2, http.StatusConflict},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := manualFake(t, tt.state)
			serve(t, New(), "POST", "/api/stream/manual", tt.body, tt.want, nil)
			if n := len(fake.Calls("SaveSetProgress")); n != 0 {
				t.Errorf("saved %d times anyway", n)
			}
		})
	}
}

func TestMerge(t *testing.T) {
	watched := []wire.Game{{Winner: 1, P1Char: "Mario", P2Char: "Fox", P1Stocks: 2}, {Winner: 2, P1Char: "Mario", P2Char: "Fox", P2Stocks: 1}}
	tests := []struct {
		name   string
		manual []wire.ManualGame
		want   string
	}{
		{"nothing by hand", nil, "[{1 Mario Fox 2 0} {2 Mario Fox 0 1}]"},
		{"the same winner keeps the watcher's stocks", []wire.ManualGame{{Game: 1, Winner: 1}}, "[{1 Mario Fox 2 0} {2 Mario Fox 0 1}]"},
		{"the same winner with stocks", []wire.ManualGame{{Game: 1, Winner: 1, P1Stocks: 3}}, "[{1 Mario Fox 3 0} {2 Mario Fox 0 1}]"},
		{"another winner drops the stocks", []wire.ManualGame{{Game: 2, Winner: 1}}, "[{1 Mario Fox 2 0} {1 Mario Fox 0 0}]"},
		{"one character", []wire.ManualGame{{Game: 2, P2Char: "Falco"}}, "[{1 Mario Fox 2 0} {2 Mario Falco 0 1}]"},
		{"a game the watcher hasn't seen", []wire.ManualGame{{Game: 3, Winner: 2, P1Char: "Luigi"}}, "[{1 Mario Fox 2 0} {2 Mario Fox 0 1} {2 Luigi  0 0}]"},
		{"characters for a game not played yet wait", []wire.ManualGame{{Game: 3, P1Char: "Luigi"}}, "[{1 Mario Fox 2 0} {2 Mario Fox 0 1}]"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := merge(watched, tt.manual)
			if err != nil || fmt.Sprint(got) != tt.want {
				t.Errorf("merge = %v, %v; want %s", got, err, tt.want)
			}
		})
	}
	got, err := merge(watched, []wire.ManualGame{{Game: 2, P1Char: "Luigi"}, {Game: 4, Winner: 1}})
	if err == nil || fmt.Sprint(got) != "[{1 Mario Fox 2 0} {2 Luigi Fox 0 1}]" {
		t.Errorf("merge past a gap = %v, %v; want the games before it and an error", got, err)
	}
}

func TestRebaseKeepsWhatTheWatcherSaw(t *testing.T) {
	old := []wire.Game{{Winner: 1, P1Char: "Mario", P2Char: "Fox"}}
	merged := []wire.Game{{Winner: 1, P1Char: "Mario", P2Char: "Pikachu"}}
	reported := []wire.Game{merged[0], {Winner: 2, P1Char: "Mario", P2Char: "Fox"}}
	if got := fmt.Sprint(rebase(old, reported, merged)); got != "[{1 Mario Fox 0 0} {2 Mario Fox 0 0}]" {
		t.Errorf("rebase = %s, want the watcher's game 1 kept over the one it took from start.gg", got)
	}
	reported[0].P2Char = "Falco"
	if got := fmt.Sprint(rebase(old, reported, merged)); got != "[{1 Mario Falco 0 0} {2 Mario Fox 0 0}]" {
		t.Errorf("rebase = %s, want what the watcher now sees", got)
	}
}

func TestManualGamesInABestOf3(t *testing.T) {
	fake := manualFake(t, 2)
	r := New()
	serve(t, r, "POST", "/api/stream/watchers/bestof", `{"setId":1,"bestOf":3}`, http.StatusOK, nil)
	const won1 = `{"winner":1,"p1Char":"Mario","p2Char":"Fox","p1Stocks":1}`
	const won2 = `{"winner":2,"p1Char":"Mario","p2Char":"Fox","p2Stocks":1}`
	serve(t, r, "POST", "/api/sets/report", watcherReport(won1, false), http.StatusOK, nil)
	serve(t, r, "POST", "/api/stream/manual", manualBody(`{"game":2,"winner":1},{"game":3,"winner":1}`), http.StatusBadRequest, nil)
	serve(t, r, "POST", "/api/stream/manual", manualBody(`{"game":2,"winner":1}`), http.StatusOK, nil)
	if len(fake.Calls("ReportSet")) != 0 {
		t.Fatal("a game entered by hand reported the set")
	}
	serve(t, r, "POST", "/api/sets/report", watcherReport(won1+","+won2+","+won1, false), http.StatusOK, nil)
	if got := sent(t, lastCall(t, fake, "ReportSet")); got != "11 Mario-Fox 1-0, 11 Mario-Fox 0-0" {
		t.Errorf("reported %s, want 2 - 0 with the TO's game 2, and the watcher's game 3 dropped", got)
	}
}

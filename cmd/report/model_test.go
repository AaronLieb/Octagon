package report

import (
	"context"
	"errors"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/AaronLieb/octagon/startgg/startggtest"
	tea "github.com/charmbracelet/bubbletea"
)

var testSets = []Set{
	{ID: 100, Entrant1: 11, Entrant2: 12, Player1: Player{Name: "Alice"}, Player2: Player{Name: "Bob"}, Round: "WR1"},
	{ID: 200, Entrant1: 21, Entrant2: 22, Player1: Player{Name: "Carol"}, Player2: Player{Name: "Dave"}, Round: "WR1"},
}

var namedKeys = map[string]tea.KeyType{
	"enter": tea.KeyEnter, "esc": tea.KeyEsc, "down": tea.KeyDown, "backspace": tea.KeyBackspace, "ctrl+c": tea.KeyCtrlC,
}

// press sends keys in order. Anything that isn't a named key is typed as text.
func press(m Model, keys ...string) Model {
	for _, key := range keys {
		msg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)}
		if k, ok := namedKeys[key]; ok {
			msg = tea.KeyMsg{Type: k}
		}
		next, _ := m.Update(msg)
		m = next.(Model)
	}
	return m
}

func TestReportWithCharacters(t *testing.T) {
	fake := startggtest.Install(t, map[string]startggtest.Handler{"ReportSet": startggtest.JSON(`{}`)})
	m := press(NewModel(context.Background(), testSets),
		"enter", "J", "Mario", "enter", "K", "Random", "enter", "j", "k", "j", "enter")

	if m.state != stateComplete || !m.success {
		t.Fatalf("state = %v, error = %q", m.state, m.error)
	}
	vars := fake.Calls("ReportSet")[0].Vars
	if vars["setId"] != float64(100) || vars["winnerId"] != float64(11) {
		t.Errorf("reported %v", vars)
	}
	for i, r := range m.gameResults[:3] {
		if r.P1CharID != 1302 || r.P2CharID != 1746 {
			t.Errorf("game %d characters = %d, %d; want Mario and Random", i+1, r.P1CharID, r.P2CharID)
		}
	}
}

// Regression: backing out to pick a different set kept the first set's
// characters, which were then reported for the wrong players.
func TestCharactersDoNotCarryOverToAnotherSet(t *testing.T) {
	m := press(NewModel(context.Background(), testSets), "enter", "J", "Mario", "enter", "j", "esc", "down", "enter", "j")
	if m.selectedSet.ID != 200 {
		t.Fatalf("selected set %d, want 200", m.selectedSet.ID)
	}
	if got := m.gameResults[0]; got != (GameResult{Winner: 1}) {
		t.Errorf("first game = %+v, want no characters", got)
	}
}

func TestInvalidScoreIsNotReported(t *testing.T) {
	fake := startggtest.Install(t, nil)
	m := press(NewModel(context.Background(), testSets), "enter", "j", "enter")
	if m.state != stateReportGames || !strings.Contains(m.View(), "invalid score") {
		t.Errorf("state = %v, view:\n%s", m.state, m.View())
	}
	if len(fake.Calls("ReportSet")) != 0 {
		t.Error("reported an unfinished set")
	}
}

func TestFailedReportCanBeRetried(t *testing.T) {
	startggtest.Install(t, map[string]startggtest.Handler{"ReportSet": startggtest.Error(errors.New("start.gg is down"))})
	m := press(NewModel(context.Background(), testSets), "enter", "j", "j", "enter")
	if m.state != stateReportGames || !strings.Contains(m.View(), "start.gg is down") {
		t.Errorf("state = %v, view:\n%s", m.state, m.View())
	}

	startggtest.Install(t, map[string]startggtest.Handler{"ReportSet": startggtest.JSON(`{}`)})
	if m = press(m, "enter"); m.state != stateComplete {
		t.Errorf("retry failed: %s", m.error)
	}
}

func TestUndoAndGameLimit(t *testing.T) {
	m := press(NewModel(context.Background(), testSets), "enter", "backspace", "j", "k", "backspace")
	if m.currentGame != 1 || m.gameResults[1].Winner != 0 {
		t.Errorf("after undo: game %d, results %+v", m.currentGame, m.gameResults)
	}
	if m = press(m, "j", "j", "j", "j", "j", "j", "J"); m.currentGame != 5 || m.state != stateReportGames {
		t.Errorf("a sixth game was allowed: game %d, state %v", m.currentGame, m.state)
	}
}

func TestLongNamesAreCutBetweenCharacters(t *testing.T) {
	sets := []Set{{Player1: Player{Name: strings.Repeat("é", 30)}, Player2: Player{Name: strings.Repeat("あ", 30)}}}
	if view := press(NewModel(context.Background(), sets), "enter").View(); !utf8.ValidString(view) || strings.ContainsRune(view, utf8.RuneError) {
		t.Error("a name was cut in the middle of a character")
	}
}

func TestQuit(t *testing.T) {
	m := NewModel(context.Background(), testSets)
	if _, cmd := m.Update(tea.KeyMsg{Type: tea.KeyCtrlC}); cmd == nil {
		t.Error("ctrl+c did nothing")
	}
}

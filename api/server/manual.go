package server

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"sync"

	"github.com/AaronLieb/octagon/api/wire"
	"github.com/AaronLieb/octagon/characters"
	"github.com/AaronLieb/octagon/tournament"
	"github.com/charmbracelet/log"
	"github.com/gin-gonic/gin"
)

// maxGames is a best of 5's.
const maxGames = 5

// manualGames keeps what TOs entered by hand for sets on stream, so it wins
// over the watcher's reports. It is in memory only, like the watchers.
type manualGames struct {
	mu   sync.Mutex
	sets map[int]*manualSet
}

type manualSet struct {
	// saving is held across a set's start.gg saves, so they land in the order they were merged.
	saving sync.Mutex
	games  []wire.ManualGame
	// watched is what a TO's games go over: the watcher's last report, else
	// what start.gg had before the first game entered by hand. nil if neither.
	watched []wire.Game
	merged  []wire.Game // as last saved
}

func newManualGames() *manualGames { return &manualGames{sets: map[int]*manualSet{}} }

func (m *manualGames) set(setID int) *manualSet {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.sets[setID]
	if !ok {
		s = &manualSet{}
		m.sets[setID] = s
	}
	return s
}

// of returns a set's games entered by hand and the games they go over, nil if none.
func (m *manualGames) of(setID int) ([]wire.ManualGame, []wire.Game) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.sets[setID]
	if !ok {
		return []wire.ManualGame{}, nil
	}
	return slices.Clone(s.games), slices.Clone(s.watched)
}

func (m *manualGames) forget(setID int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.sets, setID)
}

// fromWatcher merges what a TO entered by hand over the watcher's games, and
// says whether they finish a set played to toWin wins. The caller holds s.saving.
func (s *manualSet) fromWatcher(games []wire.Game, final bool, toWin int) ([]wire.Game, bool) {
	s.watched = rebase(s.watched, games, s.merged)
	// A TO's game after one no one has a winner for waits for it.
	merged, _ := merge(s.watched, s.games)
	merged = merged[:decidedAt(merged, toWin)]
	final = (final || decided(merged, toWin)) && tournament.ValidateSetScore(gameResultsOf(merged)) == nil
	return merged, final
}

// rebase keeps the watcher's own game where it reports one it took from
// start.gg, which has a TO's games in it: else clearing a TO's game couldn't
// go back to what the watcher saw.
func rebase(old, reported, merged []wire.Game) []wire.Game {
	out := slices.Clone(reported)
	for i := range out {
		if i < len(old) && i < len(merged) && out[i] == merged[i] {
			out[i] = old[i]
		}
	}
	return out
}

// merge puts a TO's games over the watched ones. A TO's result replaces the
// winner and stocks together; each character is replaced on its own. If a
// game has no winner before one of a TO's, it returns the games before it.
func merge(watched []wire.Game, manual []wire.ManualGame) ([]wire.Game, error) {
	byGame := map[int]wire.ManualGame{}
	last := len(watched)
	for _, m := range manual {
		byGame[m.Game] = m
		if m.Winner != 0 {
			last = max(last, m.Game)
		}
	}
	out := make([]wire.Game, 0, last)
	for n := 1; n <= last; n++ {
		var g wire.Game
		if n <= len(watched) {
			g = watched[n-1]
		}
		m := byGame[n]
		switch {
		case m.Winner == 0 && n > len(watched):
			return out, fmt.Errorf("enter who won game %d before game %d", n, last)
		case m.Winner != 0 && (m.Winner != g.Winner || m.P1Stocks != 0 || m.P2Stocks != 0):
			g.Winner, g.P1Stocks, g.P2Stocks = m.Winner, m.P1Stocks, m.P2Stocks
		}
		if m.P1Char != "" {
			g.P1Char = m.P1Char
		}
		if m.P2Char != "" {
			g.P2Char = m.P2Char
		}
		out = append(out, g)
	}
	return out, nil
}

// toWin is how many games win a best of bestOf.
func toWin(bestOf int) int { return bestOf/2 + 1 }

// decidedAt is how many games were played when a player won toWin: all of them if no one has.
func decidedAt(games []wire.Game, toWin int) int {
	var wins [3]int
	for i, g := range games {
		wins[g.Winner]++
		if wins[1] == toWin || wins[2] == toWin {
			return i + 1
		}
	}
	return len(games)
}

func decided(games []wire.Game, toWin int) bool {
	n := decidedAt(games, toWin)
	return n > 0 && n == len(games) && (countWinner(games, 1) == toWin || countWinner(games, 2) == toWin)
}

func countWinner(games []wire.Game, e wire.Entrant) int {
	n := 0
	for _, g := range games {
		if g.Winner == e {
			n++
		}
	}
	return n
}

// checkManual refuses games a TO couldn't have meant, and drops empty ones.
func checkManual(games []wire.ManualGame) ([]wire.ManualGame, error) {
	out := []wire.ManualGame{}
	seen := map[int]bool{}
	for _, g := range games {
		switch {
		case g.Game < 1 || g.Game > maxGames:
			return nil, fmt.Errorf("a set has games 1 to %d", maxGames)
		case seen[g.Game]:
			return nil, fmt.Errorf("game %d is given twice", g.Game)
		case g.Winner != 0 && g.Winner != wire.Entrant1 && g.Winner != wire.Entrant2:
			return nil, fmt.Errorf("game %d's winner must be player 1 or 2", g.Game)
		case g.P1Stocks < 0 || g.P2Stocks < 0 || g.P1Stocks > maxStocks || g.P2Stocks > maxStocks:
			return nil, fmt.Errorf("a player has 0 to %d stocks left", maxStocks)
		case g.Winner == 0 && (g.P1Stocks != 0 || g.P2Stocks != 0):
			return nil, fmt.Errorf("game %d has stocks but no winner", g.Game)
		case g.Winner == wire.Entrant1 && g.P1Stocks == 0 && g.P2Stocks != 0, g.Winner == wire.Entrant2 && g.P2Stocks == 0 && g.P1Stocks != 0:
			return nil, fmt.Errorf("game %d's winner has no stocks left", g.Game)
		}
		for _, name := range []string{g.P1Char, g.P2Char} {
			if err := checkCharacter(name); err != nil {
				return nil, err
			}
		}
		seen[g.Game] = true
		if g != (wire.ManualGame{Game: g.Game}) {
			out = append(out, g)
		}
	}
	slices.SortFunc(out, func(a, b wire.ManualGame) int { return a.Game - b.Game })
	return out, nil
}

func checkCharacter(name string) error {
	if name == "" {
		return nil
	}
	id, ok := characters.GetCharacterID(name)
	if known, _ := characters.Name(id); !ok || known != name {
		return fmt.Errorf("unknown character %q: pick one from the list", name)
	}
	return nil
}

func gameResultsOf(games []wire.Game) []tournament.GameResult {
	out := make([]tournament.GameResult, len(games))
	for i, g := range games {
		p1, _ := characters.GetCharacterID(g.P1Char)
		p2, _ := characters.GetCharacterID(g.P2Char)
		out[i] = tournament.GameResult{
			Winner: int(g.Winner), P1Char: g.P1Char, P2Char: g.P2Char, P1CharID: p1, P2CharID: p2,
			P1Stocks: g.P1Stocks, P2Stocks: g.P2Stocks,
		}
	}
	return out
}

type manualRequest struct {
	SetID    int `json:"setId" binding:"required"`
	Entrant1 int `json:"entrant1" binding:"required"`
	Entrant2 int `json:"entrant2" binding:"required"`
	// Games replace all the set's games entered by hand.
	Games []wire.ManualGame `json:"games"`
}

type manualResponse struct {
	Games  []wire.Game       `json:"games"`
	Manual []wire.ManualGame `json:"manual"`
}

// manual saves what a TO entered by hand for the set on stream, merged over the watcher's games.
func (h *streamHandler) manual(c *gin.Context) {
	var req manualRequest
	if !bindJSON(c, &req) {
		return
	}
	games, err := checkManual(req.Games)
	if err != nil {
		badRequest(c, err.Error())
		return
	}
	set, ok := h.sets.currentSet(c, req.SetID, req.Entrant1, req.Entrant2)
	if !ok {
		return
	}
	if set.State == tournament.StateCompleted {
		h.sets.changed()
		alreadyReported(c, "this set has already been reported: correct it from the report page")
		return
	}
	s := h.sets.manual.set(set.ID)
	s.saving.Lock()
	defer s.saving.Unlock()
	ctx := context.WithoutCancel(c.Request.Context())
	watched := s.watched
	if watched == nil {
		saved, err := tournament.FetchSavedGames(ctx, set)
		if err != nil {
			serverError(c, "fetch games", err)
			return
		}
		watched = gameResults(saved)
	}
	merged, err := merge(watched, games)
	if err != nil {
		badRequest(c, err.Error())
		return
	}
	if n := decidedAt(merged, toWin(h.watchers.bestOfSet(set))); n < len(merged) {
		badRequest(c, fmt.Sprintf("the set was won in game %d, so there's no game %d: change a winner back first", n, n+1))
		return
	}
	results := gameResultsOf(merged)
	err = tournament.SaveProgress(ctx, set, results)
	h.sets.changed()
	if err != nil {
		serverError(c, "save games", err)
		return
	}
	s.games, s.watched, s.merged = games, watched, merged
	rememberCharacters(set, results)
	log.Info("Games entered by hand", "set", set.ID, "manual", games)
	c.JSON(http.StatusOK, manualResponse{Games: merged, Manual: games})
}

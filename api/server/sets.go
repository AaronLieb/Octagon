package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/AaronLieb/octagon/cache"
	"github.com/AaronLieb/octagon/characters"
	"github.com/AaronLieb/octagon/played"
	"github.com/AaronLieb/octagon/startgg"
	startggprod "github.com/AaronLieb/octagon/startgg/prod"
	"github.com/AaronLieb/octagon/tournament"
	"github.com/charmbracelet/log"
	"github.com/gin-gonic/gin"
)

const (
	// setsTTL is under the report page's refresh interval, so open pages share start.gg requests.
	setsTTL = 5 * time.Second
	// slugTTL bounds how long last week's tournament shows after "octagon" moves on.
	slugTTL    = time.Minute
	streamsTTL = time.Minute
	// streamTTL only delays changes made outside this API: changes through it clear the memos.
	streamTTL = 15 * time.Second
	maxStocks = 99
	seedsTTL  = time.Minute
	// staleSeedsAge is how often seeds that don't fit the bracket are read again.
	staleSeedsAge = 10 * time.Second
)

type setResponse struct {
	ID           int    `json:"id"`
	Player1      player `json:"player1"`
	Player2      player `json:"player2"`
	Round        string `json:"round"`
	State        int    `json:"state"`
	Entrant1     int    `json:"entrant1"`
	Entrant2     int    `json:"entrant2"`
	P1Char       string `json:"p1Char,omitempty"`
	P2Char       string `json:"p2Char,omitempty"`
	IsRedemption bool   `json:"isRedemption"`
	Event        string `json:"event,omitempty"`
	// SideBracket is empty in singles and redemption.
	SideBracket string `json:"sideBracket,omitempty"`
	// Pool is empty when the bracket has one pool.
	Pool      string             `json:"pool,omitempty"`
	StartedAt *time.Time         `json:"startedAt,omitempty"`
	Waiting   []string           `json:"waiting,omitempty"`
	Stream    *tournament.Stream `json:"stream,omitempty"`
}

type player struct {
	Name string `json:"name"`
	ID   int    `json:"id"`
}

type gameResult struct {
	Winner int    `json:"winner"`
	P1Char string `json:"p1Char"`
	P2Char string `json:"p2Char"`
	// Stocks left, 0 for the loser; both missing if unknown.
	P1Stocks int `json:"p1Stocks,omitempty"`
	P2Stocks int `json:"p2Stocks,omitempty"`
}

func gameResults(games []tournament.GameResult) []gameResult {
	out := make([]gameResult, len(games))
	for i, g := range games {
		out[i] = gameResult{Winner: g.Winner, P1Char: g.P1Char, P2Char: g.P2Char, P1Stocks: g.P1Stocks, P2Stocks: g.P2Stocks}
	}
	return out
}

// reportSetRequest carries the entrants the client saw, because winners are given as 1 or 2.
type reportSetRequest struct {
	SetID    int          `json:"setId"`
	Entrant1 int          `json:"entrant1"`
	Entrant2 int          `json:"entrant2"`
	Replace  bool         `json:"replace"`
	DQ       int          `json:"dq"` // 1 or 2; Games is then ignored
	Progress bool         `json:"progress"`
	Games    []gameResult `json:"games"`
}

type setsHandler struct {
	slugs   *memo[string]
	sets    *memo[tournament.EventSets]
	streams *memo[[]tournament.Stream]
	queues  *memo[map[int][]int]
	games   *memo[[]tournament.GameResult]
	seeds   *memo[tournament.Seeds]
	side    *memo[[]tournament.Event]
	session *sessionHandler
}

// sideTTL is short because a TO can add a side bracket during the night.
const sideTTL = time.Minute

func newSetsHandler(session *sessionHandler) *setsHandler {
	return &setsHandler{
		slugs:   newMemo[string](slugTTL),
		sets:    newMemo[tournament.EventSets](setsTTL),
		streams: newMemo[[]tournament.Stream](streamsTTL),
		queues:  newMemo[map[int][]int](streamTTL),
		games:   newMemo[[]tournament.GameResult](streamTTL),
		seeds:   newMemo[tournament.Seeds](seedsTTL),
		side:    newMemo[[]tournament.Event](sideTTL),
		session: session,
	}
}

type eventRef struct {
	Event string `json:"event"`
	Title string `json:"title"`
	// Phase is empty for the bracket itself.
	Phase string `json:"phase,omitempty"`
}

type tournamentSets struct {
	sets      []tournament.Set
	building  []string // events start.gg is still making the sets of
	startable []eventRef
	brackets  []eventBracket
	warning   string
	// fetchedAt is the oldest event's fetch time: old when start.gg failed and stale sets were served.
	fetchedAt time.Time
}

type eventBracket struct {
	Event string             `json:"event"`
	Title string             `json:"title"`
	Sets  []bracketSetResult `json:"sets"`
}

type bracketSetResult struct {
	ID string `json:"id"` // like "preview_1_2" until its phase starts
	// SetID is 0 until the set has both players.
	SetID     int                `json:"setId,omitempty"`
	Round     int                `json:"round"` // negative in losers
	RoundText string             `json:"roundText"`
	Phase     string             `json:"phase"`
	Pool      string             `json:"pool,omitempty"`
	State     int                `json:"state"`
	Winner    int                `json:"winner,omitempty"`
	Scores    []string           `json:"scores,omitempty"`
	StartedAt *time.Time         `json:"startedAt,omitempty"`
	Stream    *tournament.Stream `json:"stream,omitempty"`
	Slots     [2]bracketSlot     `json:"slots"`
}

type bracketSlot struct {
	Player   *player `json:"player,omitempty"`
	Entrant  int     `json:"entrant,omitempty"`
	Seed     int     `json:"seed,omitempty"`
	From     string  `json:"from,omitempty"`
	SeedID   string  `json:"seedId,omitempty"`   // Top 16 slots only
	FromPool string  `json:"fromPool,omitempty"` // Top 16 slots only
	// FromSet is the pool set whose winner, or loser if FromLoser, plays here, as start.gg has it.
	FromSet   string `json:"fromSet,omitempty"`
	FromLoser bool   `json:"fromLoser,omitempty"`
}

func bracketResult(sets []tournament.BracketSet) []bracketSetResult {
	out := make([]bracketSetResult, len(sets))
	for i, set := range sets {
		r := bracketSetResult{
			ID: set.ID, SetID: set.SetID, Round: set.Round, RoundText: set.RoundText,
			Phase: set.Phase, Pool: set.Pool, State: set.State, Winner: set.Winner,
		}
		if set.Scores != [2]string{} {
			r.Scores = set.Scores[:]
		}
		if !set.StartedAt.IsZero() {
			r.StartedAt = &set.StartedAt
		}
		if set.Stream.ID != 0 {
			r.Stream = &set.Stream
		}
		for j, slot := range set.Slots {
			r.Slots[j] = bracketSlot{Entrant: slot.Entrant, Seed: slot.Seed, From: slot.From, SeedID: slot.SeedID, FromPool: slot.FromPool,
				FromSet: slot.FromSet, FromLoser: slot.FromLoser}
			if slot.Player.ID != 0 {
				r.Slots[j].Player = &player{Name: slot.Player.Name, ID: slot.Player.ID}
			}
		}
		out[i] = r
	}
	return out
}

// events are singles, redemption, then the side brackets, which are left out with a warning if they can't be listed.
func (h *setsHandler) events(ctx context.Context, tournamentSlug string) ([]tournament.Event, string) {
	events := []tournament.Event{
		{Slug: startgg.EventUltimateSingles, Name: "Ultimate Singles"},
		{Slug: startgg.EventRedemptionBracket, Name: "Redemption Bracket"},
	}
	side, err := h.side.get(ctx, tournamentSlug, func(ctx context.Context) ([]tournament.Event, error) {
		return tournament.SideEvents(ctx, tournamentSlug)
	})
	if err != nil {
		log.Error("failed to list side brackets", "tournament", tournamentSlug, "err", err)
		return events, "Couldn't load the side brackets, so their sets are missing from this list."
	}
	return append(events, side...), ""
}

func isSide(event string) bool {
	return event != startgg.EventUltimateSingles && event != startgg.EventRedemptionBracket
}

// fetch returns the sets of a tournament's events, with a warning if only some fail.
func (h *setsHandler) fetch(ctx context.Context, tournamentSlug string, includeCompleted, withBrackets bool) (tournamentSets, error) {
	var out tournamentSets
	list, warning := h.events(ctx, tournamentSlug)
	out.warning = warning
	events := make([]struct{ name, title string }, len(list))
	for i, e := range list {
		events[i].name, events[i].title = e.Slug, e.Name
	}
	results := make([]tournament.EventSets, len(events))
	errs := make([]error, len(events))
	fetched := make([]time.Time, len(events))

	var wg sync.WaitGroup
	for i, event := range events {
		wg.Add(1)
		go func() {
			defer wg.Done()
			// Completed sets are always fetched, so pages with and without them share one answer.
			slug := startgg.EventSlug(tournamentSlug, event.name)
			results[i], fetched[i], errs[i] = h.sets.getAt(ctx, slug, func(ctx context.Context) (tournament.EventSets, error) {
				return tournament.FetchEventSets(ctx, slug, true)
			})
			if withBrackets && errs[i] == nil && len(results[i].Bracket) > 0 {
				fetch := func(ctx context.Context) (tournament.Seeds, error) { return tournament.FetchSeeds(ctx, slug) }
				seeds, err := h.seeds.get(ctx, slug, fetch)
				// Seeds read before a Top 16 started name its bye sets by their old IDs.
				if err == nil && seeds.Stale(results[i].Bracket) && h.seeds.forget(slug, staleSeedsAge) {
					seeds, err = h.seeds.get(ctx, slug, fetch)
				}
				if err != nil {
					log.Warn("failed to fetch seeds", "event", slug, "err", err)
				}
				results[i].Bracket = seeds.Apply(results[i].Bracket)
			}
			if isSide(event.name) {
				results[i].Sets = slices.Clone(results[i].Sets)
				for j := range results[i].Sets {
					results[i].Sets[j].SideBracket = event.title
				}
			}
			if !includeCompleted {
				results[i].Sets = slices.DeleteFunc(slices.Clone(results[i].Sets), func(s tournament.Set) bool {
					return s.State == tournament.StateCompleted
				})
			}
		}()
	}
	wg.Wait()

	failed := 0
	for i, event := range events {
		if errs[i] != nil {
			log.Error("failed to fetch sets", "event", event.name, "err", errs[i])
			out.warning = "Couldn't load the " + event.title + " sets, so they're missing from this list."
			failed++
		}
		if errs[i] == nil && (out.fetchedAt.IsZero() || fetched[i].Before(out.fetchedAt)) {
			out.fetchedAt = fetched[i]
		}
		out.sets = append(out.sets, results[i].Sets...)
		if withBrackets && len(results[i].Bracket) > 0 {
			out.brackets = append(out.brackets, eventBracket{Event: event.name, Title: event.title, Sets: bracketResult(results[i].Bracket)})
		}
		if results[i].Building {
			out.building = append(out.building, event.title)
		}
		if results[i].Startable {
			ref := eventRef{Event: event.name, Title: event.title}
			if phase := results[i].StartablePhase; phase != "" {
				ref.Phase, ref.Title = phase, event.title+" "+phase
			}
			out.startable = append(out.startable, ref)
		}
	}
	if failed == len(events) {
		return tournamentSets{}, errors.Join(errs...)
	}
	tournament.SortForCalling(out.sets)
	return out, nil
}

// changed must be called after anything that changes a set.
func (h *setsHandler) changed() {
	h.sets.clear()
	h.queues.clear()
	h.games.clear()
}

func newSetResponse(set tournament.Set) setResponse {
	p1Char, _ := cache.GetPlayerCharacter(set.Player1.ID)
	p2Char, _ := cache.GetPlayerCharacter(set.Player2.ID)
	r := setResponse{
		ID:           set.ID,
		Player1:      player{Name: set.Player1.Name, ID: set.Player1.ID},
		Player2:      player{Name: set.Player2.Name, ID: set.Player2.ID},
		Round:        set.Round,
		State:        set.State,
		Entrant1:     set.Entrant1,
		Entrant2:     set.Entrant2,
		P1Char:       p1Char,
		P2Char:       p2Char,
		IsRedemption: set.IsRedemption,
		SideBracket:  set.SideBracket,
		Event:        set.Event,
		Pool:         set.Pool,
		Waiting:      set.Waiting,
	}
	if !set.StartedAt.IsZero() {
		r.StartedAt = &set.StartedAt
	}
	if set.Stream.ID != 0 {
		r.Stream = &set.Stream
	}
	return r
}

func (h *setsHandler) list(c *gin.Context) {
	short := tournamentParam(c)
	tournamentSlug, err := h.slugs.get(c.Request.Context(), short, func(ctx context.Context) (string, error) {
		return startgg.GetTournamentSlug(ctx, short)
	})
	if err != nil {
		serverError(c, "resolve tournament", err)
		return
	}
	result, err := h.fetch(c.Request.Context(), tournamentSlug, c.Query("includeCompleted") == "true", c.Query("bracket") == "true")
	sets := result.sets
	if err != nil {
		serverError(c, "fetch sets", err)
		return
	}

	responses := make([]setResponse, len(sets))
	for i, set := range sets {
		responses[i] = newSetResponse(set)
	}

	body := gin.H{"sets": responses}
	if streams := h.tournamentStreams(c.Request.Context(), tournamentSlug); len(streams) > 0 {
		body["streams"] = streams
	}
	if result.warning != "" {
		body["warning"] = result.warning
	}
	if len(result.building) > 0 {
		body["building"] = result.building
	}
	if len(result.startable) > 0 {
		body["startable"] = result.startable
	}
	if len(result.brackets) > 0 {
		body["brackets"] = result.brackets
	}
	addFreshness(body, result.fetchedAt)
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, body)
}

const staleAfter = 15 * time.Second

func addFreshness(body gin.H, fetchedAt time.Time) {
	if startgg.Busy() {
		body["busy"] = true
	}
	if !fetchedAt.IsZero() && time.Since(fetchedAt) > staleAfter {
		body["fetchedAt"] = fetchedAt
	}
}

// report refetches the set first, because the page it came from may be out of date.
func (h *setsHandler) report(c *gin.Context) {
	var req reportSetRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		badRequest(c, err.Error())
		return
	}

	games := make([]tournament.GameResult, len(req.Games))
	for i, game := range req.Games {
		p1CharID, _ := characters.GetCharacterID(game.P1Char)
		p2CharID, _ := characters.GetCharacterID(game.P2Char)
		games[i] = tournament.GameResult{
			Winner:   game.Winner,
			P1Char:   game.P1Char,
			P2Char:   game.P2Char,
			P1CharID: p1CharID,
			P2CharID: p2CharID,
			P1Stocks: game.P1Stocks,
			P2Stocks: game.P2Stocks,
		}
		if game.P1Stocks < 0 || game.P2Stocks < 0 || game.P1Stocks > maxStocks || game.P2Stocks > maxStocks {
			badRequest(c, fmt.Sprintf("a player has 0 to %d stocks left", maxStocks))
			return
		}
	}

	if req.DQ < 0 || req.DQ > 2 {
		badRequest(c, "dq must be 1 or 2")
		return
	}
	if req.Progress {
		if req.DQ != 0 || req.Replace {
			badRequest(c, "progress can't be saved with dq or replace")
			return
		}
		if err := tournament.ValidateProgress(games); err != nil {
			badRequest(c, err.Error())
			return
		}
	} else if req.DQ == 0 {
		if err := tournament.ValidateSetScore(games); err != nil {
			badRequest(c, err.Error())
			return
		}
	}

	set, err := tournament.FetchSet(c.Request.Context(), req.SetID)
	if errors.Is(err, tournament.ErrSetNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "this set no longer exists or is missing a player. Go back and pick it again"})
		return
	}
	if err != nil {
		serverError(c, "fetch set", err)
		return
	}
	if set.Entrant1 != req.Entrant1 || set.Entrant2 != req.Entrant2 {
		c.JSON(http.StatusConflict, gin.H{"error": "the players in this set have changed. Reload the page and pick it again"})
		return
	}
	if set.State == tournament.StateCompleted && req.Progress {
		h.changed()
		c.JSON(http.StatusConflict, gin.H{"error": "this set has already been reported, so its score can't be saved as in progress"})
		return
	}
	if set.State == tournament.StateCompleted && !req.Replace {
		h.changed()
		c.JSON(http.StatusConflict, gin.H{"error": `this set has already been reported. To change the result, go back and open it from "Include completed sets"`})
		return
	}

	// Finish even if the browser disconnects, so a set isn't left reset with no result.
	ctx := context.WithoutCancel(c.Request.Context())
	switch {
	case req.Progress:
		err = tournament.SaveProgress(ctx, set, games)
	case req.DQ != 0:
		err = tournament.ReportDQ(ctx, set, req.DQ)
	default:
		err = tournament.ReportSet(ctx, set, games)
	}
	h.changed()
	if err != nil {
		serverError(c, "report set", err)
		return
	}
	if req.DQ == 0 {
		rememberCharacters(set, games)
	}
	if req.DQ == 0 && !req.Progress {
		recordPlayed(set, games)
	}
	if req.Progress {
		c.JSON(http.StatusOK, gin.H{"message": "Progress saved"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Set reported successfully"})
}

func rememberCharacters(set tournament.Set, games []tournament.GameResult) {
	remember := func(playerID int, character string) {
		if character == "" {
			return
		}
		if err := cache.SetPlayerCharacter(playerID, character); err != nil {
			log.Warn("failed to cache character", "player", playerID, "err", err)
		}
	}
	for _, game := range games {
		remember(set.Player1.ID, game.P1Char)
		remember(set.Player2.ID, game.P2Char)
	}
}

// recordPlayed must only be called on the final report, so a set counts once.
func recordPlayed(set tournament.Set, games []tournament.GameResult) {
	var record []played.Game
	for _, g := range games {
		record = append(record, played.Game{
			Players:    [2]int{set.Player1.ID, set.Player2.ID},
			Characters: [2]int{g.P1CharID, g.P2CharID},
		})
	}
	if err := played.Record(set.ID, time.Now(), record); err != nil {
		log.Warn("Couldn't save the characters played", "set", set.ID, "err", err)
	}
}

type startSetRequest struct {
	SetID    int `json:"setId"`
	Entrant1 int `json:"entrant1"`
	Entrant2 int `json:"entrant2"`
}

func (h *setsHandler) start(c *gin.Context) {
	var req startSetRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		badRequest(c, err.Error())
		return
	}

	set, err := tournament.FetchSet(c.Request.Context(), req.SetID)
	if errors.Is(err, tournament.ErrSetNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "this set no longer exists or is missing a player"})
		return
	}
	if err != nil {
		serverError(c, "fetch set", err)
		return
	}
	switch {
	case set.Entrant1 != req.Entrant1 || set.Entrant2 != req.Entrant2:
		c.JSON(http.StatusConflict, gin.H{"error": "the players in this set have changed. Check the list again"})
		return
	case set.State == tournament.StateCompleted:
		h.changed()
		c.JSON(http.StatusConflict, gin.H{"error": "this set has already been reported"})
		return
	case set.State == tournament.StateInProgress:
		h.changed()
		c.JSON(http.StatusOK, gin.H{"message": "Set already started"})
		return
	}

	err = tournament.StartSet(context.WithoutCancel(c.Request.Context()), set.ID)
	h.changed()
	if err != nil {
		serverError(c, "start set", err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Set started"})
}

type startBracketRequest struct {
	Tournament string `json:"tournament"`
	Event      string `json:"event"`
	Phase      string `json:"phase"` // empty for the first: see tournament.StartBracket
}

func (h *setsHandler) startBracket(c *gin.Context) {
	var req startBracketRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		badRequest(c, err.Error())
		return
	}
	short := req.Tournament
	if short == "" {
		short = defaultTournament
	}
	tournamentSlug, err := h.slugs.get(c.Request.Context(), short, func(ctx context.Context) (string, error) {
		return startgg.GetTournamentSlug(ctx, short)
	})
	if err != nil {
		serverError(c, "resolve tournament", err)
		return
	}

	if events, _ := h.events(c.Request.Context(), tournamentSlug); !slices.ContainsFunc(events, func(e tournament.Event) bool { return e.Slug == req.Event }) {
		badRequest(c, "unknown event")
		return
	}
	err = tournament.StartBracket(context.WithoutCancel(c.Request.Context()), startgg.EventSlug(tournamentSlug, req.Event), req.Phase)
	h.changed()
	switch {
	case errors.Is(err, startggprod.ErrNotLoggedIn):
		h.session.expired()
		c.JSON(http.StatusForbidden, gin.H{"error": loginMessage, "login": true})
	case errors.Is(err, startggprod.ErrNotAdmin):
		c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
	case errors.Is(err, tournament.ErrAlreadyStarted):
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	case err != nil:
		serverError(c, "start bracket", err)
	default:
		c.JSON(http.StatusOK, gin.H{"message": "Bracket started"})
	}
}

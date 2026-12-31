package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/AaronLieb/octagon/api/wire"
	"github.com/AaronLieb/octagon/cache"
	"github.com/AaronLieb/octagon/played"
	"github.com/AaronLieb/octagon/startgg"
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

func gameResults(games []tournament.GameResult) []wire.Game {
	out := make([]wire.Game, len(games))
	for i, g := range games {
		out[i] = wire.Game{Winner: wire.Entrant(g.Winner), P1Char: g.P1Char, P2Char: g.P2Char, P1Stocks: g.P1Stocks, P2Stocks: g.P2Stocks}
	}
	return out
}

type setsHandler struct {
	plans   streamPlans
	slugs   *memo[string]
	sets    *memo[tournament.EventSets]
	streams *memo[[]tournament.Stream]
	queues  *memo[map[int][]int]
	games   *memo[[]tournament.GameResult]
	seeds   *memo[tournament.Seeds]
	side    *memo[[]tournament.Event]
	session *sessionHandler
	manual  *manualGames
	// bestOf is what a set is played to, as the Stream page has it.
	bestOf func(tournament.Set) int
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
		manual:  newManualGames(),
		bestOf:  tournament.DefaultBestOf,
	}
}

type setsResponse struct {
	Sets    []wire.Set    `json:"sets"`
	Streams []wire.Stream `json:"streams,omitempty"`
	// Warning says which events' sets are missing.
	Warning string `json:"warning,omitempty"`
	// Building are the events start.gg is still making the sets of.
	Building  []string       `json:"building,omitempty"`
	Startable []eventRef     `json:"startable,omitempty"`
	Brackets  []eventBracket `json:"brackets,omitempty"`
	// Busy means start.gg's request limit is holding requests.
	Busy bool `json:"busy,omitempty"`
	// FetchedAt is when the sets were fetched, only once that was a while ago.
	FetchedAt *time.Time `json:"fetchedAt,omitempty"`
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
	future    []tournament.FutureSet
	plans     []tournament.StreamPlan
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
	SetID     int            `json:"setId,omitempty"`
	Round     int            `json:"round"` // negative in losers
	RoundText string         `json:"roundText"`
	Phase     string         `json:"phase"`
	Pool      string         `json:"pool,omitempty"`
	State     int            `json:"state"`
	Winner    wire.Entrant   `json:"winner,omitempty"`
	Scores    []string       `json:"scores,omitempty"`
	StartedAt *time.Time     `json:"startedAt,omitempty"`
	Stream    *wire.Stream   `json:"stream,omitempty"`
	Slots     [2]bracketSlot `json:"slots"`
}

type bracketSlot struct {
	Player   *wire.Player `json:"player,omitempty"`
	Entrant  int          `json:"entrant,omitempty"`
	Seed     int          `json:"seed,omitempty"`
	From     string       `json:"from,omitempty"`
	SeedID   string       `json:"seedId,omitempty"`   // Top 16 slots only
	FromPool string       `json:"fromPool,omitempty"` // Top 16 slots only
	// FromSet is the pool set whose winner, or loser if FromLoser, plays here, as start.gg has it.
	FromSet   string `json:"fromSet,omitempty"`
	FromLoser bool   `json:"fromLoser,omitempty"`
}

func bracketResult(sets []tournament.BracketSet) []bracketSetResult {
	out := make([]bracketSetResult, len(sets))
	for i, set := range sets {
		r := bracketSetResult{
			ID: set.ID, SetID: set.SetID, Round: set.Round, RoundText: set.RoundText,
			Phase: set.Phase, Pool: set.Pool, State: set.State, Winner: wire.Entrant(set.Winner),
		}
		if set.Scores != [2]string{} {
			r.Scores = set.Scores[:]
		}
		if !set.StartedAt.IsZero() {
			r.StartedAt = &set.StartedAt
		}
		r.Stream = streamOf(set.Stream)
		for j, slot := range set.Slots {
			r.Slots[j] = bracketSlot{Entrant: slot.Entrant, Seed: slot.Seed, From: slot.From, SeedID: slot.SeedID, FromPool: slot.FromPool,
				FromSet: slot.FromSet, FromLoser: slot.FromLoser}
			if slot.Player.ID != 0 {
				r.Slots[j].Player = &wire.Player{Name: slot.Player.Name, ID: slot.Player.ID}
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
	all := make([][]tournament.Set, len(events)) // with the completed sets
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
				results[i].Future = slices.Clone(results[i].Future)
				for j := range results[i].Future {
					results[i].Future[j].SideBracket = event.title
				}
			}
			all[i] = results[i].Sets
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
		out.future = append(out.future, results[i].Future...)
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
	out.plans = h.applyStreamPlans(ctx, tournamentSlug, slices.Concat(all...), out.sets)
	return out, nil
}

// changed must be called after anything that changes a set.
func (h *setsHandler) changed() {
	h.sets.clear()
	h.queues.clear()
	h.games.clear()
}

func newSetResponse(set tournament.Set) wire.Set {
	p1Char, _ := cache.GetPlayerCharacter(set.Player1.ID)
	p2Char, _ := cache.GetPlayerCharacter(set.Player2.ID)
	r := wire.Set{
		ID:           set.ID,
		Player1:      wire.Player{Name: set.Player1.Name, ID: set.Player1.ID},
		Player2:      wire.Player{Name: set.Player2.Name, ID: set.Player2.ID},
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
	r.Stream = streamOf(set.Stream)
	return r
}

// streamOf is nil for a set on no stream.
func streamOf(s tournament.Stream) *wire.Stream {
	if s.ID == 0 {
		return nil
	}
	out := wire.Stream(s)
	return &out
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

	responses := make([]wire.Set, len(sets))
	for i, set := range sets {
		responses[i] = newSetResponse(set)
	}

	body := setsResponse{
		Sets:      responses,
		Streams:   h.tournamentStreams(c.Request.Context(), tournamentSlug),
		Warning:   result.warning,
		Building:  result.building,
		Startable: result.startable,
		Brackets:  result.brackets,
		Busy:      startgg.Busy(),
	}
	if fetchedAt := result.fetchedAt; !fetchedAt.IsZero() && time.Since(fetchedAt) > staleAfter {
		body.FetchedAt = &fetchedAt
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, body)
}

const staleAfter = 15 * time.Second

// report refetches the set first, because the page it came from may be out of date.
func (h *setsHandler) report(c *gin.Context) {
	var req wire.ReportSetRequest
	if !bindJSON(c, &req) {
		return
	}

	for _, game := range req.Games {
		if game.P1Stocks < 0 || game.P2Stocks < 0 || game.P1Stocks > maxStocks || game.P2Stocks > maxStocks {
			badRequest(c, fmt.Sprintf("a player has 0 to %d stocks left", maxStocks))
			return
		}
	}
	games := gameResultsOf(req.Games)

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
		notFound(c, "this set no longer exists or is missing a player. Go back and pick it again")
		return
	}
	if err != nil {
		serverError(c, "fetch set", err)
		return
	}
	if set.Entrant1 != req.Entrant1 || set.Entrant2 != req.Entrant2 {
		conflict(c, "the players in this set have changed. Reload the page and pick it again")
		return
	}
	if set.State == tournament.StateCompleted && req.Progress {
		h.changed()
		alreadyReported(c, "this set has already been reported, so its score can't be saved as in progress")
		return
	}
	if set.State == tournament.StateCompleted && !req.Replace {
		h.changed()
		alreadyReported(c, `this set has already been reported. To change the result, go back and open it from "Include completed sets"`)
		return
	}

	var manual *manualSet
	var merged []wire.Game
	if req.Watcher && req.DQ == 0 {
		manual = h.manual.set(set.ID)
		manual.saving.Lock()
		defer manual.saving.Unlock()
		var final bool
		merged, final = manual.fromWatcher(req.Games, !req.Progress, toWin(h.bestOf(set)))
		games, req.Progress = gameResultsOf(merged), !final
	}

	// Finish even if the browser disconnects, so a set isn't left reset with no result.
	ctx := context.WithoutCancel(c.Request.Context())
	switch {
	case req.Progress:
		err = tournament.SaveProgress(ctx, set, games)
	case req.DQ != 0:
		err = tournament.ReportDQ(ctx, set, req.DQ, req.ResetLater)
	default:
		err = tournament.ReportSet(ctx, set, games, req.ResetLater)
	}
	h.changed()
	if n, ok := tournament.IsLaterSets(err); ok {
		laterSets(c, n, "Changing the winner")
		return
	}
	if err != nil {
		serverError(c, "report set", err)
		return
	}
	if manual != nil && req.Progress {
		manual.merged = merged
	} else if !req.Progress {
		h.manual.forget(set.ID)
	}
	if req.DQ == 0 {
		rememberCharacters(set, games)
	}
	if req.DQ == 0 && !req.Progress {
		recordPlayed(set, games)
	}
	if req.Progress {
		acknowledge(c, "Progress saved")
		return
	}
	acknowledge(c, "Set reported successfully")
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
	SetID    int `json:"setId" binding:"required"`
	Entrant1 int `json:"entrant1" binding:"required"`
	Entrant2 int `json:"entrant2" binding:"required"`
}

func (h *setsHandler) start(c *gin.Context) {
	var req startSetRequest
	if !bindJSON(c, &req) {
		return
	}

	set, err := tournament.FetchSet(c.Request.Context(), req.SetID)
	if errors.Is(err, tournament.ErrSetNotFound) {
		notFound(c, "this set no longer exists or is missing a player")
		return
	}
	if err != nil {
		serverError(c, "fetch set", err)
		return
	}
	switch {
	case set.Entrant1 != req.Entrant1 || set.Entrant2 != req.Entrant2:
		conflict(c, "the players in this set have changed. Check the list again")
		return
	case set.State == tournament.StateCompleted:
		h.changed()
		alreadyReported(c, "this set has already been reported")
		return
	case set.State == tournament.StateInProgress:
		h.changed()
		acknowledge(c, "Set already started")
		return
	}

	err = tournament.StartSet(context.WithoutCancel(c.Request.Context()), set.ID)
	h.changed()
	if err != nil {
		serverError(c, "start set", err)
		return
	}
	acknowledge(c, "Set started")
}

// markCalled tells a set's players to go to their setup, without starting it.
func (h *setsHandler) markCalled(c *gin.Context) {
	var req startSetRequest
	if !bindJSON(c, &req) {
		return
	}
	set, ok := h.fetchForChange(c, req.SetID, req.Entrant1, req.Entrant2)
	if !ok {
		return
	}
	if set.State == tournament.StateCompleted {
		h.changed()
		alreadyReported(c, "this set has already been reported")
		return
	}
	err := tournament.MarkCalled(context.WithoutCancel(c.Request.Context()), set.ID)
	h.changed()
	if err != nil {
		serverError(c, "mark set called", err)
		return
	}
	acknowledge(c, "Set marked called")
}

type resetSetRequest struct {
	SetID    int `json:"setId" binding:"required"`
	Entrant1 int `json:"entrant1" binding:"required"`
	Entrant2 int `json:"entrant2" binding:"required"`
	// ResetLater resets the later sets its players went on to as well, when one has started.
	ResetLater bool `json:"resetLater,omitempty"`
}

// reset puts a set back to not started, with no result or games.
func (h *setsHandler) reset(c *gin.Context) {
	var req resetSetRequest
	if !bindJSON(c, &req) {
		return
	}
	set, ok := h.fetchForChange(c, req.SetID, req.Entrant1, req.Entrant2)
	if !ok {
		return
	}
	if !slices.Contains([]int{tournament.StateInProgress, tournament.StateCalled, tournament.StateCompleted}, set.State) {
		h.changed()
		acknowledge(c, "Set wasn't started")
		return
	}
	err := tournament.ResetSet(context.WithoutCancel(c.Request.Context()), set.ID, req.ResetLater)
	h.changed()
	if n, ok := tournament.IsLaterSets(err); ok {
		laterSets(c, n, "Resetting this set")
		return
	}
	if err != nil {
		serverError(c, "reset set", err)
		return
	}
	acknowledge(c, "Set reset")
}

// fetchForChange refetches a set before changing it, and refuses if its players
// aren't the ones the TO saw.
func (h *setsHandler) fetchForChange(c *gin.Context, setID, entrant1, entrant2 int) (tournament.Set, bool) {
	set, err := tournament.FetchSet(c.Request.Context(), setID)
	if errors.Is(err, tournament.ErrSetNotFound) {
		notFound(c, "this set no longer exists or is missing a player")
		return set, false
	}
	if err != nil {
		serverError(c, "fetch set", err)
		return set, false
	}
	if set.Entrant1 != entrant1 || set.Entrant2 != entrant2 {
		conflict(c, "the players in this set have changed. Check the list again")
		return set, false
	}
	return set, true
}

type startBracketRequest struct {
	Tournament string `json:"tournament,omitempty"`
	Event      string `json:"event" binding:"required"`
	Phase      string `json:"phase,omitempty"` // empty for the first: see tournament.StartBracket
}

func (h *setsHandler) startBracket(c *gin.Context) {
	var req startBracketRequest
	if !bindJSON(c, &req) {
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
	case errors.Is(err, tournament.ErrAlreadyStarted):
		conflict(c, err.Error())
	case err != nil:
		startggProdError(c, h.session, "start bracket", err)
	default:
		acknowledge(c, "Bracket started")
	}
}

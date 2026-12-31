// Package server implements the HTTP API used by the web frontend.
// It has no authentication of its own: whatever exposes it to the internet must add it.
package server

import (
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"strings"

	"github.com/AaronLieb/octagon/api/wire"
	"github.com/AaronLieb/octagon/startgg"
	startggprod "github.com/AaronLieb/octagon/startgg/prod"
	"github.com/charmbracelet/log"
	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"github.com/go-playground/validator/v10"
)

func init() {
	if v, isValidator := binding.Validator.Engine().(*validator.Validate); isValidator {
		v.RegisterTagNameFunc(func(f reflect.StructField) string {
			return strings.Split(f.Tag.Get("json"), ",")[0]
		})
	}
}

const defaultTournament = "octagon"

// New returns the API's router.
func New() *gin.Engine {
	r := gin.Default()
	// Only Caddy, on this machine, may say who the client is.
	if err := r.SetTrustedProxies([]string{"127.0.0.1", "::1"}); err != nil {
		panic(err)
	}

	r.Use(cors.New(cors.Config{
		AllowOrigins:     []string{"http://localhost:3000", "http://localhost:3001", "http://localhost:8080"},
		AllowMethods:     []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Accept", "Authorization"},
		AllowCredentials: true,
	}))
	r.Use(urgentChanges)

	session := newSessionHandler()
	r.GET("/api/startgg/session", session.get)
	r.PUT("/api/startgg/session", session.put)
	r.DELETE("/api/startgg/session", session.delete)

	attendees := newAttendeesHandler(session)
	r.GET("/api/attendees", attendees.list)
	r.POST("/api/attendees", attendees.add)
	r.GET("/api/players/search", attendees.searchPlayers)
	r.PUT("/api/attendees/payment", setPayment)
	r.PUT("/api/attendees/notes", setNotes)
	r.PUT("/api/attendees/setup", setSetup)
	r.PUT("/api/attendees/event", attendees.setEvent)
	r.DELETE("/api/attendees/:participantId", attendees.remove)
	r.POST("/api/seed", runSeeding)
	r.POST("/api/seed/publish", publishSeeding)
	r.POST("/api/seed/check", newCheckHandler().check)
	r.GET("/api/seed/preflight", getPreflight)
	r.GET("/api/conflicts", getConflicts)
	r.POST("/api/conflicts", addConflict)
	r.DELETE("/api/conflicts/:id", deleteConflict)
	r.GET("/api/biases", getBiases)
	r.POST("/api/biases", addBias)
	r.DELETE("/api/biases/:playerId", deleteBias)
	sets := newSetsHandler(session)
	r.GET("/api/sets", sets.list)
	r.POST("/api/sets/report", sets.report)
	r.POST("/api/sets/start", sets.start)
	r.POST("/api/sets/called", sets.markCalled)
	r.POST("/api/sets/reset", sets.reset)
	r.POST("/api/brackets/start", sets.startBracket)
	r.POST("/api/sets/stream", sets.assignStream)
	r.POST("/api/sets/stream/future", sets.planStream)
	r.GET("/api/sets/:id/games", sets.savedGames)
	watching := newWatchers()
	sets.bestOf = watching.bestOfSet
	stream := newStreamHandler(sets, watching)
	r.GET("/api/stream", stream.get)
	r.POST("/api/stream/finish", stream.finish)
	r.POST("/api/stream/manual", stream.manual)
	r.POST("/api/stream/watchers", watching.post)
	r.POST("/api/stream/watchers/swap", watching.swap)
	r.POST("/api/stream/watchers/bestof", watching.setBestOf)
	r.POST("/api/stream/watchers/play", watching.play)
	r.POST("/api/stream/watchers/clear", watching.clear)
	r.POST("/api/stream/watchers/replayed", watching.replay)
	r.GET("/api/characters", getCharacters)
	tournament := newTournamentHandler()
	r.GET("/api/tournament", tournament.get)
	results := newResultsHandler()
	r.GET("/api/results", results.get)
	r.GET("/api/results/top8", newTop8Handler(results, tournament).get)
	r.PUT("/api/alts", setAlt)
	r.GET("/api/redemption/offers", (&redemptionHandler{results: results, attendees: attendees}).offers)
	r.GET("/api/health", newHealthHandler(watching).get)
	return r
}

func tournamentParam(c *gin.Context) string {
	if short := c.Query("tournament"); short != "" {
		return short
	}
	return defaultTournament
}

func badRequest(c *gin.Context, message string) {
	c.JSON(http.StatusBadRequest, wire.Error{Error: message, Code: wire.CodeBadRequest})
}

func notFound(c *gin.Context, message string) {
	c.JSON(http.StatusNotFound, wire.Error{Error: message, Code: wire.CodeNotFound})
}

func conflict(c *gin.Context, message string) {
	c.JSON(http.StatusConflict, wire.Error{Error: message})
}

func alreadyReported(c *gin.Context, message string) {
	c.JSON(http.StatusConflict, wire.Error{Error: message, Code: wire.CodeAlreadyReported})
}

// laterSets refuses a change that would also reset count later sets, until the TO agrees.
func laterSets(c *gin.Context, count int, change string) {
	sets := "later sets that have"
	if count == 1 {
		sets = "a later set that has"
	} else if count > 1 {
		sets = fmt.Sprintf("%d later sets that have", count)
	}
	c.JSON(http.StatusConflict, wire.Error{
		Error: fmt.Sprintf("%s also resets %s started, and their results are lost", change, sets),
		Code:  wire.CodeResetsLaterSets,
	})
}

func acknowledge(c *gin.Context, message string) {
	c.JSON(http.StatusOK, wire.Message{Message: message})
}

// bindJSON answers a request it can't read, or that misses a required field, with a 400.
func bindJSON(c *gin.Context, req any) bool {
	err := c.ShouldBindJSON(req)
	if err == nil {
		return true
	}
	if missing, isValidation := errors.AsType[validator.ValidationErrors](err); isValidation && len(missing) > 0 {
		badRequest(c, "the request has no "+missing[0].Field()+": reload the page and try again")
	} else {
		badRequest(c, err.Error())
	}
	return false
}

// startggProdError answers a failure of the start.gg website API.
func startggProdError(c *gin.Context, session *sessionHandler, action string, err error) {
	switch {
	case errors.Is(err, startggprod.ErrNotLoggedIn):
		session.expired()
		c.JSON(http.StatusForbidden, wire.Error{Error: loginMessage, Code: wire.CodeNotLoggedIn})
	case errors.Is(err, startggprod.ErrNotAdmin):
		c.JSON(http.StatusForbidden, wire.Error{Error: err.Error()})
	default:
		serverError(c, action, err)
	}
}

// urgentChanges puts non-GET requests' start.gg calls ahead of page refreshes in the rate-limit queue.
func urgentChanges(c *gin.Context) {
	if c.Request.Method != http.MethodGet {
		c.Request = c.Request.WithContext(startgg.Urgent(c.Request.Context()))
	} else {
		c.Request = c.Request.WithContext(withPatience(c.Request.Context()))
	}
	c.Next()
}

func serverError(c *gin.Context, action string, err error) {
	log.Error("request failed", "path", c.FullPath(), "action", action, "err", err)
	if errors.Is(err, startgg.ErrBusy) {
		c.JSON(http.StatusServiceUnavailable, wire.Error{Error: startgg.ErrBusy.Error(), Code: wire.CodeBusy, Busy: true})
		return
	}
	c.JSON(http.StatusInternalServerError, wire.Error{Error: err.Error()})
}

// resolveTournament responds and returns false if it fails.
func resolveTournament(c *gin.Context, short string) (string, bool) {
	if short == "" {
		short = defaultTournament
	}
	slug, err := startgg.GetTournamentSlug(c.Request.Context(), short)
	if err != nil {
		serverError(c, "resolve tournament", err)
		return "", false
	}
	return slug, true
}

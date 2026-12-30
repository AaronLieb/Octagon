// Package server implements the HTTP API used by the web frontend.
//
// It does no authentication of its own: whatever exposes it to the internet must.
package server

import (
	"errors"
	"net/http"

	"github.com/AaronLieb/octagon/startgg"
	"github.com/charmbracelet/log"
	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
)

const defaultTournament = "octagon"

// New returns a router serving every API endpoint.
func New() *gin.Engine {
	r := gin.Default()
	// Only Caddy, on this machine, may say who the client is.
	if err := r.SetTrustedProxies([]string{"127.0.0.1", "::1"}); err != nil {
		panic(err)
	}

	// Enable CORS for React frontend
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
	r.POST("/api/brackets/start", sets.startBracket)
	r.POST("/api/sets/stream", sets.assignStream)
	r.GET("/api/sets/:id/games", sets.savedGames)
	watching := newWatchers()
	stream := newStreamHandler(sets, watching)
	r.GET("/api/stream", stream.get)
	r.POST("/api/stream/finish", stream.finish)
	r.POST("/api/stream/watchers", watching.post)
	r.POST("/api/stream/watchers/swap", watching.swap)
	r.POST("/api/stream/watchers/play", watching.play)
	r.POST("/api/stream/watchers/clear", watching.clear)
	r.POST("/api/stream/watchers/replayed", watching.replay)
	r.GET("/api/characters", getCharacters)
	r.GET("/api/tournament", newTournamentHandler().get)
	r.GET("/api/results", newResultsHandler().get)
	r.GET("/api/health", newHealthHandler(watching).get)
	return r
}

// tournamentParam returns the tournament a request is about.
func tournamentParam(c *gin.Context) string {
	if short := c.Query("tournament"); short != "" {
		return short
	}
	return defaultTournament
}

// badRequest reports a problem with what the client sent.
func badRequest(c *gin.Context, message string) {
	c.JSON(http.StatusBadRequest, gin.H{"error": message})
}

// urgentChanges sends the start.gg requests of anything that changes
// something, like calling or reporting a set, ahead of page refreshes when
// start.gg's limit holds them: a TO is waiting on those. A page's refresh
// waits for start.gg at most patience in all, if it has older data to show.
func urgentChanges(c *gin.Context) {
	if c.Request.Method != http.MethodGet {
		c.Request = c.Request.WithContext(startgg.Urgent(c.Request.Context()))
	} else {
		c.Request = c.Request.WithContext(withPatience(c.Request.Context()))
	}
	c.Next()
}

// serverError logs a failure and reports it to the client.
func serverError(c *gin.Context, action string, err error) {
	log.Error("request failed", "path", c.FullPath(), "action", action, "err", err)
	if errors.Is(err, startgg.ErrBusy) {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": startgg.ErrBusy.Error(), "busy": true})
		return
	}
	c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
}

// resolveTournament returns the full slug for a short one, or for the default
// tournament if short is empty. If it fails it responds and returns false.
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

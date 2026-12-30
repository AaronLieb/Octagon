package server

import (
	"net/http"
	"runtime/debug"
	"time"

	"github.com/gin-gonic/gin"
)

type healthResponse struct {
	Commit   string    `json:"commit"`
	Modified bool      `json:"modified"`
	Started  time.Time `json:"started"`
	// Watchers is how many stream watchers reported in the last 30 s: a
	// restart now would drop their swaps and the stream's break.
	Watchers int `json:"watchers"`
}

// healthHandler says which build is running, for scripts/deploy.sh.
type healthHandler struct {
	started  time.Time
	watchers *watchers
	build    func() (*debug.BuildInfo, bool)
}

func newHealthHandler(w *watchers) *healthHandler {
	return &healthHandler{started: time.Now(), watchers: w, build: debug.ReadBuildInfo}
}

func (h *healthHandler) get(c *gin.Context) {
	out := healthResponse{Commit: "unknown", Started: h.started, Watchers: h.watchers.active()}
	if info, ok := h.build(); ok {
		for _, s := range info.Settings {
			switch s.Key {
			case "vcs.revision":
				out.Commit = s.Value
			case "vcs.modified":
				out.Modified = s.Value == "true"
			}
		}
	}
	c.JSON(http.StatusOK, out)
}

package server

import (
	"net/http"
	"runtime/debug"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func TestHealth(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := newWatchers()
	now := time.Date(2026, 12, 30, 20, 0, 0, 0, time.UTC)
	w.now = func() time.Time { return now }
	h := newHealthHandler(w)
	h.build = func() (*debug.BuildInfo, bool) {
		return &debug.BuildInfo{Settings: []debug.BuildSetting{
			{Key: "vcs.revision", Value: "abc123"},
			{Key: "vcs.modified", Value: "true"},
		}}, true
	}
	r := gin.New()
	r.GET("/health", h.get)
	r.POST("/watchers", w.post)

	var got healthResponse
	serve(t, r, "GET", "/health", "", http.StatusOK, &got)
	if got.Commit != "abc123" || !got.Modified || got.Watchers != 0 {
		t.Errorf("health = %+v", got)
	}

	serve(t, r, "POST", "/watchers", `{"streamId":5,"setId":100}`, http.StatusOK, nil)
	serve(t, r, "POST", "/watchers", `{"streamId":6,"setId":200}`, http.StatusOK, nil)
	serve(t, r, "GET", "/health", "", http.StatusOK, &got)
	if got.Watchers != 2 {
		t.Errorf("watchers = %d, want 2", got.Watchers)
	}

	now = now.Add(watcherStale)
	serve(t, r, "GET", "/health", "", http.StatusOK, &got)
	if got.Watchers != 0 {
		t.Errorf("watchers after they went quiet = %d, want 0", got.Watchers)
	}

	h.build = func() (*debug.BuildInfo, bool) { return nil, false }
	serve(t, r, "GET", "/health", "", http.StatusOK, &got)
	if got.Commit != "unknown" {
		t.Errorf("commit without build info = %q", got.Commit)
	}
}

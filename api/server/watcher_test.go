package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

// serve sends requests to one router, which keeps its state between them.
func serve(t *testing.T, r http.Handler, method, path, body string, wantStatus int, out any) {
	t.Helper()
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
	if w.Code != wantStatus {
		t.Fatalf("%s %s = %d, want %d: %s", method, path, w.Code, wantStatus, w.Body)
	}
	if out != nil {
		if err := json.Unmarshal(w.Body.Bytes(), out); err != nil {
			t.Fatal(err)
		}
	}
}

func TestWatchers(t *testing.T) {
	gin.SetMode(gin.TestMode)
	t.Setenv("HOME", t.TempDir())
	w := newWatchers(&setLengths{})
	now := time.Date(2026, 12, 22, 20, 0, 0, 0, time.UTC)
	w.now = func() time.Time { return now }
	r := gin.New()
	r.POST("/watchers", w.post)
	r.POST("/swap", w.swap)

	var answer watcherAnswer
	serve(t, r, "POST", "/watchers", `{"streamId":5,"setId":100,"playing":true,"stocks":[3,2],"games":[1]}`, http.StatusOK, &answer)
	if answer != (watcherAnswer{Swapped: false, BestOf: 5}) {
		t.Errorf("answer %+v, want unswapped best of 5", answer)
	}

	// A TO swaps the players: the watcher hears it with its next status.
	serve(t, r, "POST", "/swap", `{"setId":100,"swapped":true}`, http.StatusOK, nil)
	if s, ok := w.status(5); !ok || !s.Swapped || !w.sides(5, 100) {
		t.Errorf("status after swap = %+v, %v", s, ok)
	}
	serve(t, r, "POST", "/watchers", `{"streamId":5,"setId":100,"swapped":false}`, http.StatusOK, &answer)
	if !answer.Swapped {
		t.Error("the watcher wasn't told about the swap")
	}

	// The next set starts unswapped.
	serve(t, r, "POST", "/watchers", `{"streamId":5,"setId":101}`, http.StatusOK, &answer)
	if answer.Swapped || w.sides(5, 101) {
		t.Error("a new set came swapped")
	}

	// A watcher that has stopped is no longer shown.
	now = now.Add(watcherStale)
	if _, ok := w.status(5); ok {
		t.Error("a stale watcher is shown")
	}

	serve(t, r, "POST", "/watchers", `{"setId":100}`, http.StatusBadRequest, nil)
	serve(t, r, "POST", "/swap", `{"setId":0}`, http.StatusBadRequest, nil)
}

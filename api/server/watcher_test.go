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
	w := newWatchers()
	now := time.Date(2026, 12, 22, 20, 0, 0, 0, time.UTC)
	w.now = func() time.Time { return now }
	r := gin.New()
	r.POST("/watchers", w.post)
	r.POST("/swap", w.swap)

	var answer watcherAnswer
	serve(t, r, "POST", "/watchers", `{"streamId":5,"setId":100,"playing":true,"stocks":[3,2],"games":[1]}`, http.StatusOK, &answer)
	if answer.Swapped {
		t.Error("swapped before anyone said so")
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

func TestWatcherReplayed(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := newWatchers()
	r := gin.New()
	r.POST("/watchers", w.post)
	r.POST("/replayed", w.replay)

	unsure := `{"streamId":5,"setId":100,"games":[1],"unsure":2,"problem":"Game 2: a quit."}`
	var answer watcherAnswer
	serve(t, r, "POST", "/watchers", unsure, http.StatusOK, &answer)
	if s, _ := w.status(5); s.Unsure != 2 || answer.Replayed != 0 {
		t.Fatalf("status = %+v, answer = %+v; want game 2 unsure, not replayed", s, answer)
	}

	// A TO says it was replayed: the page stops asking, and the watcher hears.
	serve(t, r, "POST", "/replayed", `{"setId":100,"game":2}`, http.StatusOK, nil)
	if s, _ := w.status(5); s.Unsure != 0 || s.Problem != "" {
		t.Errorf("status after replay = %+v, want nothing unsure", s)
	}
	serve(t, r, "POST", "/watchers", unsure, http.StatusOK, &answer)
	if s, _ := w.status(5); answer.Replayed != 2 || s.Unsure != 0 {
		t.Errorf("answer = %+v, status = %+v; want game 2 replayed and not shown", answer, s)
	}

	serve(t, r, "POST", "/replayed", `{"setId":100}`, http.StatusBadRequest, nil)
}

func TestWatcherPlay(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := newWatchers()
	now := time.Date(2026, 12, 22, 20, 0, 0, 0, time.UTC)
	w.now = func() time.Time { return now }
	r := gin.New()
	r.POST("/watchers", w.post)
	r.POST("/play", w.play)

	// No watcher running: nothing to play it.
	serve(t, r, "POST", "/play", `{"streamId":5,"setId":100,"clip":1}`, http.StatusConflict, nil)

	serve(t, r, "POST", "/watchers", `{"streamId":5,"setId":100,"clipsOf":100,"clips":[{"id":1,"game":1,"caption":"GAME 1 · BOB TAKES A STOCK","seconds":9,`+
		`"kind":"stock","entrant":2,"dealt":64,"koPercent":118,"koEstimated":true,"stringMs":4200,"inGame":135}]}`, http.StatusOK, nil)
	want := clipInfo{ID: 1, Game: 1, Caption: "GAME 1 · BOB TAKES A STOCK", Seconds: 9, Kind: "stock", Entrant: 2, Dealt: 64, KOPercent: 118, KOEstimated: true, StringMs: 4200, InGame: 135}
	if s, _ := w.status(5); len(s.Clips) != 1 || s.Clips[0] != want {
		t.Errorf("clips shown = %+v", s.Clips)
	}
	// One it doesn't have, or of another set, can't be played.
	serve(t, r, "POST", "/play", `{"streamId":5,"setId":100,"clip":2}`, http.StatusConflict, nil)
	serve(t, r, "POST", "/play", `{"streamId":5,"setId":99,"clip":1}`, http.StatusConflict, nil)

	// Picked twice before the watcher hears: it plays once.
	serve(t, r, "POST", "/play", `{"streamId":5,"setId":100,"clip":1}`, http.StatusOK, nil)
	serve(t, r, "POST", "/play", `{"streamId":5,"setId":100,"clip":1}`, http.StatusOK, nil)
	var answer watcherAnswer
	serve(t, r, "POST", "/watchers", `{"streamId":5,"setId":100}`, http.StatusOK, &answer)
	if len(answer.Play) != 1 || answer.Play[0] != 1 {
		t.Errorf("play sent = %v, want [1]", answer.Play)
	}
	answer = watcherAnswer{}
	serve(t, r, "POST", "/watchers", `{"streamId":5,"setId":100}`, http.StatusOK, &answer)

	// Between games the watcher may lose the set on stream: its clips can
	// still be played.
	serve(t, r, "POST", "/watchers", `{"streamId":5,"setId":0,"clipsOf":100,"clips":[{"id":1,"game":1}]}`, http.StatusOK, nil)
	serve(t, r, "POST", "/play", `{"streamId":5,"setId":100,"clip":1}`, http.StatusOK, nil)
	if len(answer.Play) != 0 {
		t.Errorf("play sent again: %v", answer.Play)
	}

	// A watcher that has stopped plays nothing.
	now = now.Add(watcherStale)
	serve(t, r, "POST", "/play", `{"streamId":5,"setId":100,"clip":1}`, http.StatusConflict, nil)
}

func TestWatcherClear(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := newWatchers()
	now := time.Date(2026, 12, 22, 20, 0, 0, 0, time.UTC)
	w.now = func() time.Time { return now }
	r := gin.New()
	r.POST("/watchers", w.post)
	r.POST("/clear", w.clear)
	r.POST("/play", w.play)
	withClips := `{"streamId":5,"setId":100,"clipsOf":100,"clips":[{"id":1,"game":1},{"id":2,"game":1}]}`

	serve(t, r, "POST", "/clear", `{"streamId":5,"setId":100}`, http.StatusConflict, nil) // no watcher
	serve(t, r, "POST", "/watchers", withClips, http.StatusOK, nil)
	serve(t, r, "POST", "/play", `{"streamId":5,"setId":100,"clip":1}`, http.StatusOK, nil)

	// They go from the page at once, and a pick waiting with them.
	serve(t, r, "POST", "/clear", `{"streamId":5,"setId":100}`, http.StatusOK, nil)
	if s, _ := w.status(5); len(s.Clips) != 0 {
		t.Errorf("clips shown after clearing: %+v", s.Clips)
	}
	// The watcher's next status, sent before it heard, still has them: it's
	// told, and they stay gone.
	var answer watcherAnswer
	serve(t, r, "POST", "/watchers", withClips, http.StatusOK, &answer)
	if answer.Clear != 100 || len(answer.Play) != 0 {
		t.Errorf("answer = %+v, want clear 100 and no play", answer)
	}
	if s, _ := w.status(5); len(s.Clips) != 0 {
		t.Errorf("clips back after the watcher's status: %+v", s.Clips)
	}
	answer = watcherAnswer{}
	serve(t, r, "POST", "/watchers", `{"streamId":5,"setId":100}`, http.StatusOK, &answer)
	if answer.Clear != 0 {
		t.Errorf("clear sent again: %+v", answer)
	}
}

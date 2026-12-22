package watcher

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestClient(t *testing.T) {
	var reported map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if user, pass, ok := r.BasicAuth(); !ok || user != "to" || pass != "secret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.Method + " " + r.URL.Path {
		case "GET /api/stream":
			q := r.URL.Query()
			if q.Get("tournament") != "octagon" {
				t.Errorf("tournament %q", q.Get("tournament"))
			}
			if q.Get("stream") == "" {
				w.Write([]byte(`{"streams":[{"id":5,"name":"satellitesmash"}],"current":null}`))
				return
			}
			if q.Get("stream") != "5" {
				t.Errorf("stream %q", q.Get("stream"))
			}
			w.Write([]byte(`{"streams":[{"id":5,"name":"satellitesmash"}],"current":
				{"id":3,"state":2,"entrant1":55,"entrant2":66,"player1":{"name":"Alice"},"player2":{"name":"Bob"},"bestOf":3}}`))
		case "GET /api/sets/3/games":
			if r.URL.RawQuery != "entrant1=55&entrant2=66" {
				t.Errorf("games query %q", r.URL.RawQuery)
			}
			w.Write([]byte(`{"games":[{"winner":2,"p1Char":"","p2Char":""}]}`))
		case "POST /api/sets/report":
			json.NewDecoder(r.Body).Decode(&reported)
			if reported["progress"] == false {
				w.WriteHeader(http.StatusConflict)
				w.Write([]byte(`{"error":"this set has already been reported. To change the result, go back"}`))
				return
			}
			w.Write([]byte(`{"message":"Progress saved"}`))
		case "POST /api/stream/watchers":
			w.Write([]byte(`{"swapped":true,"bestOf":3}`))
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL)
		}
	}))
	defer srv.Close()

	ctx := context.Background()
	c, err := NewClient("http://to:secret@"+srv.Listener.Addr().String(), "octagon")
	if err != nil {
		t.Fatal(err)
	}
	streams, err := c.Streams(ctx)
	if err != nil || len(streams) != 1 || streams[0].ID != 5 {
		t.Fatalf("streams %v, %v", streams, err)
	}
	c.SetStream(5)
	set, ok, err := c.OnStream(ctx)
	if err != nil || !ok || set.ID != 3 || set.Player1 != "Alice" || set.BestOf != 3 {
		t.Fatalf("on stream %+v %v %v; want set 3, a best of 3", set, ok, err)
	}
	winners, err := c.Progress(ctx, set)
	if err != nil || len(winners) != 1 || winners[0] != 2 {
		t.Errorf("progress %v %v", winners, err)
	}
	if err := c.Save(ctx, set, []int{2, 1}, false); err != nil {
		t.Fatal(err)
	}
	if reported["setId"] != 3.0 || reported["entrant1"] != 55.0 {
		t.Errorf("reported %v", reported)
	}
	if err := c.Save(ctx, set, []int{2, 1, 1}, true); !errors.Is(err, ErrReported) {
		t.Errorf("save of a reported set: %v, want ErrReported", err)
	}
	if settings, err := c.Status(ctx, Status{StreamID: 5, SetID: 3}); err != nil || settings != (Settings{Swapped: true, BestOf: 3}) {
		t.Errorf("status %+v %v", settings, err)
	}

	bad, _ := NewClient("http://to:wrong@"+srv.Listener.Addr().String(), "octagon")
	if _, err := bad.Streams(ctx); err == nil {
		t.Error("a refused login wasn't an error")
	}
}

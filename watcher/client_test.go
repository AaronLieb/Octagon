package watcher

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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
			w.Write([]byte(`{"games":[{"winner":2,"p1Char":"Mario","p2Char":"Fox","p2Stocks":2}]}`))
		case "POST /api/sets/report":
			reported = nil
			json.NewDecoder(r.Body).Decode(&reported)
			if reported["progress"] != true {
				w.WriteHeader(http.StatusConflict)
				w.Write([]byte(`{"error":"this set has already been reported. To change the result, go back"}`))
				return
			}
			w.Write([]byte(`{"message":"Progress saved"}`))
		case "POST /api/stream/watchers":
			w.Write([]byte(`{"swapped":true,"play":[4],"clear":3,"bestOf":5}`))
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
	if want := (Set{ID: 3, Entrant1: 55, Entrant2: 66, Player1: "Alice", Player2: "Bob", BestOf: 3}); err != nil || !ok || set != want {
		t.Fatalf("on stream %+v %v %v; want %+v", set, ok, err, want)
	}
	games, err := c.Progress(ctx, set)
	if want := (Game{Winner: 2, Stocks: [2]int{0, 2}, P1Char: "Mario", P2Char: "Fox"}); err != nil || len(games) != 1 || games[0] != want {
		t.Errorf("progress %+v %v, want %+v", games, err, want)
	}
	games = append(games, Game{Winner: 1, Stocks: [2]int{3, 0}})
	if err := c.Save(ctx, set, games, false); err != nil {
		t.Fatal(err)
	}
	if reported["setId"] != 3.0 || reported["entrant1"] != 55.0 || reported["watcher"] != true {
		t.Errorf("reported %v", reported)
	}
	if got := fmt.Sprint(reported["games"]); got != "[map[p1Char:Mario p2Char:Fox p2Stocks:2 winner:2] map[p1Char: p1Stocks:3 p2Char: winner:1]]" {
		t.Errorf("games sent %s", got)
	}
	if err := c.Save(ctx, set, games, true); !errors.Is(err, ErrReported) {
		t.Errorf("save of a reported set: %v, want ErrReported", err)
	}
	if settings, err := c.Status(ctx, Status{StreamID: 5, SetID: 3}); err != nil || !settings.Swapped || fmt.Sprint(settings.Play) != "[4]" || settings.Clear != 3 || settings.BestOf != 5 {
		t.Errorf("status %+v %v", settings, err)
	}

	bad, _ := NewClient("http://to:wrong@"+srv.Listener.Addr().String(), "octagon")
	if _, err := bad.Streams(ctx); err == nil {
		t.Error("a refused login wasn't an error")
	}
}

func TestSaveReported(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		status     int
		want       error
	}{
		{"by code", `{"error":"start.gg has it finished","code":"already_reported"}`, http.StatusConflict, ErrReported},
		{"by message from an older API", `{"error":"this set has already been reported"}`, http.StatusConflict, ErrReported},
		{"another conflict", `{"error":"the players in this set have changed"}`, http.StatusConflict, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				w.Write([]byte(tc.body))
			}))
			defer srv.Close()
			c, err := NewClient(srv.URL, "octagon")
			if err != nil {
				t.Fatal(err)
			}
			err = c.Save(context.Background(), Set{ID: 3, Entrant1: 1, Entrant2: 2}, nil, true)
			if got := errors.Is(err, ErrReported); got != (tc.want != nil) || err == nil {
				t.Errorf("Save = %v, want ErrReported: %v", err, tc.want != nil)
			}
		})
	}
}

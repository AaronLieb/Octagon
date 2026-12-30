package watcher

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Stream is one of the tournament's streams on start.gg.
type Stream struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// Client reports through the Octagon API (api/), as the report page does,
// and follows the stream page.
type Client struct {
	base       *url.URL // without its login, which is in user
	user       *url.Userinfo
	tournament string
	streamID   int
	http       *http.Client
}

// NewClient talks to the API at base, such as https://user:password@octagon.beer
// or http://localhost:8080, about a tournament's short slug, like octagon.
func NewClient(base, tournament string) (*Client, error) {
	u, err := url.Parse(strings.TrimRight(base, "/"))
	if err != nil || u.Host == "" {
		return nil, fmt.Errorf("OCTAGON_API should be the API's address, like https://user:password@octagon.beer")
	}
	user := u.User
	u.User = nil
	return &Client{base: u, user: user, tournament: tournament, http: &http.Client{Timeout: 20 * time.Second}}, nil
}

// SetStream says which stream's sets to report.
func (c *Client) SetStream(id int) { c.streamID = id }

type apiSet struct {
	ID       int `json:"id"`
	Entrant1 int `json:"entrant1"`
	Entrant2 int `json:"entrant2"`
	Player1  struct {
		Name string `json:"name"`
	} `json:"player1"`
	Player2 struct {
		Name string `json:"name"`
	} `json:"player2"`
}

// streamAnswer is the API's GET /api/stream.
type streamAnswer struct {
	Streams []Stream `json:"streams"`
	Current *apiSet  `json:"current"`
}

func (c *Client) stream(ctx context.Context) (streamAnswer, error) {
	var out streamAnswer
	path := "/api/stream?tournament=" + url.QueryEscape(c.tournament)
	if c.streamID != 0 {
		path += "&stream=" + strconv.Itoa(c.streamID)
	}
	err := c.do(ctx, "GET", path, nil, &out)
	return out, err
}

// Streams returns the tournament's streams.
func (c *Client) Streams(ctx context.Context) ([]Stream, error) {
	a, err := c.stream(ctx)
	return a.Streams, err
}

// OnStream returns the set on the stream: the one in progress, or else the
// next in its queue, as the stream page shows it.
func (c *Client) OnStream(ctx context.Context) (Set, bool, error) {
	a, err := c.stream(ctx)
	if err != nil || a.Current == nil {
		return Set{}, false, err
	}
	s := a.Current
	return Set{ID: s.ID, Entrant1: s.Entrant1, Entrant2: s.Entrant2, Player1: s.Player1.Name, Player2: s.Player2.Name}, true, nil
}

// apiGame is a game as the API sends it.
type apiGame struct {
	Winner   int    `json:"winner"`
	P1Char   string `json:"p1Char"`
	P2Char   string `json:"p2Char"`
	P1Stocks int    `json:"p1Stocks,omitempty"`
	P2Stocks int    `json:"p2Stocks,omitempty"`
}

// Progress returns the games saved on a set.
func (c *Client) Progress(ctx context.Context, set Set) ([]Game, error) {
	var out struct {
		Games []apiGame `json:"games"`
	}
	path := fmt.Sprintf("/api/sets/%d/games?entrant1=%d&entrant2=%d", set.ID, set.Entrant1, set.Entrant2)
	if err := c.do(ctx, "GET", path, nil, &out); err != nil {
		return nil, err
	}
	games := make([]Game, len(out.Games))
	for i, g := range out.Games {
		games[i] = Game{Winner: g.Winner, Stocks: [2]int{g.P1Stocks, g.P2Stocks}, P1Char: g.P1Char, P2Char: g.P2Char}
	}
	return games, nil
}

// Save saves a set's games so far, or with final reports the set.
func (c *Client) Save(ctx context.Context, set Set, games []Game, final bool) error {
	out := make([]apiGame, len(games))
	for i, g := range games {
		out[i] = apiGame{Winner: g.Winner, P1Char: g.P1Char, P2Char: g.P2Char, P1Stocks: g.Stocks[0], P2Stocks: g.Stocks[1]}
	}
	body := map[string]any{"setId": set.ID, "entrant1": set.Entrant1, "entrant2": set.Entrant2, "progress": !final, "games": out}
	err := c.do(ctx, "POST", "/api/sets/report", body, nil)
	if e, ok := errors.AsType[*apiError](err); ok && e.status == http.StatusConflict && strings.Contains(e.message, "already been reported") {
		return ErrReported
	}
	return err
}

// Status tells the stream page what the watcher sees, and returns what a TO
// has said about the set.
func (c *Client) Status(ctx context.Context, s Status) (Settings, error) {
	var out struct {
		Swapped  bool  `json:"swapped"`
		Replayed int   `json:"replayed"`
		Play     []int `json:"play"`
		Clear    int   `json:"clear"`
	}
	err := c.do(ctx, "POST", "/api/stream/watchers", s, &out)
	return Settings{Swapped: out.Swapped, Replayed: out.Replayed, Play: out.Play, Clear: out.Clear}, err
}

type apiError struct {
	status  int
	message string
}

func (e *apiError) Error() string {
	return fmt.Sprintf("the Octagon API answered %d: %s", e.status, e.message)
}

func (c *Client) do(ctx context.Context, method, path string, body, out any) error {
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base.String()+path, r)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.user != nil {
		pass, _ := c.user.Password()
		req.SetBasicAuth(c.user.Username(), pass)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("can't reach the Octagon API at %s: %w", c.base.Host, err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	if resp.StatusCode == http.StatusUnauthorized {
		return &apiError{resp.StatusCode, "the login in OCTAGON_API was refused"}
	}
	if resp.StatusCode >= 300 {
		var e struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(data, &e)
		if e.Error == "" {
			e.Error = http.StatusText(resp.StatusCode)
		}
		return &apiError{resp.StatusCode, e.Error}
	}
	if out != nil {
		if err := json.Unmarshal(data, out); err != nil {
			return fmt.Errorf("read the Octagon API's answer: %w", err)
		}
	}
	return nil
}

package watcher

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Stream is one of the tournament's streams on start.gg.
type Stream struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// Client reports through the Octagon API (api/), as the report page does.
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
	State    int `json:"state"`
	Entrant1 int `json:"entrant1"`
	Entrant2 int `json:"entrant2"`
	Player1  struct {
		Name string `json:"name"`
	} `json:"player1"`
	Player2 struct {
		Name string `json:"name"`
	} `json:"player2"`
	StartedAt *time.Time `json:"startedAt"`
	Stream    *Stream    `json:"stream"`
}

type setsAnswer struct {
	Sets    []apiSet `json:"sets"`
	Streams []Stream `json:"streams"`
}

func (c *Client) sets(ctx context.Context) (setsAnswer, error) {
	var out setsAnswer
	err := c.do(ctx, "GET", "/api/sets?tournament="+url.QueryEscape(c.tournament), nil, &out)
	return out, err
}

// Streams returns the tournament's streams.
func (c *Client) Streams(ctx context.Context) ([]Stream, error) {
	a, err := c.sets(ctx)
	return a.Streams, err
}

// State numbers of start.gg sets, as in package tournament.
const (
	stateInProgress = 2
	stateCalled     = 6
)

// OnStream returns the set on the stream: one in progress first, then one
// called, then the first in the queue.
func (c *Client) OnStream(ctx context.Context) (Set, bool, error) {
	a, err := c.sets(ctx)
	if err != nil {
		return Set{}, false, err
	}
	var best *apiSet
	rank := func(s apiSet) int {
		switch s.State {
		case stateInProgress:
			return 0
		case stateCalled:
			return 1
		}
		return 2
	}
	for i, s := range a.Sets {
		if s.Stream == nil || s.Stream.ID != c.streamID {
			continue
		}
		if best == nil || rank(s) < rank(*best) {
			best = &a.Sets[i]
		}
	}
	if best == nil {
		return Set{}, false, nil
	}
	return Set{ID: best.ID, Entrant1: best.Entrant1, Entrant2: best.Entrant2, Player1: best.Player1.Name, Player2: best.Player2.Name}, true, nil
}

type apiGame struct {
	Winner int `json:"winner"`
}

// Progress returns the winners of the games saved on a set, and its length.
func (c *Client) Progress(ctx context.Context, set Set) ([]int, int, error) {
	var out struct {
		Games  []apiGame `json:"games"`
		BestOf int       `json:"bestOf"`
	}
	path := fmt.Sprintf("/api/sets/%d/games?entrant1=%d&entrant2=%d", set.ID, set.Entrant1, set.Entrant2)
	if err := c.do(ctx, "GET", path, nil, &out); err != nil {
		return nil, 0, err
	}
	winners := make([]int, len(out.Games))
	for i, g := range out.Games {
		winners[i] = g.Winner
	}
	return winners, out.BestOf, nil
}

// Save saves a set's games so far, or with final reports the set.
func (c *Client) Save(ctx context.Context, set Set, winners []int, final bool) error {
	games := make([]apiGame, len(winners))
	for i, w := range winners {
		games[i] = apiGame{Winner: w}
	}
	body := map[string]any{"setId": set.ID, "entrant1": set.Entrant1, "entrant2": set.Entrant2, "progress": !final, "games": games}
	err := c.do(ctx, "POST", "/api/sets/report", body, nil)
	if e, ok := err.(*apiError); ok && e.status == http.StatusConflict && strings.Contains(e.message, "already been reported") {
		return ErrReported
	}
	return err
}

// Status tells the report page what the watcher sees.
func (c *Client) Status(ctx context.Context, s Status) (bool, error) {
	var out struct {
		Swapped bool `json:"swapped"`
	}
	err := c.do(ctx, "POST", "/api/stream/watchers", s, &out)
	return out.Swapped, err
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

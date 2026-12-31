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

	"github.com/AaronLieb/octagon/api/wire"
)

// Stream is one of the tournament's streams on start.gg.
type Stream = wire.Stream

// Client reports through the Octagon API (api/), never straight to start.gg.
type Client struct {
	base       *url.URL // without its login, which is in user: never log it
	user       *url.Userinfo
	tournament string
	streamID   int
	http       *http.Client
}

// NewClient talks to the API at base, like https://user:password@octagon.beer,
// about a tournament's short slug.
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

func (c *Client) stream(ctx context.Context) (wire.StreamResponse, error) {
	var out wire.StreamResponse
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

// OnStream returns the set in progress on the stream, or else the next.
func (c *Client) OnStream(ctx context.Context) (Set, bool, error) {
	a, err := c.stream(ctx)
	if err != nil || a.Current == nil {
		return Set{}, false, err
	}
	s := a.Current
	return Set{ID: s.ID, Entrant1: s.Entrant1, Entrant2: s.Entrant2, Player1: s.Player1.Name, Player2: s.Player2.Name, BestOf: s.BestOf}, true, nil
}

// Progress returns the games saved on a set.
func (c *Client) Progress(ctx context.Context, set Set) ([]Game, error) {
	var out wire.GamesResponse
	path := fmt.Sprintf("/api/sets/%d/games?entrant1=%d&entrant2=%d", set.ID, set.Entrant1, set.Entrant2)
	if err := c.do(ctx, "GET", path, nil, &out); err != nil {
		return nil, err
	}
	games := make([]Game, len(out.Games))
	for i, g := range out.Games {
		games[i] = Game{Winner: int(g.Winner), Stocks: [2]int{g.P1Stocks, g.P2Stocks}, P1Char: g.P1Char, P2Char: g.P2Char}
	}
	return games, nil
}

// Save saves a set's games so far, or with final reports it.
func (c *Client) Save(ctx context.Context, set Set, games []Game, final bool) error {
	body := wire.ReportSetRequest{SetID: set.ID, Entrant1: set.Entrant1, Entrant2: set.Entrant2, Progress: !final, Watcher: true, Games: make([]wire.Game, len(games))}
	for i, g := range games {
		body.Games[i] = wire.Game{Winner: wire.Entrant(g.Winner), P1Char: g.P1Char, P2Char: g.P2Char, P1Stocks: g.Stocks[0], P2Stocks: g.Stocks[1]}
	}
	err := c.do(ctx, "POST", "/api/sets/report", body, nil)
	if e, ok := errors.AsType[*apiError](err); ok && e.reported() {
		return ErrReported
	}
	return err
}

// Status sends what the watcher sees and returns what a TO has said.
func (c *Client) Status(ctx context.Context, s Status) (Settings, error) {
	var out Settings
	err := c.do(ctx, "POST", "/api/stream/watchers", s, &out)
	return out, err
}

type apiError struct {
	status  int
	message string
	code    wire.ErrorCode
}

// reported matches the message too, as an older API sends no code.
func (e *apiError) reported() bool {
	return e.code == wire.CodeAlreadyReported || e.status == http.StatusConflict && strings.Contains(e.message, "already been reported")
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
		return &apiError{status: resp.StatusCode, message: "the login in OCTAGON_API was refused"}
	}
	if resp.StatusCode >= 300 {
		var e wire.Error
		_ = json.Unmarshal(data, &e)
		if e.Error == "" {
			e.Error = http.StatusText(resp.StatusCode)
		}
		return &apiError{status: resp.StatusCode, message: e.Error, code: e.Code}
	}
	if out != nil {
		if err := json.Unmarshal(data, out); err != nil {
			return fmt.Errorf("read the Octagon API's answer: %w", err)
		}
	}
	return nil
}

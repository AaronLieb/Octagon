// Package startggprod talks to start.gg's website API, which can change registrations
// but needs a TO's login session instead of an API key.
package startggprod

import (
	"context"
	"errors"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/Khan/genqlient/graphql"
)

// URL is start.gg's website GraphQL API; tests change it.
var URL = siteURL() + "/api/-/gql"

// siteURL is start.gg's website, unless STARTGG_SITE_URL points the client at a fake start.gg.
func siteURL() string {
	if url := os.Getenv("STARTGG_SITE_URL"); url != "" {
		return strings.TrimSuffix(url, "/")
	}
	return "https://www.start.gg"
}

// clientVersion imitates start.gg's website: if refused, its pages give the current "clientVersion".
const clientVersion = "20"

// ErrNotLoggedIn means there is no saved session, or start.gg no longer accepts it.
var ErrNotLoggedIn = errors.New("not logged in to start.gg: run 'octagon login' (with --server to log the website in)")

// ErrNotAdmin means the logged-in account can't manage the tournament.
var ErrNotAdmin = errors.New("the logged-in start.gg account isn't an admin of this tournament: log in as one of its admins")

var (
	mu       sync.Mutex
	client   graphql.Client
	override graphql.Client
)

type clientKey struct{}

func withClient(ctx context.Context, c graphql.Client) context.Context {
	return context.WithValue(ctx, clientKey{}, c)
}

// GetClient returns a client using the saved session.
func GetClient(ctx context.Context) (graphql.Client, error) {
	if c, ok := ctx.Value(clientKey{}).(graphql.Client); ok {
		return c, nil
	}
	mu.Lock()
	defer mu.Unlock()
	if override != nil {
		return override, nil
	}
	if client == nil {
		s, err := LoadSession()
		if err != nil {
			return nil, err
		}
		client = NewClient(URL, s)
	}
	return client, nil
}

// SetClient replaces the client until restore is called; for tests, through startggtest.InstallProd.
func SetClient(c graphql.Client) (restore func()) {
	mu.Lock()
	defer mu.Unlock()
	prev := override
	override = c
	return func() {
		mu.Lock()
		defer mu.Unlock()
		override = prev
	}
}

func forget() {
	mu.Lock()
	defer mu.Unlock()
	client = nil
}

// NewClient returns a client that sends requests to url as the session's user.
func NewClient(url string, s Session) graphql.Client {
	return graphql.NewClient(url, &http.Client{
		Transport: &sessionTransport{session: s, wrapped: http.DefaultTransport},
		Timeout:   15 * time.Second,
	})
}

type sessionTransport struct {
	session Session
	wrapped http.RoundTripper
}

func (t *sessionTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	req = req.Clone(req.Context())
	req.Header.Set("Cookie", t.session.Cookie)
	if t.session.UserAgent != "" {
		req.Header.Set("User-Agent", t.session.UserAgent)
	}
	// start.gg's website sends these with every request.
	if req.Header.Get("X-Web-Source") == "" {
		req.Header.Set("X-Web-Source", "gg-web-gql-client")
	}
	req.Header.Set("Client-Version", clientVersion)
	req.Header.Set("Apollo-Client-Id", "smashgg-legacy")
	return t.wrapped.RoundTrip(req)
}

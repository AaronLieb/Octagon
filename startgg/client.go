// Package startgg is the client of start.gg's public GraphQL API.
package startgg

import (
	"context"
	"errors"
	"net"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/Khan/genqlient/graphql"
	"github.com/charmbracelet/log"
)

var (
	client    graphql.Client
	clientErr error
	once      sync.Once
)

const (
	APIVersion = "alpha"
	BaseURL    = "https://api.start.gg/gql/"
	URL        = BaseURL + APIVersion
)

// apiURL is URL unless STARTGG_API_URL points the client at a fake start.gg.
func apiURL() string {
	if url := os.Getenv("STARTGG_API_URL"); url != "" {
		return url
	}
	return URL
}

type authedTransport struct {
	key     string
	wrapped http.RoundTripper
}

func (t *authedTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	req.Header.Set("Authorization", "Bearer "+t.key)
	return t.wrapped.RoundTrip(req)
}

// GetClient returns the shared start.gg client; if creating it fails, every call returns that error.
func GetClient(ctx context.Context) (graphql.Client, error) {
	once.Do(func() {
		key := os.Getenv("STARTGG_API_KEY")
		if key == "" {
			clientErr = errors.New("must set STARTGG_API_KEY=<startgg token>")
			return
		}
		log.Debug("Found API Key")
		client = newClient(apiURL(), key)
	})

	return client, clientErr
}

// SetClient replaces the shared client until restore is called; for tests, through startggtest.
func SetClient(c graphql.Client) (restore func()) {
	once.Do(func() {}) // keep a later GetClient from overwriting c
	prevClient, prevErr := client, clientErr
	client, clientErr = c, nil
	return func() {
		client, clientErr = prevClient, prevErr
		if prevClient == nil && prevErr == nil {
			once = sync.Once{}
		}
	}
}

// ErrBadKey means start.gg refused STARTGG_API_KEY.
var ErrBadKey = errors.New("start.gg refused the API key: check STARTGG_API_KEY in ~/.config/octagon/octagonrc (or .env), and that it is the same key the API server uses")

// keyChecker turns start.gg's bare 401 into ErrBadKey.
type keyChecker struct{ graphql.Client }

func (c keyChecker) MakeRequest(ctx context.Context, req *graphql.Request, resp *graphql.Response) error {
	err := c.Client.MakeRequest(ctx, req, resp)
	if httpErr, ok := errors.AsType[*graphql.HTTPError](err); ok && httpErr.StatusCode == http.StatusUnauthorized {
		return ErrBadKey
	}
	return err
}

func newClient(url, key string) graphql.Client {
	return limited{limiter: shared, Client: keyChecker{graphql.NewClient(url, &http.Client{
		Transport: &authedTransport{
			key: key,
			wrapped: &http.Transport{
				DialContext:         (&net.Dialer{Timeout: 5 * time.Second}).DialContext,
				TLSHandshakeTimeout: 5 * time.Second,
			},
		},
		Timeout: 10 * time.Second,
	})}}
}

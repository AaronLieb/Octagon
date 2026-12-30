/* Package startgg provides an interface to the graphql api,
* as well as various helper methods and models */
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

type authedTransport struct {
	key     string
	wrapped http.RoundTripper
}

func (t *authedTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	req.Header.Set("Authorization", "Bearer "+t.key)
	return t.wrapped.RoundTrip(req)
}

// GetClient returns the shared start.gg client, creating it on first use.
// If creation fails, every call returns the same error.
func GetClient(ctx context.Context) (graphql.Client, error) {
	once.Do(func() {
		key := os.Getenv("STARTGG_API_KEY")
		if key == "" {
			clientErr = errors.New("must set STARTGG_API_KEY=<startgg token>")
			return
		}
		log.Debug("Found API Key")
		client = newClient(URL, key)
	})

	return client, clientErr
}

// SetClient replaces the shared client and returns a function that restores the
// previous one. It exists for tests; see the startggtest package.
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

// keyChecker turns start.gg's 401, which says nothing, into ErrBadKey.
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

// Package obs talks to OBS Studio over its WebSocket server: screenshots of
// a source, saving the replay buffer, and playing clips on stream.
package obs

import (
	"errors"
	"fmt"
	"os"
	"sync"

	"github.com/andreykaipov/goobs"
)

// DefaultAddr is where OBS's WebSocket server listens unless OBS_WS_ADDR says
// otherwise.
const DefaultAddr = "localhost:4455"

var (
	client    *goobs.Client
	clientErr error
	once      sync.Once
)

// ErrNoOBS means OBS couldn't be reached.
var ErrNoOBS = errors.New("can't reach OBS: is it open, with Tools → WebSocket Server Settings → Enable WebSocket server ticked? Set OBS_WS_ADDR and OBS_WS_PASS in octagonrc to its port and password")

// Client returns the OBS client, connecting on first use with OBS_WS_ADDR
// (default localhost:4455) and OBS_WS_PASS.
func Client() (*goobs.Client, error) {
	once.Do(func() {
		addr := os.Getenv("OBS_WS_ADDR")
		if addr == "" {
			addr = DefaultAddr
		}
		var opts []goobs.Option
		if pass := os.Getenv("OBS_WS_PASS"); pass != "" {
			opts = append(opts, goobs.WithPassword(pass))
		}
		client, clientErr = goobs.New(addr, opts...)
		if clientErr != nil {
			clientErr = fmt.Errorf("%w (%v)", ErrNoOBS, clientErr)
		}
	})
	return client, clientErr
}

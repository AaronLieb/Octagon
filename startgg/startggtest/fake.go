// Package startggtest provides an in-memory start.gg client for tests.
package startggtest

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"testing"

	"github.com/AaronLieb/octagon/startgg"
	startggprod "github.com/AaronLieb/octagon/startgg/prod"
	"github.com/Khan/genqlient/graphql"
)

// Handler answers one GraphQL operation with the JSON of its "data" field.
type Handler func(vars map[string]any) (string, error)

// Call records one operation sent to the fake.
type Call struct {
	Op   string
	Vars map[string]any
}

// Fake is a graphql.Client that answers from handlers keyed by operation name.
type Fake struct {
	mu       sync.Mutex
	handlers map[string]Handler
	calls    []Call
}

// Install makes a Fake the shared start.gg client until the test ends. Because
// the client is shared, tests that use it must not run in parallel.
func Install(t testing.TB, handlers map[string]Handler) *Fake {
	t.Helper()
	f := &Fake{handlers: handlers}
	t.Cleanup(startgg.SetClient(f))
	return f
}

// InstallProd is Install for the client of start.gg's website API, startggprod.
func InstallProd(t testing.TB, handlers map[string]Handler) *Fake {
	t.Helper()
	f := &Fake{handlers: handlers}
	t.Cleanup(startggprod.SetClient(f))
	return f
}

// JSON returns a Handler that always answers with data.
func JSON(data string) Handler {
	return func(map[string]any) (string, error) { return data, nil }
}

// Error returns a Handler that always fails.
func Error(err error) Handler {
	return func(map[string]any) (string, error) { return "", err }
}

// Pages returns a Handler that answers page 1 with the first document, page 2
// with the second, and so on.
func Pages(pages ...string) Handler {
	return func(vars map[string]any) (string, error) {
		page, _ := vars["page"].(float64)
		if page < 1 || int(page) > len(pages) {
			return "", fmt.Errorf("startggtest: unexpected page %v", vars["page"])
		}
		return pages[int(page)-1], nil
	}
}

// MakeRequest implements graphql.Client.
func (f *Fake) MakeRequest(_ context.Context, req *graphql.Request, resp *graphql.Response) error {
	raw, err := json.Marshal(req.Variables)
	if err != nil {
		return err
	}
	var vars map[string]any
	if err := json.Unmarshal(raw, &vars); err != nil {
		return err
	}

	f.mu.Lock()
	f.calls = append(f.calls, Call{Op: req.OpName, Vars: vars})
	handler, ok := f.handlers[req.OpName]
	f.mu.Unlock()
	if !ok {
		return fmt.Errorf("startggtest: no handler for %s", req.OpName)
	}

	data, err := handler(vars)
	if err != nil {
		return err
	}
	return json.Unmarshal([]byte(data), resp.Data)
}

// Calls returns the recorded calls to op, oldest first.
func (f *Fake) Calls(op string) []Call {
	f.mu.Lock()
	defer f.mu.Unlock()
	var calls []Call
	for _, c := range f.calls {
		if c.Op == op {
			calls = append(calls, c)
		}
	}
	return calls
}

package startggprod

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"
)

// RESTURL is where start.gg's website sends its older, non-GraphQL requests.
// Tests change it.
var RESTURL = "https://www.start.gg/api/-/rest/"

// StartPhaseGroup starts a bracket (a phase group, or pool) without calling any
// of its sets, as the "Start bracket" button on start.gg does. It never
// publishes the bracket.
func StartPhaseGroup(ctx context.Context, phaseGroupID int) error {
	if _, err := currentUser(ctx); err != nil {
		return err
	}
	session, err := LoadSession()
	if err != nil {
		return err
	}
	id := strconv.Itoa(phaseGroupID)
	// Only the pool: the site adds "publishBrackets" when the TO ticks it.
	body, err := json.Marshal(map[string]any{"phaseGroupId": phaseGroupID})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, RESTURL+"phase_group/"+id+"/start", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Web-Source", "api-proxy-xhr") // what the site sends with these requests

	client := &http.Client{Transport: &sessionTransport{session: session, wrapped: http.DefaultTransport}, Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("failed to reach start.gg: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusOK {
		return nil
	}
	msg, _ := io.ReadAll(io.LimitReader(resp.Body, 2000))
	return explain(ctx, fmt.Errorf("start.gg refused to start the bracket (%s): %s", resp.Status, restError(msg)))
}

// restError picks start.gg's explanation out of an error response.
func restError(body []byte) string {
	var parsed struct {
		Message any `json:"message"`
		Error   any `json:"error"`
	}
	if json.Unmarshal(body, &parsed) == nil {
		for _, m := range []any{parsed.Message, parsed.Error} {
			if s, ok := m.(string); ok && s != "" {
				return s
			}
		}
	}
	return string(body)
}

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

// RESTURL is start.gg's website REST API; tests change it.
var RESTURL = "https://www.start.gg/api/-/rest/"

// StartPhaseGroup starts a phase group without calling a set, as start.gg's "Start bracket" button does.
func StartPhaseGroup(ctx context.Context, phaseGroupID int) error {
	if _, err := currentUser(ctx); err != nil {
		return err
	}
	session, err := LoadSession()
	if err != nil {
		return err
	}
	id := strconv.Itoa(phaseGroupID)
	// Never add "publishBrackets", which the site sends when the TO ticks it.
	body, err := json.Marshal(map[string]any{"phaseGroupId": phaseGroupID})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, RESTURL+"phase_group/"+id+"/start", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Web-Source", "api-proxy-xhr")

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

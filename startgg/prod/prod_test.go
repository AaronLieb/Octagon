package startggprod_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/AaronLieb/octagon/config"
	startggprod "github.com/AaronLieb/octagon/startgg/prod"
	"github.com/AaronLieb/octagon/startgg/startggtest"
)

var session = startggprod.Session{Cookie: "gg_session=abc; other=1", UserAgent: "Safari"}

// fakeSite answers currentUser like start.gg, as user, or as nobody if user is
// empty, and records the headers of the last request.
func fakeSite(t *testing.T, user string) *http.Header {
	t.Helper()
	var last http.Header
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		last = r.Header.Clone()
		_, _ = io.Copy(io.Discard, r.Body)
		if user == "" {
			fmt.Fprint(w, `{"data":{"currentUser":null}}`)
			return
		}
		fmt.Fprintf(w, `{"data":{"currentUser":{"id":5,"player":{"gamerTag":%q}}}}`, user)
	}))
	t.Cleanup(srv.Close)
	prev := startggprod.URL
	startggprod.URL = srv.URL
	t.Cleanup(func() { startggprod.URL = prev })
	return &last
}

func TestRequestsLookLikeTheWebsite(t *testing.T) {
	headers := fakeSite(t, "alieb")
	if user, err := startggprod.Verify(context.Background(), session); err != nil || user != "alieb" {
		t.Fatalf("Verify = %q, %v", user, err)
	}
	for name, want := range map[string]string{
		"Cookie": session.Cookie, "User-Agent": "Safari", "X-Web-Source": "gg-web-gql-client", "Client-Version": "20",
	} {
		if got := headers.Get(name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
}

func TestSessions(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	if _, err := startggprod.LoadSession(); !errors.Is(err, startggprod.ErrNotLoggedIn) {
		t.Errorf("no session: err = %v", err)
	}

	fakeSite(t, "")
	if _, err := startggprod.SaveSession(context.Background(), session); !errors.Is(err, startggprod.ErrNotLoggedIn) {
		t.Errorf("saving a logged-out session: err = %v", err)
	}
	if _, err := os.Stat(config.GetConfigPath() + "startgg-session.json"); err == nil {
		t.Error("saved a session that doesn't work")
	}

	fakeSite(t, "alieb")
	saved, err := startggprod.SaveSession(context.Background(), session)
	if err != nil || saved.User != "alieb" || saved.SavedAt.IsZero() {
		t.Fatalf("SaveSession = %+v, %v", saved, err)
	}
	info, err := os.Stat(config.GetConfigPath() + "startgg-session.json")
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("session file: %v, %v; want only the owner to read it", info.Mode(), err)
	}
	if loaded, err := startggprod.LoadSession(); err != nil || loaded.Cookie != session.Cookie {
		t.Errorf("LoadSession = %+v, %v", loaded, err)
	}

	if err := startggprod.DeleteSession(); err != nil {
		t.Fatal(err)
	}
	if err := startggprod.DeleteSession(); err != nil {
		t.Errorf("deleting twice: %v", err)
	}
	if _, err := startggprod.LoadSession(); !errors.Is(err, startggprod.ErrNotLoggedIn) {
		t.Errorf("after delete: err = %v", err)
	}
}

// registration answers for a participant in events 1 (paid) and 3, in a tournament
// with events 1, 2 and 3.
const registration = `{"participant":{"id":7,"gamerTag":"Alice","events":[{"id":3},{"id":1}],
	"eventsInfo":[{"eventId":1,"paid":true},{"eventId":3,"paid":false}],
	"tournament":{"events":[{"id":1,"slug":"tournament/t/event/ultimate-singles"},{"id":2,"slug":"tournament/t/event/redemption-bracket"},{"id":3,"slug":"tournament/t/event/doubles"}]}}}`

// echo answers the change with the events it asked for.
func echo(vars map[string]any) (string, error) {
	events := []string{}
	for _, id := range vars["eventIds"].([]any) {
		events = append(events, fmt.Sprintf(`{"id":%v}`, id))
	}
	return `{"updateParticipantRegistration":{"id":7,"events":[` + strings.Join(events, ",") + `]}}`, nil
}

func TestSetEvent(t *testing.T) {
	tests := []struct {
		name, event      string
		in, changed      bool
		wantIDs, wantPay string
	}{
		{"add", "redemption-bracket", true, true, "[1 2 3]", "[1 2]"},
		{"remove", "ultimate-singles", false, true, "[3]", "[]"},
		{"remove unpaid", "doubles", false, true, "[1]", "[1]"},
		{"already in", "doubles", true, false, "", ""},
		{"already out", "redemption-bracket", false, false, "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := startggtest.InstallProd(t, map[string]startggtest.Handler{
				"GetParticipantRegistration": startggtest.JSON(registration),
				"UpdateParticipantEvents":    echo,
			})
			changed, err := startggprod.SetEvent(context.Background(), 7, tt.event, tt.in)
			if err != nil || changed != tt.changed {
				t.Fatalf("SetEvent = %v, %v; want %v", changed, err, tt.changed)
			}
			calls := fake.Calls("UpdateParticipantEvents")
			if !tt.changed {
				if len(calls) != 0 {
					t.Error("changed the registration anyway")
				}
				return
			}
			vars := calls[0].Vars
			if got := fmt.Sprint(vars["eventIds"]); got != tt.wantIDs {
				t.Errorf("eventIds = %s, want %s", got, tt.wantIDs)
			}
			if got := fmt.Sprint(vars["paidEventIds"]); got != tt.wantPay && !(got == "[]" && tt.wantPay == "[]") {
				t.Errorf("paidEventIds = %s, want %s", got, tt.wantPay)
			}
			if vars["participantId"] != float64(7) {
				t.Errorf("participantId = %v", vars["participantId"])
			}
		})
	}
}

func TestSetEventRefuses(t *testing.T) {
	only := strings.Replace(registration, `"events":[{"id":3},{"id":1}]`, `"events":[{"id":1}]`, 1)
	wrongReply := func(map[string]any) (string, error) {
		return `{"updateParticipantRegistration":{"id":7,"events":[{"id":1}]}}`, nil
	}
	loggedIn := startggtest.JSON(`{"currentUser":{"id":5}}`)
	tests := []struct {
		name, event string
		handlers    map[string]startggtest.Handler
		want        string
		changes     int
	}{
		{"unknown event", "squad-strike", map[string]startggtest.Handler{"GetParticipantRegistration": startggtest.JSON(registration)}, "no event", 0},
		{"last event", "ultimate-singles", map[string]startggtest.Handler{"GetParticipantRegistration": startggtest.JSON(only)}, "no events", 0},
		{"not an admin", "doubles", map[string]startggtest.Handler{"GetParticipantRegistration": startggtest.JSON(`{"participant":null}`), "GetCurrentUser": loggedIn}, "admin", 0},
		{"logged out", "doubles", map[string]startggtest.Handler{"GetParticipantRegistration": startggtest.Error(errors.New("401")), "GetCurrentUser": startggtest.JSON(`{"currentUser":null}`)}, "octagon login", 0},
		{"unexpected reply", "redemption-bracket", map[string]startggtest.Handler{"GetParticipantRegistration": startggtest.JSON(registration), "UpdateParticipantEvents": wrongReply}, "check their registration", 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := startggtest.InstallProd(t, tt.handlers)
			_, err := startggprod.SetEvent(context.Background(), 7, tt.event, tt.event == "redemption-bracket")
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("err = %v, want it to mention %q", err, tt.want)
			}
			if got := len(fake.Calls("UpdateParticipantEvents")); got != tt.changes {
				t.Errorf("%d changes, want %d", got, tt.changes)
			}
		})
	}
}

package startggprod_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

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
				"GetCurrentUser":             loggedIn,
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

var (
	loggedIn  = startggtest.JSON(`{"currentUser":{"id":5}}`)
	loggedOut = startggtest.JSON(`{"currentUser":null}`)
)

func TestSetEventRefuses(t *testing.T) {
	only := strings.Replace(registration, `"events":[{"id":3},{"id":1}]`, `"events":[{"id":1}]`, 1)
	// What start.gg answers an account that isn't an admin: no paid status.
	// Regression: start.gg lists the events to anyone, but only admins see "paid".
	notAdmin := strings.Replace(registration, `"eventsInfo":[{"eventId":1,"paid":true},{"eventId":3,"paid":false}]`, `"eventsInfo":[{"eventId":1,"paid":null},{"eventId":3,"paid":null}]`, 1)
	wrongReply := func(map[string]any) (string, error) {
		return `{"updateParticipantRegistration":{"id":7,"events":[{"id":1}]}}`, nil
	}
	expired := func(map[string]any) (string, error) { return "", errors.New("returned error 401 Unauthorized") }
	tests := []struct {
		name, event  string
		user         startggtest.Handler
		registration string
		update       startggtest.Handler
		want         error
		wantText     string
		reads        int
		changes      int
	}{
		// Regression: start.gg answers the read even when logged out.
		{name: "logged out", event: "redemption-bracket", user: loggedOut, registration: registration, want: startggprod.ErrNotLoggedIn},
		{name: "not an admin", event: "redemption-bracket", user: loggedIn, registration: notAdmin, want: startggprod.ErrNotAdmin, reads: 1},
		{name: "player not found", event: "redemption-bracket", user: loggedIn, registration: `{"participant":null}`, wantText: "refresh the attendees", reads: 1},
		{name: "unknown event", event: "squad-strike", user: loggedIn, registration: registration, wantText: "no event", reads: 1},
		{name: "last event", event: "ultimate-singles", user: loggedIn, registration: only, wantText: "no events", reads: 1},
		{name: "unexpected reply", event: "redemption-bracket", user: loggedIn, registration: registration, update: wrongReply, wantText: "check their registration", reads: 1, changes: 1},
		{name: "expired while changing", event: "redemption-bracket", user: loggedIn, registration: registration, update: expired, wantText: "returned error 401", reads: 1, changes: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := startggtest.InstallProd(t, map[string]startggtest.Handler{
				"GetCurrentUser":             tt.user,
				"GetParticipantRegistration": startggtest.JSON(tt.registration),
				"UpdateParticipantEvents":    tt.update,
			})
			_, err := startggprod.SetEvent(context.Background(), 7, tt.event, tt.event == "redemption-bracket")
			if tt.want != nil && !errors.Is(err, tt.want) {
				t.Errorf("err = %v, want %v", err, tt.want)
			}
			if tt.wantText != "" && (err == nil || !strings.Contains(err.Error(), tt.wantText)) {
				t.Errorf("err = %v, want it to mention %q", err, tt.wantText)
			}
			if got := len(fake.Calls("GetParticipantRegistration")); got != tt.reads {
				t.Errorf("%d reads, want %d", got, tt.reads)
			}
			if got := len(fake.Calls("UpdateParticipantEvents")); got != tt.changes {
				t.Errorf("%d changes, want %d", got, tt.changes)
			}
		})
	}
}

func TestSetEventLoggedOutWhileChanging(t *testing.T) {
	user := loggedIn
	startggtest.InstallProd(t, map[string]startggtest.Handler{
		"GetCurrentUser":             func(v map[string]any) (string, error) { return user(v) },
		"GetParticipantRegistration": startggtest.JSON(registration),
		"UpdateParticipantEvents": func(map[string]any) (string, error) {
			user = loggedOut
			return "", errors.New("returned error 401 Unauthorized")
		},
	})
	if _, err := startggprod.SetEvent(context.Background(), 7, "redemption-bracket", true); !errors.Is(err, startggprod.ErrNotLoggedIn) {
		t.Errorf("err = %v, want ErrNotLoggedIn", err)
	}
}

func TestStartPhaseGroup(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	if err := config.WriteJSONPrivate("startgg-session.json", startggprod.Session{Cookie: "gg_session=abc"}); err != nil {
		t.Fatal(err)
	}
	type request struct {
		method, path, cookie, source string
		body                         map[string]any
	}
	var got []request
	status := http.StatusOK
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		got = append(got, request{r.Method, r.URL.Path, r.Header.Get("Cookie"), r.Header.Get("X-Web-Source"), body})
		w.WriteHeader(status)
		if status != http.StatusOK {
			fmt.Fprint(w, `{"message":"Bracket has already been started"}`)
			return
		}
		fmt.Fprint(w, `{"entities":{}}`)
	}))
	defer site.Close()
	prev := startggprod.RESTURL
	startggprod.RESTURL = site.URL + "/api/-/rest/"
	defer func() { startggprod.RESTURL = prev }()

	startggtest.InstallProd(t, map[string]startggtest.Handler{"GetCurrentUser": loggedIn})
	if err := startggprod.StartPhaseGroup(context.Background(), 3568147); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("%d requests, want 1", len(got))
	}
	r := got[0]
	if r.method != "POST" || r.path != "/api/-/rest/phase_group/3568147/start" || r.cookie != "gg_session=abc" || r.source != "api-proxy-xhr" {
		t.Errorf("sent %+v", r)
	}
	// It must never publish the bracket.
	if len(r.body) != 1 || r.body["phaseGroupId"] != float64(3568147) {
		t.Errorf("body %v, want only the pool", r.body)
	}

	status = http.StatusBadRequest
	if err := startggprod.StartPhaseGroup(context.Background(), 3568147); err == nil || !strings.Contains(err.Error(), "already been started") {
		t.Errorf("refused: err = %v", err)
	}

	got = nil
	startggtest.InstallProd(t, map[string]startggtest.Handler{"GetCurrentUser": loggedOut})
	if err := startggprod.StartPhaseGroup(context.Background(), 3568147); !errors.Is(err, startggprod.ErrNotLoggedIn) || len(got) != 0 {
		t.Errorf("logged out: err = %v, %d requests", err, len(got))
	}
}

func TestRemoveParticipant(t *testing.T) {
	notAdmin := strings.Replace(registration, `"paid":true`, `"paid":null`, 1)
	tests := []struct {
		name, registration string
		user               startggtest.Handler
		deleteErr          error
		stays              bool // start.gg still has them after the delete
		want               bool
		wantErr            error
		wantText           string
		deletes            int
	}{
		{name: "removes", registration: registration, user: loggedIn, want: true, deletes: 1},
		{name: "already gone", registration: `{"participant":null}`, user: loggedIn},
		// Regression: start.gg answers the read even when logged out.
		{name: "logged out", registration: registration, user: loggedOut, wantErr: startggprod.ErrNotLoggedIn},
		{name: "not an admin", registration: notAdmin, user: loggedIn, wantErr: startggprod.ErrNotAdmin},
		{name: "refused", registration: registration, user: loggedIn, deleteErr: errors.New("Participant has played sets"), wantText: "Participant has played sets", deletes: 1},
		{name: "still there", registration: registration, user: loggedIn, stays: true, wantText: "didn't remove", deletes: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			deleted := false
			fake := startggtest.InstallProd(t, map[string]startggtest.Handler{
				"GetCurrentUser": tt.user,
				"GetParticipantRegistration": func(map[string]any) (string, error) {
					if deleted && !tt.stays {
						return `{"participant":null}`, nil
					}
					return tt.registration, nil
				},
				"DeleteParticipant": func(vars map[string]any) (string, error) {
					if tt.deleteErr != nil {
						return "", tt.deleteErr
					}
					deleted = true
					return `{"deleteParticipant":true}`, nil
				},
			})
			removed, err := startggprod.RemoveParticipant(context.Background(), 7)
			if removed != tt.want {
				t.Errorf("removed = %v, want %v", removed, tt.want)
			}
			if tt.wantErr != nil && !errors.Is(err, tt.wantErr) {
				t.Errorf("err = %v, want %v", err, tt.wantErr)
			}
			if tt.wantText != "" && (err == nil || !strings.Contains(err.Error(), tt.wantText)) {
				t.Errorf("err = %v, want it to mention %q", err, tt.wantText)
			}
			if tt.wantErr == nil && tt.wantText == "" && err != nil {
				t.Errorf("err = %v", err)
			}
			calls := fake.Calls("DeleteParticipant")
			if len(calls) != tt.deletes {
				t.Fatalf("%d deletes, want %d", len(calls), tt.deletes)
			}
			if tt.deletes > 0 && calls[0].Vars["participantId"] != float64(7) {
				t.Errorf("deleted %v", calls[0].Vars)
			}
		})
	}
}

// passes has a hidden pass, then a spectator's and a competitor's.
const passes = `{"tournament":{"registrationOptions":[
	{"visible":false,"values":[{"id":50}]},
	{"visible":true,"values":[{"id":60,"additional":{"venueType":"spectator"}},{"id":70,"additional":{"venueType":"competitor"}}]}]}}`

func TestRegister(t *testing.T) {
	defer startggprod.SetConfirmWaits([]time.Duration{0, 0, 0})()
	const sent = `{"events":[{"eventId":31,"paid":true}],"passTypeId":70,"player":{"gamerTag":"New"},"venueFeePaid":true}`
	// participant is how the website lists a participant.
	participant := func(id, playerID int, tag string, event int) string {
		return fmt.Sprintf(`{"id":%d,"gamerTag":%q,"player":{"id":%d},"events":[{"id":%d}]}`, id, tag, playerID, event)
	}
	tests := []struct {
		name     string
		player   startggprod.NewPlayer
		user     string
		register startggtest.Handler
		// found is who the website lists from the given look on, counting from 1.
		found     []string
		shownFrom int
		wantID    int
		wantErr   string
		wantSent  string
		wantLooks int
	}{
		{"account", startggprod.NewPlayer{PlayerID: 7, GamerTag: "Bobby"}, `{"id":5}`, startggtest.JSON(`{"registerPlayer":null}`),
			[]string{participant(601, 8, "Bobby", 31), participant(600, 7, "Bobby", 31)}, 1, 600, "",
			`{"events":[{"eventId":31,"paid":true}],"passTypeId":70,"player":{"gamerTag":"Bobby","id":7},"venueFeePaid":true}`, 1},
		{"no account", startggprod.NewPlayer{Prefix: " SEA ", GamerTag: " New "}, `{"id":5}`, startggtest.JSON(`{"registerPlayer":null}`),
			[]string{participant(600, 9, "new", 31)}, 1, 600, "",
			`{"events":[{"eventId":31,"paid":true}],"passTypeId":70,"player":{"gamerTag":"New","prefix":"SEA"},"venueFeePaid":true}`, 1},
		{"shown late", startggprod.NewPlayer{GamerTag: "New"}, `{"id":5}`, startggtest.JSON(`{"registerPlayer":null}`),
			[]string{participant(600, 9, "New", 31)}, 3, 600, "", sent, 3},
		{"never shown", startggprod.NewPlayer{GamerTag: "New"}, `{"id":5}`, startggtest.JSON(`{"registerPlayer":null}`),
			nil, 0, 0, "hasn't shown it yet", sent, 3},
		{"in another event", startggprod.NewPlayer{GamerTag: "New"}, `{"id":5}`, startggtest.JSON(`{"registerPlayer":null}`),
			[]string{participant(600, 9, "New", 32)}, 1, 0, "hasn't shown it yet", sent, 3},
		{"start.gg names them", startggprod.NewPlayer{GamerTag: "New"}, `{"id":5}`, startggtest.JSON(`{"registerPlayer":{"id":600}}`),
			nil, 0, 600, "", sent, 0},
		{"no tag", startggprod.NewPlayer{GamerTag: " "}, `{"id":5}`, nil, nil, 0, 0, "needs a tag", "", 0},
		{"logged out", startggprod.NewPlayer{GamerTag: "New"}, `null`, nil, nil, 0, 0, startggprod.ErrNotLoggedIn.Error(), "", 0},
		{"refused", startggprod.NewPlayer{GamerTag: "New"}, `{"id":5}`, startggtest.Error(errors.New("not allowed")),
			nil, 0, 0, "refused to add New", sent, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			looks := 0
			handlers := map[string]startggtest.Handler{
				"GetCurrentUser": startggtest.JSON(`{"currentUser":` + tt.user + `}`),
				"GetPassTypes":   startggtest.JSON(passes),
				"FindParticipants": func(map[string]any) (string, error) {
					looks++
					nodes := ""
					if tt.shownFrom > 0 && looks >= tt.shownFrom {
						nodes = strings.Join(tt.found, ",")
					}
					return `{"tournament":{"participants":{"nodes":[` + nodes + `]}}}`, nil
				},
			}
			if tt.register != nil {
				handlers["RegisterPlayer"] = tt.register
			}
			fake := startggtest.InstallProd(t, handlers)
			id, err := startggprod.Register(context.Background(), 900, 31, tt.player)
			if id != tt.wantID || (err == nil) != (tt.wantErr == "") || (err != nil && !strings.Contains(err.Error(), tt.wantErr)) {
				t.Errorf("Register = %d, %v; want %d, %q", id, err, tt.wantID, tt.wantErr)
			}
			if looks != tt.wantLooks {
				t.Errorf("looked %d times, want %d", looks, tt.wantLooks)
			}
			calls := fake.Calls("RegisterPlayer")
			if tt.wantSent == "" {
				if len(calls) != 0 {
					t.Errorf("sent %v, want nothing", calls)
				}
				return
			}
			if len(calls) != 1 {
				t.Fatalf("%d registrations sent, want 1", len(calls))
			}
			got, _ := json.Marshal(calls[0].Vars["fields"])
			if string(got) != tt.wantSent {
				t.Errorf("sent %s, want %s", got, tt.wantSent)
			}
		})
	}
}

func TestRegisterPassType(t *testing.T) {
	tests := []struct {
		name, passes string
		want         float64
		wantErr      bool
	}{
		{"competitor pass", passes, 70, false},
		{"first visible pass", `{"tournament":{"registrationOptions":[{"visible":false,"values":[{"id":50}]},{"visible":true,"values":[{"id":61,"additional":null},{"id":62}]}]}}`, 61, false},
		{"no pass", `{"tournament":{"registrationOptions":[]}}`, 0, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := startggtest.InstallProd(t, map[string]startggtest.Handler{
				"GetCurrentUser": startggtest.JSON(`{"currentUser":{"id":5}}`),
				"GetPassTypes":   startggtest.JSON(tt.passes),
				"RegisterPlayer": startggtest.JSON(`{"registerPlayer":{"id":600}}`),
			})
			_, err := startggprod.Register(context.Background(), 900, 31, startggprod.NewPlayer{GamerTag: "New"})
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, want error %v", err, tt.wantErr)
			}
			calls := fake.Calls("RegisterPlayer")
			if tt.wantErr {
				if len(calls) != 0 {
					t.Errorf("registered without a pass")
				}
				return
			}
			if got := calls[0].Vars["fields"].(map[string]any)["passTypeId"]; got != tt.want {
				t.Errorf("pass %v, want %v", got, tt.want)
			}
		})
	}
}

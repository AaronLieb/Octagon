package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/AaronLieb/octagon/startgg/startggtest"
)

func TestRemoveAttendee(t *testing.T) {
	const alice = `{"participant":{"id":7,"gamerTag":"Alice","events":[{"id":1}],"eventsInfo":[{"eventId":1,"paid":%s}],"tournament":{"events":[]}}}`
	tests := []struct {
		name, user, registration string
		want                     int
		wantBody                 string
		deletes                  int
	}{
		{"removes", `{"currentUser":{"id":5}}`, strings.Replace(alice, "%s", "true", 1), http.StatusOK, `{"removed":true}`, 1},
		{"already gone", `{"currentUser":{"id":5}}`, `{"participant":null}`, http.StatusOK, `{"removed":false}`, 0},
		{"logged out", `{"currentUser":null}`, strings.Replace(alice, "%s", "true", 1), http.StatusForbidden, `"login":true`, 0},
		{"not an admin", `{"currentUser":{"id":5}}`, strings.Replace(alice, "%s", "null", 1), http.StatusForbidden, "admin", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dev := setup(t, handlers{"GetParticipants": startggtest.JSON(`{"tournament":{"name":"Octagon","slug":"tournament/octagon-1","participants":{"pageInfo":{"totalPages":1},"nodes":[]}}}`)})
			deleted := false
			prod := startggtest.InstallProd(t, map[string]startggtest.Handler{
				"GetCurrentUser": startggtest.JSON(tt.user),
				"GetParticipantRegistration": func(map[string]any) (string, error) {
					if deleted {
						return `{"participant":null}`, nil
					}
					return tt.registration, nil
				},
				"DeleteParticipant": func(map[string]any) (string, error) {
					deleted = true
					return `{"deleteParticipant":true}`, nil
				},
			})
			router := New()
			send := func(method, path string, want int) string {
				t.Helper()
				w := httptest.NewRecorder()
				router.ServeHTTP(w, httptest.NewRequest(method, path, nil))
				if w.Code != want {
					t.Fatalf("%s %s = %d, want %d: %s", method, path, w.Code, want, w.Body)
				}
				return w.Body.String()
			}
			send("GET", "/api/attendees", http.StatusOK)
			got := send("DELETE", "/api/attendees/7", tt.want)
			if !strings.Contains(got, tt.wantBody) {
				t.Errorf("got %s, want it to contain %s", got, tt.wantBody)
			}
			if n := len(prod.Calls("DeleteParticipant")); n != tt.deletes {
				t.Errorf("%d deletes, want %d", n, tt.deletes)
			}
			// A removal shows without waiting for the attendees to expire.
			send("GET", "/api/attendees", http.StatusOK)
			if want := 1 + tt.deletes; len(dev.Calls("GetParticipants")) != want {
				t.Errorf("read attendees %d times, want %d", len(dev.Calls("GetParticipants")), want)
			}
		})
	}

	setup(t, nil)
	request(t, "DELETE", "/api/attendees/x", "", http.StatusBadRequest, nil)
}

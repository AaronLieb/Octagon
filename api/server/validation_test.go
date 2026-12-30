package server

import (
	"net/http"
	"strings"
	"testing"

	"github.com/AaronLieb/octagon/api/wire"
	"github.com/AaronLieb/octagon/startgg/startggtest"
)

func TestMalformedRequests(t *testing.T) {
	tests := []struct {
		method, path, body string
		mentions           string
	}{
		{"POST", "/api/sets/report", `{`, ""},
		{"POST", "/api/sets/report", `{"entrant1":11,"entrant2":22,"games":[]}`, "setId"},
		{"POST", "/api/sets/report", `{"setId":100,"entrant1":11,"games":[]}`, "entrant2"},
		{"POST", "/api/sets/report", `{"setId":"100","entrant1":11,"entrant2":22}`, ""},
		{"POST", "/api/sets/report", `{"setId":100,"entrant1":11,"entrant2":22,"games":[{"winner":1,"p1Stocks":-1}]}`, "stocks"},
		{"POST", "/api/sets/start", `{}`, "setId"},
		{"POST", "/api/sets/start", `{"setId":100}`, "entrant1"},
		{"POST", "/api/sets/start", `[1]`, ""},
		{"POST", "/api/conflicts", `{`, ""},
		{"POST", "/api/conflicts", `{"priority":1}`, "players"},
		{"POST", "/api/conflicts", `{"players":"Alice","priority":1}`, ""},
		{"POST", "/api/conflicts", `{"players":[{"id":"1","name":"Alice"}],"priority":1}`, "two different players"},
		{"POST", "/api/conflicts", `{"players":[{"id":"1"},{"id":"2"}],"priority":4}`, "Priority"},
		{"PUT", "/api/attendees/event", `{}`, "participantId"},
		{"PUT", "/api/attendees/event", `{"participantId":"7"}`, "event"},
		{"PUT", "/api/attendees/event", `{"participantId":7,"event":"redemption-bracket"}`, ""},
		{"PUT", "/api/attendees/event", `{"participantId":"x","event":"redemption-bracket"}`, "participant ID"},
	}
	for _, tt := range tests {
		t.Run(tt.path+" "+tt.body, func(t *testing.T) {
			fake := setup(t, nil)
			prod := startggtest.InstallProd(t, nil)
			var got wire.Error
			request(t, tt.method, tt.path, tt.body, http.StatusBadRequest, &got)
			if got.Code != wire.CodeBadRequest || !strings.Contains(got.Error, tt.mentions) {
				t.Errorf("got %+v, want code %s and an error that mentions %q", got, wire.CodeBadRequest, tt.mentions)
			}
			for _, op := range []string{"GetReportableSet", "StartSet", "ReportSet"} {
				if n := len(fake.Calls(op)); n != 0 {
					t.Errorf("%d %s calls, want none", n, op)
				}
			}
			if n := len(prod.Calls("GetParticipantRegistration")); n != 0 {
				t.Errorf("%d GetParticipantRegistration calls, want none", n)
			}
		})
	}
}

func TestErrorCodes(t *testing.T) {
	const games = `"games":[{"winner":1},{"winner":1}]`
	tests := []struct {
		name, set, body string
		status          int
		code            wire.ErrorCode
	}{
		{"unknown set", `{"set":null}`, `{"setId":999,"entrant1":11,"entrant2":22,` + games + `}`, http.StatusNotFound, wire.CodeNotFound},
		{"already reported", `{"set":` + setNode(100, 3) + `}`, `{"setId":100,"entrant1":11,"entrant2":22,` + games + `}`, http.StatusConflict, wire.CodeAlreadyReported},
		{"progress of a reported set", `{"set":` + setNode(100, 3) + `}`, `{"setId":100,"entrant1":11,"entrant2":22,"progress":true,"games":[{"winner":1}]}`, http.StatusConflict, wire.CodeAlreadyReported},
		{"players changed", `{"set":` + setNode(100, 2) + `}`, `{"setId":100,"entrant1":11,"entrant2":33,` + games + `}`, http.StatusConflict, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setup(t, handlers{"GetReportableSet": startggtest.JSON(tt.set)})
			var got wire.Error
			request(t, "POST", "/api/sets/report", tt.body, tt.status, &got)
			if got.Code != tt.code || got.Error == "" {
				t.Errorf("got %+v, want code %q", got, tt.code)
			}
		})
	}
}

package stream

import "testing"

func TestAPIBase(t *testing.T) {
	for _, tc := range []struct {
		name, api, port string
		local           bool
		want            string
	}{
		{"OCTAGON_API", "https://to:pw@octagon.beer", "", false, "https://to:pw@octagon.beer"},
		{"local over OCTAGON_API", "https://to:pw@octagon.beer", "", true, "http://localhost:8080"},
		{"local on PORT", "https://to:pw@octagon.beer", "9090", true, "http://localhost:9090"},
		{"no OCTAGON_API", "", "", false, "http://localhost:8080"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("OCTAGON_API", tc.api)
			t.Setenv("PORT", tc.port)
			if got := apiBase(tc.local); got != tc.want {
				t.Errorf("apiBase(%v) = %q, want %q", tc.local, got, tc.want)
			}
		})
	}
}

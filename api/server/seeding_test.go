package server

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"github.com/AaronLieb/octagon/conflicts"
	"github.com/gin-gonic/gin"
	"math"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/AaronLieb/octagon/cache"
	"github.com/AaronLieb/octagon/config"
	"github.com/AaronLieb/octagon/startgg/startggtest"
)

// cacheRatings stores a rating for player IDs 1, 2, 3... so that nothing reaches Firebase.
func cacheRatings(t *testing.T, ratings ...float64) {
	t.Helper()
	for i, r := range ratings {
		value := binary.LittleEndian.AppendUint64(nil, math.Float64bits(r))
		value = binary.LittleEndian.AppendUint64(value, uint64(time.Now().Unix()))
		if err := cache.Set(fmt.Appendf(nil, "rating-%d", i+1), value); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRunSeeding(t *testing.T) {
	// P1 played everyone last week, so one rematch can't be avoided.
	slot := `{"entrant":{"participants":[{"player":{"id":%d,"gamerTag":"P%d"}}]}}`
	set := `{"id":%d,"round":1,"state":3,"displayScore":"2-0","slots":[` + slot + `,` + slot + `]}`
	sets := `{"event":{"sets":{"nodes":[` + fmt.Sprintf(set, 1, 1, 1, 2, 2) + `,` + fmt.Sprintf(set, 2, 1, 1, 3, 3) + `,` + fmt.Sprintf(set, 3, 1, 1, 4, 4) + `]}}}`
	var nodes []string
	for i := 1; i <= 4; i++ {
		nodes = append(nodes, fmt.Sprintf(`{"id":%d,"participants":[{"gamerTag":"P%d","player":{"id":%d}}]}`, 100+i, i, i))
	}
	setup(t, handlers{
		"GetSets":          startggtest.JSON(sets),
		"GetUsersForEvent": startggtest.JSON(`{"event":{"entrants":{"pageInfo":{"totalPages":1},"nodes":[` + strings.Join(nodes, ",") + `]}}}`),
	})
	cacheRatings(t, 50, 40, 30, 20)
	if err := config.SaveBias(config.Bias{PlayerID: "3", SPR: 1, Reason: "sandbagging online"}); err != nil {
		t.Fatal(err)
	}

	var got struct {
		Seeds []struct {
			ID, Name   string
			Rating     float64
			Seed       int
			RatingSeed int
			Bias       *struct {
				SPR    float64
				Reason string
			}
		}
		Unresolved []struct {
			Players []struct{ ID, Name string }
			Reason  string
			Request bool
			Meets   []string
		}
	}
	request(t, "POST", "/api/seed", `{"tournament":"octagon"}`, http.StatusOK, &got)
	if len(got.Seeds) != 4 {
		t.Fatalf("seeds = %+v", got.Seeds)
	}
	for i, s := range got.Seeds {
		if s.Seed != i+1 || s.RatingSeed == 0 {
			t.Errorf("%s: seed %d, rating seed %d", s.Name, s.Seed, s.RatingSeed)
		}
		if (s.Bias != nil) != (s.ID == "3") {
			t.Errorf("%s: bias %+v", s.Name, s.Bias)
		}
		if s.ID == "3" && (s.Bias.SPR != 1 || s.Bias.Reason != "sandbagging online" || s.Rating != 45) {
			t.Errorf("P3 = %+v, want its +1 bias and a rating of 45, between seeds 1 and 2", s)
		}
	}
	if len(got.Unresolved) == 0 {
		t.Fatal("no unresolved conflicts")
	}
	u := got.Unresolved[0]
	if u.Request || len(u.Meets) == 0 || len(u.Players) != 2 || u.Players[0].Name != "P1" || !strings.Contains(u.Reason, "recently played") {
		t.Errorf("unresolved = %+v", u)
	}
}

// A seeding changed by hand is checked against recent matchups and saved
// conflicts. Recent matchups are fetched from start.gg for the first check, not every one.
func TestCheckSeeding(t *testing.T) {
	// Last week, P1 played P4.
	slot := `{"entrant":{"participants":[{"player":{"id":%d,"gamerTag":"P%d"}}]}}`
	set := `{"id":1,"round":1,"state":3,"displayScore":"2-0","slots":[` + fmt.Sprintf(slot, 1, 1) + `,` + fmt.Sprintf(slot, 4, 4) + `]}`
	fake := setup(t, handlers{"GetSets": startggtest.JSON(`{"event":{"sets":{"pageInfo":{"totalPages":1},"nodes":[` + set + `]}}}`)})
	if err := conflicts.SaveConflict(conflicts.Conflict{Priority: 3, Reason: "roommates", Players: []conflicts.Player{{ID: "2"}, {ID: "3"}}}); err != nil {
		t.Fatal(err)
	}

	h := newCheckHandler()
	r := gin.New()
	r.POST("/api/seed/check", h.check)
	check := func(order ...int) []unresolvedConflict {
		t.Helper()
		var players []string
		for _, n := range order {
			players = append(players, fmt.Sprintf(`{"id":"%d","name":"P%d"}`, n, n))
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("POST", "/api/seed/check", strings.NewReader(`{"tournament":"octagon","players":[`+strings.Join(players, ",")+`]}`)))
		if w.Code != http.StatusOK {
			t.Fatalf("check %v = %d: %s", order, w.Code, w.Body)
		}
		var got struct{ Unresolved []unresolvedConflict }
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		return got.Unresolved
	}
	summary := func(list []unresolvedConflict) string {
		var out []string
		for _, u := range list {
			out = append(out, fmt.Sprintf("%s-%s %s %v", u.Players[0].Name, u.Players[1].Name, u.Reason, u.Meets))
		}
		slices.Sort(out)
		return strings.Join(out, "; ")
	}

	// Seeded 1 to 4, P1 meets P4 and P2 meets P3 in the first round.
	fetched := func() int { return len(fake.Calls("GetSets")) }
	if got := summary(check(1, 2, 3, 4)); !strings.Contains(got, "P1-P4") || !strings.Contains(got, "P2-P3 roommates [WR1") {
		t.Errorf("1 2 3 4: %s", got)
	}
	afterFirst := fetched()
	// Swapping P3 and P4 keeps everyone apart until later rounds.
	if got := summary(check(1, 2, 4, 3)); strings.Contains(got, "[WR1") {
		t.Errorf("1 2 4 3: %s", got)
	}
	if n := fetched() - afterFirst; n != 0 {
		t.Errorf("recent sets fetched again %d times for the second check, want none", n)
	}
}

// With the bracket in two pools, players in different pools never meet.
func TestCheckSeedingPools(t *testing.T) {
	pools := `{"event":{"state":"CREATED","phases":[{"id":1,"phaseGroups":{"nodes":[{"id":1,"state":1},{"id":2,"state":1}]}}]}}`
	fake := setup(t, handlers{
		"GetSets":             startggtest.JSON(`{"event":{"sets":{"pageInfo":{"totalPages":1},"nodes":[]}}}`),
		"GetEventPhaseGroups": startggtest.JSON(pools),
	})
	if err := conflicts.SaveConflict(conflicts.Conflict{Priority: 3, Reason: "roommates", Players: []conflicts.Player{{ID: "2"}, {ID: "3"}}}); err != nil {
		t.Fatal(err)
	}
	r := gin.New()
	r.POST("/api/seed/check", newCheckHandler().check)
	check := func(order ...int) string {
		t.Helper()
		var players []string
		for _, n := range order {
			players = append(players, fmt.Sprintf(`{"id":"%d","name":"P%d"}`, n, n))
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("POST", "/api/seed/check", strings.NewReader(`{"tournament":"octagon","players":[`+strings.Join(players, ",")+`]}`)))
		if w.Code != http.StatusOK {
			t.Fatalf("check %v = %d: %s", order, w.Code, w.Body)
		}
		return w.Body.String()
	}
	// Seeds 1, 4, 5, 8 and 2, 3, 6, 7: P2 and P3 meet in the second pool.
	if got := check(1, 2, 3, 4, 5, 6, 7, 8); !strings.Contains(got, "roommates") {
		t.Errorf("P3 3rd: %s", got)
	}
	// Seeded 4th, P3 is in the first pool, apart from P2.
	if got := check(1, 2, 4, 3, 5, 6, 7, 8); strings.Contains(got, "roommates") {
		t.Errorf("P3 4th: %s", got)
	}
	if n := len(fake.Calls("GetEventPhaseGroups")); n != 1 {
		t.Errorf("pools read %d times, want once for both checks", n)
	}
}

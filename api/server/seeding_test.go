package server

import (
	"encoding/binary"
	"fmt"
	"math"
	"net/http"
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
	set := `{"id":%d,"round":1,"displayScore":"2-0","slots":[` + slot + `,` + slot + `]}`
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
	if err := config.SaveBias(config.Bias{PlayerID: "3", Ratio: 1.5, Reason: "sandbagging online"}); err != nil {
		t.Fatal(err)
	}

	var got struct {
		Seeds []struct {
			ID, Name   string
			Rating     float64
			Seed       int
			RatingSeed int
			Bias       *struct {
				Ratio  float64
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
		if s.ID == "3" && (s.Bias.Ratio != 1.5 || s.Bias.Reason != "sandbagging online" || s.Rating != 45) {
			t.Errorf("P3 = %+v, want its 1.5 bias and a rating of 45", s)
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

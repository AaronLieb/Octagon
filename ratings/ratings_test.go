package ratings

import (
	"context"
	"encoding/binary"
	"errors"
	"math"
	"testing"
	"time"

	"github.com/AaronLieb/octagon/cache"
	"github.com/AaronLieb/octagon/config"
	"github.com/AaronLieb/octagon/startgg"
)

func setup(t *testing.T) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	db, err := cache.OpenInMemory()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	stubFetch(t, 0, errors.New("unexpected fetch"))
}

// stubFetch replaces the ratings database and returns a count of requests to it.
func stubFetch(t *testing.T, rating float64, err error) *int {
	t.Helper()
	calls := 0
	original := fetch
	fetch = func(context.Context, startgg.ID) (float64, error) {
		calls++
		return rating, err
	}
	t.Cleanup(func() { fetch = original })
	return &calls
}

// Cached ratings must be served without connecting to Firebase, whichever type
// the player ID arrives as.
func TestGetUsesCache(t *testing.T) {
	setup(t)
	updateCache(float64(1234567), 42.5, time.Now())
	for _, id := range []any{float64(1234567), 1234567, "1234567"} {
		if got, err := Get(context.Background(), id); err != nil || got != 42.5 {
			t.Errorf("Get(%T) = %v, %v; want 42.5", id, got, err)
		}
	}
}

func TestGetAppliesBias(t *testing.T) {
	setup(t)
	updateCache(1, 10, time.Now())
	updateCache(2, 0, time.Now())
	for _, id := range []string{"1", "2"} {
		if err := config.SaveBias(config.Bias{PlayerID: id, Ratio: 1.5}); err != nil {
			t.Fatal(err)
		}
	}
	// Ratings under 1 count as 1, so that a bias can lift an unrated player.
	for id, want := range map[int]float64{1: 15, 2: 1.5} {
		if got, err := Get(context.Background(), id); err != nil || got != want {
			t.Errorf("Get(%d) = %v, %v; want %v", id, got, err, want)
		}
	}
}

func TestMalformedCacheEntryIsIgnored(t *testing.T) {
	setup(t)
	if err := cache.Set([]byte(cacheKey(1)), []byte("bad")); err != nil {
		t.Fatal(err)
	}
	if got, found := checkCache(1); found {
		t.Errorf("got %v from a malformed entry", got)
	}
}

func TestGetFetchesOncePerDay(t *testing.T) {
	setup(t)
	calls := stubFetch(t, 7, nil)
	for range 2 {
		if got, err := Get(context.Background(), 1); err != nil || got != 7 {
			t.Fatalf("got %v, %v; want 7", got, err)
		}
	}
	if *calls != 1 {
		t.Errorf("fetched %d times, want 1", *calls)
	}
}

// Regression: ratings were reused for up to 90 days.
func TestGetRefreshesStaleRatings(t *testing.T) {
	setup(t)
	updateCache(1, 5, time.Now().Add(-maxAge-time.Minute))
	// An entry from before fetch times were stored.
	if err := cache.Set([]byte(cacheKey(2)), binary.LittleEndian.AppendUint64(nil, math.Float64bits(5))); err != nil {
		t.Fatal(err)
	}

	stubFetch(t, 0, errors.New("database is down"))
	for _, id := range []int{1, 2} {
		if got, err := Get(context.Background(), id); err != nil || got != 5 {
			t.Errorf("player %d with the database down = %v, %v; want the last known 5", id, got, err)
		}
	}

	stubFetch(t, 9, nil)
	for _, id := range []int{1, 2} {
		if got, err := Get(context.Background(), id); err != nil || got != 9 {
			t.Errorf("player %d = %v, %v; want the refreshed 9", id, got, err)
		}
	}
}

func TestGetFailsWithNothingCached(t *testing.T) {
	setup(t)
	if got, err := Get(context.Background(), 1); err == nil {
		t.Errorf("got %v, want an error", got)
	}
}

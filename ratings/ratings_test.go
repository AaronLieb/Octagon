package ratings

import (
	"context"
	"testing"

	"github.com/AaronLieb/octagon/cache"
	"github.com/AaronLieb/octagon/config"
)

func setup(t *testing.T) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	db, err := cache.OpenInMemory()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
}

// Cached ratings must be served without connecting to Firebase, whichever type
// the player ID arrives as.
func TestGetUsesCache(t *testing.T) {
	setup(t)
	updateCache(float64(1234567), 42.5)
	for _, id := range []any{float64(1234567), 1234567, "1234567"} {
		if got, err := Get(context.Background(), id); err != nil || got != 42.5 {
			t.Errorf("Get(%T) = %v, %v; want 42.5", id, got, err)
		}
	}
}

func TestGetAppliesBias(t *testing.T) {
	setup(t)
	updateCache(1, 10)
	updateCache(2, 0)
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

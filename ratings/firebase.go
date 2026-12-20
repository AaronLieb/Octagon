// Package ratings handles fetching and caching of SchuStats ratings from firebase
package ratings

import (
	"context"
	"fmt"
	"os"
	"sync"
	"time"

	firebase "firebase.google.com/go/v4"
	"firebase.google.com/go/v4/db"
	"github.com/AaronLieb/octagon/config"
	"github.com/AaronLieb/octagon/startgg"
	"github.com/charmbracelet/log"
	"google.golang.org/api/option"
)

var (
	database *db.Client
	once     sync.Once
)

// Init connects to the ratings database. Only the first call does anything.
func Init(ctx context.Context) {
	once.Do(func() {
		config := &firebase.Config{}
		opt := option.WithAPIKey(os.Getenv("FIREBASE_API_KEY"))
		app, err := firebase.NewApp(ctx, config, opt)
		if err != nil {
			log.Fatalf("error initializing app: %v\n", err)
		}
		database, err = app.DatabaseWithURL(ctx, os.Getenv("FIREBASE_DATABASE_URL"))
		if err != nil {
			log.Fatalf("error initializing db: %v\n", err)
		}
	})
}

// fetch reads a rating from the ratings database. Tests replace it.
var fetch = func(ctx context.Context, userID startgg.ID) (float64, error) {
	Init(ctx)

	var rating float64
	path := fmt.Sprintf("/players/%s/rating", startgg.ToString(userID))
	if err := database.NewRef(path).Get(ctx, &rating); err != nil {
		return 0, err
	}
	return rating, nil
}

// Get returns a player's rating with any configured bias applied. Ratings are
// refreshed daily. If that fails, the last known rating is used.
func Get(ctx context.Context, userID startgg.ID) (float64, error) {
	// Resolve alias to real ID
	userID = config.ResolveAlias(userID)

	cached, found := checkCache(userID)
	if found && cached.fresh() {
		return cached.value, nil
	}

	rating, err := fetch(ctx, userID)
	if err != nil {
		if found {
			log.Warn("couldn't refresh a rating, using the last known one", "player", startgg.ToString(userID), "rating", cached.value, "err", err)
			return cached.value, nil
		}
		return 0, fmt.Errorf("failed to fetch rating for player %s: %w", startgg.ToString(userID), err)
	}
	log.Debug("Fetched rating", "player", userID, "rating", rating)

	updateCache(userID, rating, time.Now())
	return rating, nil
}

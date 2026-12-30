package main

import (
	"os"

	"github.com/AaronLieb/octagon/cache"
	"github.com/AaronLieb/octagon/ratings"
)

// cacheRatings writes every fixture player's rating, 0 for the unrated, to the cache in dir.
func (s *server) cacheRatings(dir string) error {
	if err := os.Setenv("OCTAGON_CACHE", dir); err != nil {
		return err
	}
	db := cache.Open()
	defer func() { _ = db.Close() }()
	for _, t := range s.ts {
		for _, p := range t.people {
			ratings.Remember(p.playerID, p.rating)
		}
	}
	return nil
}

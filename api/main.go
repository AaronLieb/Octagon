// Command api serves the HTTP API used by the web frontend.
package main

import (
	"os"

	"github.com/AaronLieb/octagon/api/server"
	"github.com/AaronLieb/octagon/cache"
	"github.com/AaronLieb/octagon/played"
	"github.com/charmbracelet/log"
	"github.com/joho/godotenv"
)

func main() {
	// .env is optional here: a deployed server may set its environment directly.
	if err := godotenv.Load(); err != nil {
		log.Debug("no .env file loaded", "err", err)
	}

	db := cache.Open()
	defer func() {
		if err := db.Close(); err != nil {
			log.Warn("Couldn't close the cache", "err", err)
		}
	}()

	// What everyone has played, for the stream watcher to tell who is on
	// which side: the Octagons downloaded for the awards not counted yet.
	go func() {
		n, err := played.Import()
		if err != nil {
			log.Warn("Couldn't read the characters played in past Octagons", "err", err)
			return
		}
		log.Info("Counted the characters played in past Octagons", "sets", n)
	}()

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	if err := server.New().Run(":" + port); err != nil {
		log.Error("server stopped", "err", err)
	}
}

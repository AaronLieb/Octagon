// Command api serves the HTTP API used by the web frontend.
package main

import (
	"os"

	"github.com/AaronLieb/octagon/api/server"
	"github.com/AaronLieb/octagon/cache"
	"github.com/charmbracelet/log"
	"github.com/joho/godotenv"
)

func main() {
	// .env is optional here: a deployed server may set its environment directly.
	if err := godotenv.Load(); err != nil {
		log.Debug("no .env file loaded", "err", err)
	}

	db := cache.Open()
	defer db.Close()

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	if err := server.New().Run(":" + port); err != nil {
		log.Error("server stopped", "err", err)
	}
}

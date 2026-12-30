package main

import (
	"context"
	"os"

	"github.com/AaronLieb/octagon/cache"
	"github.com/AaronLieb/octagon/cmd"
	"github.com/AaronLieb/octagon/config"
	"github.com/charmbracelet/log"
)

func main() {
	if len(os.Getenv("DEBUG")) > 0 {
		log.SetLevel(log.DebugLevel)
	}

	log.Default().SetReportTimestamp(false)

	config.Load()

	cmd := cmd.Command()

	// The stream watcher doesn't use the cache, and runs for hours alongside
	// other commands, which couldn't open it while it held it.
	if len(os.Args) < 2 || os.Args[1] != "stream" {
		db := cache.Open()
		defer func() {
			if err := db.Close(); err != nil {
				log.Warn("Couldn't close the cache", "err", err)
			}
		}()
	}

	if err := cmd.Run(context.Background(), os.Args); err != nil {
		log.Fatal(err)
	}
}

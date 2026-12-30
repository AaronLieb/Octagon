// Command fakeserver is a fake start.gg over HTTP, for the end-to-end tests in web/e2e.
// It answers start.gg's public GraphQL API at /gql/alpha and its website API at /api/-/gql and /api/-/rest/,
// from the tournaments in its fixtures, and keeps what is changed. Endpoints under /_fake/ reset it,
// inject failures and delays, and show its calls and sets.
//
// With -ratings, it instead caches every fixture player's rating in that cache directory and exits,
// so that the API under test never asks Firebase.
package main

import (
	"context"
	"flag"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/charmbracelet/log"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:0", "address to listen on")
	fixtures := flag.String("fixtures", "testdata", "directory of tournament fixtures")
	ratingsCache := flag.String("ratings", "", "cache directory to write the players' ratings to")
	flag.Parse()

	s, err := newServer(*fixtures)
	if err != nil {
		log.Fatal("Couldn't load the fixtures", "err", err)
	}
	if *ratingsCache != "" {
		if err := s.cacheRatings(*ratingsCache); err != nil {
			log.Fatal("Couldn't cache the ratings", "err", err)
		}
		return
	}
	l, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", *addr)
	if err != nil {
		log.Fatal("Couldn't listen", "err", err)
	}
	log.Info("Fake start.gg listening", "addr", l.Addr())
	srv := &http.Server{Handler: s, ReadHeaderTimeout: 5 * time.Second}
	if err := srv.Serve(l); err != nil {
		log.Error("Fake start.gg stopped", "err", err)
		os.Exit(1)
	}
}

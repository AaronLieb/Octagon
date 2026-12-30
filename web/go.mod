// This file keeps web/ out of the Go module: `go test ./...` from the repo
// root would otherwise walk into web/node_modules, which has Go packages.
module github.com/AaronLieb/octagon/web

go 1.27.5

#!/usr/bin/env bash
# Everything a change must pass: run it before committing. CI runs the same.
#   scripts/check.sh          all of it
#   scripts/check.sh --fast   formatting, vet and types only (the pre-commit hook)
set -euo pipefail
cd "$(dirname "$0")/.."

GOLANGCI=github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0
GOVULNCHECK=golang.org/x/vuln/cmd/govulncheck@v1.11.0

fast=false
[[ "${1:-}" == "--fast" ]] && fast=true

step() { printf '\n\033[1m== %s\033[0m\n' "$*"; }

step gofmt
unformatted=$(git ls-files -z '*.go' | xargs -0 gofmt -l)
if [[ -n "$unformatted" ]]; then
  echo "Not formatted (run gofmt -w):"; echo "$unformatted"; exit 1
fi

step go vet
go vet ./...

step shellcheck
command -v shellcheck >/dev/null || { echo "Install shellcheck (brew install shellcheck)"; exit 1; }
shellcheck scripts/*.sh start-dev.sh

step tsc
(cd web && npm run --silent typecheck)

if $fast; then exit 0; fi

step golangci-lint
go run "$GOLANGCI" run ./...

step "go test -race, coverage ratchet"
scripts/coverage-ratchet.sh -race -count=1

step govulncheck
go run "$GOVULNCHECK" ./...

step web lint
(cd web && npm run --silent lint)

step web tests
(cd web && CI=true npm test --silent)

step web build
(cd web && npm run --silent build >/dev/null)

printf '\n\033[32mAll checks passed.\033[0m\n'

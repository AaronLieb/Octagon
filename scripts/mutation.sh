#!/usr/bin/env bash
# mutation.sh: mutation-test Go packages with gremlins, to see whether their
# tests notice when the code changes. For occasional use, not CI: a package
# takes minutes.
#
#   scripts/mutation.sh ./results              one package
#   scripts/mutation.sh ./brackets ./conflicts several, in one run
#   scripts/mutation.sh ./results --workers 4  extra flags go to gremlins
#
# Prints every mutant that LIVED (the tests passed with it) with its diff,
# and the efficacy: the percent of covered mutants the tests killed. A lived
# mutant is an assertion missing, or code that does nothing.
# GREMLINS_VERSION picks the version (default: latest). It isn't in go.mod.
set -euo pipefail

cd "$(dirname "$0")/.."
if [ $# -eq 0 ]; then
	sed -n '2,13p' "$0" | sed 's/^# \{0,1\}//'
	exit 2
fi
paths=()
flags=()
for a in "$@"; do
	if [ -d "$a" ]; then
		paths+=("$a")
	else
		flags+=("$a")
	fi
done

exec go run "github.com/go-gremlins/gremlins/cmd/gremlins@${GREMLINS_VERSION:-latest}" unleash \
	--output-statuses lt --output-diff-statuses l \
	--timeout-coefficient 3 \
	${flags[@]+"${flags[@]}"} "${paths[@]}"

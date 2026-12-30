#!/usr/bin/env bash
# coverage-ratchet.sh: fail if any Go package's statement coverage drops more
# than 0.5 points below coverage-baseline.txt.
#
#   scripts/coverage-ratchet.sh            check against the baseline
#   scripts/coverage-ratchet.sh --update   rewrite the baseline from this run
#
# Packages new since the baseline are listed but don't fail the check; run
# with --update to add them. Extra arguments go to `go test` (e.g. -race).
set -euo pipefail

cd "$(dirname "$0")/.."
baseline=coverage-baseline.txt
tolerance=0.5
update=false
args=()
for a in "$@"; do
	case "$a" in
	--update) update=true ;;
	-h | --help)
		sed -n '2,10p' "$0" | sed 's/^# \{0,1\}//'
		exit 0
		;;
	*) args+=("$a") ;;
	esac
done

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

module=$(go list -m)
pkgs=$(go list ./... | grep -v node_modules)
# shellcheck disable=SC2086
if ! go test ${args[@]+"${args[@]}"} -covermode=atomic -coverprofile="$tmp/cover.out" $pkgs >"$tmp/test.log" 2>&1; then
	cat "$tmp/test.log"
	echo "coverage-ratchet: tests failed" >&2
	exit 1
fi

# Per package: statements covered / statements, each block counted once.
# Packages with no statements (or no tests) come out as 0.0.
awk -v module="$module/" '
	NR == 1 { next } # mode: set
	{
		split($1, loc, ":")
		file = loc[1]
		pkg = file
		sub(/\/[^\/]*$/, "", pkg)
		sub("^" module, "", pkg)
		if (pkg == substr(module, 1, length(module) - 1)) pkg = "."
		key = $1
		stmts[key] = $2
		pkgOf[key] = pkg
		if ($3 > 0) hit[key] = 1
	}
	END {
		for (k in stmts) {
			total[pkgOf[k]] += stmts[k]
			if (k in hit) covered[pkgOf[k]] += stmts[k]
		}
		for (p in total) printf "%s %.1f\n", p, (total[p] ? 100 * covered[p] / total[p] : 0)
	}
' "$tmp/cover.out" | LC_ALL=C sort >"$tmp/current.txt"

# Packages without test files have no blocks in the profile: list them at 0.
for p in $pkgs; do
	short=${p#"$module"/}
	[ "$p" = "$module" ] && short=.
	grep -q "^$short " "$tmp/current.txt" || echo "$short 0.0" >>"$tmp/current.txt"
done
LC_ALL=C sort -o "$tmp/current.txt" "$tmp/current.txt"

if $update; then
	{
		echo "# Statement coverage by package, from scripts/coverage-ratchet.sh --update."
		echo "# The check fails if a package drops more than $tolerance points below its line."
		cat "$tmp/current.txt"
	} >"$baseline"
	echo "coverage-ratchet: wrote $baseline"
	cat "$tmp/current.txt"
	exit 0
fi

if [ ! -f "$baseline" ]; then
	echo "coverage-ratchet: no $baseline; run with --update to make one" >&2
	exit 1
fi

awk -v tol="$tolerance" '
	FNR == NR { if ($1 !~ /^#/) base[$1] = $2; next }
	{
		now[$1] = $2
		if (!($1 in base)) { printf "new      %-40s %5.1f%%\n", $1, $2; next }
		diff = $2 - base[$1]
		if (diff < -tol) { printf "DROPPED  %-40s %5.1f%% (baseline %.1f%%)\n", $1, $2, base[$1]; failed = 1 }
		else if (diff > tol) printf "up       %-40s %5.1f%% (baseline %.1f%%)\n", $1, $2, base[$1]
	}
	END {
		for (p in base) if (!(p in now)) printf "gone     %s\n", p
		if (failed) { print "coverage-ratchet: coverage dropped; add tests, or run with --update if the drop is intended"; exit 1 }
		print "coverage-ratchet: ok"
	}
' "$baseline" "$tmp/current.txt"

#!/usr/bin/env bash
# End-to-end tests: the API and the built web app in a browser, against a fake start.gg.
#   scripts/e2e.sh                     all of them
#   scripts/e2e.sh report --headed     arguments go to Playwright
#   E2E_KEEP=1 scripts/e2e.sh          keep the servers' logs and files
set -euo pipefail
cd "$(dirname "$0")/.."

E2E_TMP=$(mktemp -d "${TMPDIR:-/tmp}/octagon-e2e-XXXXXX")
export E2E_TMP

cleanup() {
  if [[ -f "$E2E_TMP/pids" ]]; then
    while read -r pid; do kill "$pid" 2>/dev/null || true; done < "$E2E_TMP/pids"
  fi
  if [[ -n "${E2E_KEEP:-}" ]]; then
    echo "Logs and files kept in $E2E_TMP"
  else
    rm -rf "$E2E_TMP"
  fi
}
trap cleanup EXIT

cd web
npx playwright test "$@"

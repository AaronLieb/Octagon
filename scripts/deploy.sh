#!/usr/bin/env bash
# Deploys main on the production server: run there, or from a laptop with
#   ssh -i ~/.ssh/oracle.pem ubuntu@155.248.212.189 Octagon/scripts/deploy.sh
# It refuses while a stream watcher is running (a restart drops what TOs set
# on the Stream page); --force deploys anyway. If the new build doesn't come
# up, it puts the last one back. scripts/rollback.sh does that by hand.
set -euo pipefail
cd "$(dirname "$0")/.."

force=false
[[ "${1:-}" == "--force" ]] && force=true
port=6001
health="http://localhost:$port/api/health"

if [[ -s "$HOME/.nvm/nvm.sh" ]]; then
  # shellcheck disable=SC1091
  . "$HOME/.nvm/nvm.sh" >/dev/null
fi
# shellcheck disable=SC2016 # JavaScript's template string, not the shell's
node -e 'const [a,b]=process.versions.node.split(".").map(Number); if (a<22||(a===22&&b<22)||a===23||(a===24&&b<15)) {console.error(`Node ${process.versions.node} is too old: the web tests need 22.22 or 24.15 or newer (nvm install 24)`); process.exit(1)}'

if ! $force; then
  # A server without /api/health (older, or down) has no watchers to drop.
  watchers=$(curl -fsS "$health" 2>/dev/null | sed -nE 's/.*"watchers":([0-9]+).*/\1/p' || true)
  if [[ "${watchers:-0}" -gt 0 ]]; then
    echo "A stream watcher is running ($watchers): deploying would drop the Stream page's swaps and break. Run with --force to deploy anyway."
    exit 1
  fi
fi

if [[ -n "$(git status --porcelain --untracked-files=no)" ]]; then
  echo "The server's checkout has local changes: commit or discard them first."; git status --short --untracked-files=no; exit 1
fi
git pull --ff-only
commit=$(git rev-parse HEAD)
echo "Deploying $(git log --oneline -1)"

go test ./...

(
  cd web
  if ! cmp -s package-lock.json node_modules/.deployed-lock 2>/dev/null; then
    npm ci --no-audit --no-fund
    cp package-lock.json node_modules/.deployed-lock
  fi
  CI=true npm test --silent
  rm -rf build.next
  REACT_APP_API_URL=https://octagon.beer npm run --silent build -- --outDir build.next
)
go build -o api.next ./api

sudo_install_unit() {
  if ! cmp -s deploy/octagon.service /etc/systemd/system/octagon.service; then
    sudo install -m 0644 deploy/octagon.service /etc/systemd/system/octagon.service
    sudo systemctl daemon-reload
  fi
}

swap_in() {
  rm -rf web/build.prev
  [[ -d web/build ]] && mv web/build web/build.prev
  mv web/build.next web/build
  [[ -f api.out ]] && mv api.out api.prev
  mv api.next api.out
}

swap_in
sudo_install_unit
sudo systemctl restart octagon

for _ in $(seq 30); do
  if grep -q "\"commit\":\"$commit\"" <<<"$(curl -fsS "$health" 2>/dev/null)"; then
    echo "Deployed $commit."
    exit 0
  fi
  sleep 1
done
echo "The new build didn't answer $health with $commit: rolling back."
scripts/rollback.sh
exit 1

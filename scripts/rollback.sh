#!/usr/bin/env bash
# Puts back the build scripts/deploy.sh replaced, on the production server.
set -euo pipefail
cd "$(dirname "$0")/.."
if [[ ! -f api.prev || ! -d web/build.prev ]]; then
  echo "No earlier build to put back."; exit 1
fi
mv api.out api.failed && mv api.prev api.out && mv api.failed api.prev
mv web/build web/build.failed && mv web/build.prev web/build && mv web/build.failed web/build.prev
sudo systemctl restart octagon
echo "Rolled back: run it again to swap back."

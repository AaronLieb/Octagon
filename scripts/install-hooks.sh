#!/usr/bin/env bash
# Runs scripts/check.sh --fast before each commit.
set -euo pipefail
cd "$(dirname "$0")/.."
hook=.git/hooks/pre-commit
cat > "$hook" <<'HOOK'
#!/usr/bin/env bash
exec scripts/check.sh --fast
HOOK
chmod +x "$hook"
echo "Installed $hook"

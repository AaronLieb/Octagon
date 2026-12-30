#!/bin/bash

# Run from the repo, wherever the script was called from
cd "$(dirname "$0")" || exit 1

# Load the API keys from the same file as the octagon command. Without it, the
# API falls back to .env.
CONFIG="$HOME/.config/octagon/octagonrc"
if [ -f "$CONFIG" ]; then
  set -a
  # shellcheck source=/dev/null
  source "$CONFIG"
  set +a
fi

# Start the Go API server in the background
echo "Starting Go API server..."
go run api/main.go &
API_PID=$!

# Start the React development server
echo "Starting React development server..."
cd web && npm start &
WEB_PID=$!

# Function to cleanup processes on exit
cleanup() {
  echo "Stopping servers..."
  kill $API_PID 2>/dev/null
  kill $WEB_PID 2>/dev/null
  exit
}

# Set trap to cleanup on script exit
trap cleanup SIGINT SIGTERM

echo "Both servers started. Press Ctrl+C to stop."
echo "API: http://localhost:8080"
echo "Web: http://localhost:3000"

# Wait for both processes
wait

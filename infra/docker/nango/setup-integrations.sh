#!/bin/sh
# Register Breno's core integrations in local Nango from the developer-app
# credentials in ./.env (see .env.example). Safe to re-run after any change.
set -eu
here=$(cd "$(dirname "$0")" && pwd)
set -a
. "$here/.env"
set +a
export NANGO_SERVER_URL="${NANGO_SERVER_URL:-http://localhost:3013}"
# The GitHub App key path is relative to this directory.
case "${GITHUB_APP_PRIVATE_KEY_FILE:-}" in
  ""|/*) ;;
  *) GITHUB_APP_PRIVATE_KEY_FILE="$here/$GITHUB_APP_PRIVATE_KEY_FILE" ;;
esac
export GITHUB_APP_PRIVATE_KEY_FILE="${GITHUB_APP_PRIVATE_KEY_FILE:-}"
cd "$here/../../../apps/api"
CGO_ENABLED=0 exec go run ./cmd/nango-setup

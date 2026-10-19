#!/usr/bin/env bash
# Point both Vercel projects at the hosted API, then redeploy them (the
# NEXT_PUBLIC_* values are baked in at build time).
#
#   VERCEL_ORG_ID=team_... VERCEL_PROJECT_ID_WEB=prj_... VERCEL_PROJECT_ID_LANDING=prj_... \
#     ./vercel-env.sh https://api.breno.ng
#
# Needs the Vercel CLI signed in (`npx vercel@64.0.2 login`). Run from anywhere.
#
# Run it in bash (Git Bash on Windows), not PowerShell: the VAR=value prefix is bash syntax.
# On Windows, `vercel build` creates symlinks, which needs Developer Mode (Settings, System,
# For developers) or an Administrator shell, and a session started after turning it on.
# The build also downloads Google Fonts, so it needs a network that reaches fonts.googleapis.com.
set -euo pipefail
API_URL="${1:?usage: vercel-env.sh https://api.example.com}"
API_URL="${API_URL%/}"
: "${VERCEL_ORG_ID:?}" "${VERCEL_PROJECT_ID_WEB:?}" "${VERCEL_PROJECT_ID_LANDING:?}"
# Copy the ids, then drop them from the environment. The CLI reads VERCEL_ORG_ID itself and, when it
# finds it without VERCEL_PROJECT_ID, refuses to run. The ids are given to it through
# .vercel/project.json below instead, one project at a time.
ORG_ID="$VERCEL_ORG_ID"; PROJECT_WEB="$VERCEL_PROJECT_ID_WEB"; PROJECT_LANDING="$VERCEL_PROJECT_ID_LANDING"
unset VERCEL_ORG_ID VERCEL_PROJECT_ID VERCEL_PROJECT_ID_WEB VERCEL_PROJECT_ID_LANDING
APP_URL="${APP_URL:-https://app.breno.ng}"
SITE_URL="${SITE_URL:-https://breno.ng}"
COOKIE_DOMAIN="${COOKIE_DOMAIN:-.breno.ng}"
V="npx vercel@64.0.2"
ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$ROOT"

# A flaky connection should cost a retry, not the whole run.
retry() { # attempts command...
  local n=$1 i; shift
  for i in $(seq 1 "$n"); do
    "$@" && return 0
    echo "  attempt $i of $n failed; retrying in 8s" >&2; sleep 8
  done
  return 1
}

setenv() { # project-id name value
  mkdir -p .vercel; printf '{"orgId":"%s","projectId":"%s"}' "$ORG_ID" "$1" > .vercel/project.json
  # remove and add as one unit, so a failure in between cannot leave the variable missing
  set_one() { $V env rm "$2" production --yes >/dev/null 2>&1 || true; printf '%s' "$3" | $V env add "$2" production >/dev/null; }
  retry 5 set_one "$1" "$2" "$3" || { echo "could not set $2" >&2; exit 1; }
  echo "  $2 set"
}

echo "web (app.breno.ng):"
setenv "$PROJECT_WEB" NEXT_PUBLIC_API_URL "$API_URL"
setenv "$PROJECT_WEB" NEXT_PUBLIC_SITE_URL "$SITE_URL"
setenv "$PROJECT_WEB" COOKIE_DOMAIN "$COOKIE_DOMAIN"
echo "landing (breno.ng):"
setenv "$PROJECT_LANDING" NEXT_PUBLIC_API_URL "$API_URL"
setenv "$PROJECT_LANDING" NEXT_PUBLIC_SITE_URL "$SITE_URL"
setenv "$PROJECT_LANDING" NEXT_PUBLIC_APP_URL "$APP_URL"
setenv "$PROJECT_LANDING" COOKIE_DOMAIN "$COOKIE_DOMAIN"

for pair in "web:$PROJECT_WEB" "landing:$PROJECT_LANDING"; do
  n="${pair%%:*}"; id="${pair##*:}"
  printf '{"orgId":"%s","projectId":"%s"}' "$ORG_ID" "$id" > .vercel/project.json
  echo "deploying $n..."
  retry 4 $V pull --yes --environment=production >/dev/null
  retry 3 $V build --prod >/dev/null
  retry 3 $V deploy --prebuilt --prod | tail -3
done
rm -rf .vercel
echo "done. Check: curl -s https://app.breno.ng/api/billing/packs   (401 until you sign in is correct; 502 means the API is not reachable)"

#!/usr/bin/env bash
# Point both Vercel projects at the hosted API, then redeploy them (the
# NEXT_PUBLIC_* values are baked in at build time).
#
#   VERCEL_ORG_ID=team_... VERCEL_PROJECT_ID_WEB=prj_... VERCEL_PROJECT_ID_LANDING=prj_... \
#     ./vercel-env.sh https://api.breno.ng
#
# Needs the Vercel CLI signed in (`npx vercel@64.0.2 login`). Run from anywhere.
set -euo pipefail
API_URL="${1:?usage: vercel-env.sh https://api.example.com}"
API_URL="${API_URL%/}"
: "${VERCEL_ORG_ID:?}" "${VERCEL_PROJECT_ID_WEB:?}" "${VERCEL_PROJECT_ID_LANDING:?}"
APP_URL="${APP_URL:-https://app.breno.ng}"
SITE_URL="${SITE_URL:-https://breno.ng}"
COOKIE_DOMAIN="${COOKIE_DOMAIN:-.breno.ng}"
V="npx vercel@64.0.2"
ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$ROOT"

setenv() { # project-id name value
  mkdir -p .vercel; printf '{"orgId":"%s","projectId":"%s"}' "$VERCEL_ORG_ID" "$1" > .vercel/project.json
  $V env rm "$2" production --yes >/dev/null 2>&1 || true
  printf '%s' "$3" | $V env add "$2" production >/dev/null
  echo "  $2 set"
}

echo "web (app.breno.ng):"
setenv "$VERCEL_PROJECT_ID_WEB" NEXT_PUBLIC_API_URL "$API_URL"
setenv "$VERCEL_PROJECT_ID_WEB" NEXT_PUBLIC_SITE_URL "$SITE_URL"
setenv "$VERCEL_PROJECT_ID_WEB" COOKIE_DOMAIN "$COOKIE_DOMAIN"
echo "landing (breno.ng):"
setenv "$VERCEL_PROJECT_ID_LANDING" NEXT_PUBLIC_API_URL "$API_URL"
setenv "$VERCEL_PROJECT_ID_LANDING" NEXT_PUBLIC_SITE_URL "$SITE_URL"
setenv "$VERCEL_PROJECT_ID_LANDING" NEXT_PUBLIC_APP_URL "$APP_URL"
setenv "$VERCEL_PROJECT_ID_LANDING" COOKIE_DOMAIN "$COOKIE_DOMAIN"

for pair in "web:$VERCEL_PROJECT_ID_WEB" "landing:$VERCEL_PROJECT_ID_LANDING"; do
  n="${pair%%:*}"; id="${pair##*:}"
  printf '{"orgId":"%s","projectId":"%s"}' "$VERCEL_ORG_ID" "$id" > .vercel/project.json
  echo "deploying $n..."
  $V pull --yes --environment=production >/dev/null
  $V build --prod >/dev/null
  $V deploy --prebuilt --prod | tail -3
done
rm -rf .vercel
echo "done. Check: curl -s https://app.breno.ng/api/billing/packs   (401 until you sign in is correct; 502 means the API is not reachable)"

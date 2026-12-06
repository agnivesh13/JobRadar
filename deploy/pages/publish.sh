#!/bin/sh
# Publishes the public job list to Cloudflare Pages, so students can open it
# while this machine is off (they then see the last snapshot).
#
# Every PAGES_INTERVAL_MIN minutes: `jobradar export` writes the listed jobs
# as JSON next to the static site, and if the content changed since the last
# upload, wrangler uploads it. Only changed files are sent. Cloudflare's free
# plan allows 500 uploads a month; the default 120 minutes is at most 360.
set -eu
: "${CLOUDFLARE_API_TOKEN:?set CLOUDFLARE_API_TOKEN in deploy/.env (see deploy/DEPLOY.md)}"
: "${CLOUDFLARE_ACCOUNT_ID:?set CLOUDFLARE_ACCOUNT_ID in deploy/.env (see deploy/DEPLOY.md)}"
project="${PAGES_PROJECT:-jobradar}"
interval="${PAGES_INTERVAL_MIN:-120}"
[ "$interval" -ge 60 ] || interval=60
export WRANGLER_SEND_METRICS=false

# First run: create the project. Fails harmlessly when it already exists.
wrangler pages project create "$project" --production-branch main >/dev/null 2>&1 || true

work=/tmp/site
last=""
while :; do
  rm -rf "$work"
  cp -r /app/site "$work"
  cp /app/pages/_headers "$work/_headers"
  if hash=$(jobradar export "$work/data"); then
    if [ "$hash" = "$last" ]; then
      echo "pages: no change in the job list"
    elif wrangler pages deploy "$work" --project-name "$project" --branch main --commit-dirty=true; then
      last="$hash"
      echo "pages: published $(ls "$work/data/jobs" | wc -l) jobs"
    else
      echo "pages: upload failed; trying again next round"
    fi
  else
    echo "pages: export failed; trying again next round"
  fi
  sleep $((interval * 60))
done

#!/usr/bin/env bash
# Update the server to the latest main and restart what changed.
# Run on the VM (GitHub Actions runs it over SSH after every push to main).
# Workers finish their current task on restart, and every stage is idempotent,
# so a deploy in the middle of a crawl loses nothing.
set -euo pipefail
cd "$(dirname "$0")/.."

git pull --ff-only
docker compose -f compose.yaml -f deploy/docker-compose.prod.yml up -d --build --remove-orphans
docker image prune -f >/dev/null
docker compose -f compose.yaml -f deploy/docker-compose.prod.yml ps --format 'table {{.Service}}\t{{.Status}}'

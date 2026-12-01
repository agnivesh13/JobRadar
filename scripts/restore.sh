#!/usr/bin/env bash
# Load a pg_dump (-Fc) file into the stack's database, replacing what is there.
#   bash scripts/restore.sh ~/jobradar.dump
# Used once to move the local database to the server, and to recover from a backup.
set -euo pipefail
cd "$(dirname "$0")/.."
dump="${1:?usage: restore.sh <file.dump>}"
[ -f "$dump" ] || { echo "no such file: $dump" >&2; exit 1; }

compose() { docker compose -f compose.yaml -f deploy/docker-compose.prod.yml "$@"; }
compose up -d postgres
until compose exec -T postgres pg_isready -U jobradar -d jobradar >/dev/null 2>&1; do sleep 1; done
# Nothing may write while the tables are replaced.
compose stop api public scheduler fetcher extractor scorer cloudflared 2>/dev/null || true
compose exec -T postgres pg_restore -U jobradar -d jobradar --clean --if-exists --no-owner < "$dump"
echo "restored $dump; starting everything"
compose up -d

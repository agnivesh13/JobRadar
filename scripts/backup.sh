#!/usr/bin/env bash
# Nightly database backup on the server; keeps the last 7 days.
#   crontab -e  ->  30 2 * * * /home/ubuntu/JobRadar/scripts/backup.sh >> /home/ubuntu/jobradar-backups/backup.log 2>&1
# The dump holds the settings table, which holds the resume: the folder is
# readable by its owner only. Never commit or upload a dump.
set -euo pipefail
cd "$(dirname "$0")/.."

dir="${BACKUP_DIR:-$HOME/jobradar-backups}"
mkdir -p "$dir" && chmod 700 "$dir"
out="$dir/jobradar-$(date +%F).dump"
umask 077
docker compose exec -T postgres pg_dump -U jobradar -Fc jobradar > "$out.part"
mv "$out.part" "$out"
find "$dir" -name 'jobradar-*.dump' -mtime +7 -delete
echo "$(date -Is) backup $out $(du -h "$out" | cut -f1)"

#!/bin/sh
# Dump Postgres and uploaded product photos, then drop dumps older than the retention window.
set -eu

retention="${BACKUP_RETENTION_DAYS:-14}"
interval="${BACKUP_INTERVAL_SECONDS:-21600}"
stamp_dir=/backups
mkdir -p "$stamp_dir/db" "$stamp_dir/uploads"

backup_once() {
  stamp=$(date -u +%Y%m%dT%H%M%SZ)
  pg_dump -Fc --no-owner --no-acl -f "$stamp_dir/db/dilionpet-${stamp}.dump"
  tar -C /uploads -czf "$stamp_dir/uploads/uploads-${stamp}.tar.gz" .
  find "$stamp_dir/db" -type f -name '*.dump' -mtime +"$retention" -delete
  find "$stamp_dir/uploads" -type f -name '*.tar.gz' -mtime +"$retention" -delete
  echo "backup ok ${stamp}"
}

backup_once
while true; do
  sleep "$interval"
  backup_once
done

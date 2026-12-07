#!/usr/bin/env bash
# Restores only to a newly created, isolated database. Never overwrites an existing DB.
set -euo pipefail
umask 077
backup=${1:?Supply encrypted custom-format backup}
: "${PGHOST:?Set a loopback PostgreSQL host}"
case "$PGHOST" in localhost|127.0.0.1|::1) ;; *) echo 'Restore drill requires loopback PostgreSQL' >&2; exit 1;; esac
work=$(mktemp -d)
database="simcomtrack_restore_${RANDOM}_$$"
created=false
cleanup() { if $created; then dropdb "$database"; fi; rm -rf "$work"; }
trap cleanup EXIT
gpg --batch --decrypt --output "$work/database.dump" "$backup"
createdb "$database"
created=true
pg_restore --exit-on-error --single-transaction --no-owner --no-acl --dbname "$database" "$work/database.dump"
psql --dbname "$database" --no-psqlrc --set ON_ERROR_STOP=1 --command 'SELECT version FROM schema_migrations ORDER BY version; SELECT count(*) AS users FROM users; SELECT count(*) AS devices FROM devices;'
printf 'Restore drill passed in isolated database %s (removed on exit).\n' "$database"

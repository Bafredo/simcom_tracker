#!/usr/bin/env bash
# Usage: BACKUP_RECIPIENT=<GPG key ID> ./scripts/database-backup.sh /safe/path/backup.dump.gpg
# PostgreSQL credentials come from PGHOST/PGPORT/PGUSER/PGDATABASE/.pgpass.
set -euo pipefail
umask 077
: "${BACKUP_RECIPIENT:?Set a trusted GPG encryption recipient}"
output=${1:?Supply a new encrypted backup path}
if [[ -e "$output" ]]; then echo 'Refusing to overwrite an existing backup' >&2; exit 1; fi
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
pg_dump --format=custom --no-owner --no-acl > "$work/database.dump"
gpg --batch --encrypt --recipient "$BACKUP_RECIPIENT" --output "$work/database.dump.gpg" "$work/database.dump"
# Hard-link creation atomically refuses an existing destination on this filesystem.
target_dir=$(dirname "$output")
staged=$(mktemp "$target_dir/.backup.XXXXXXXX")
trap 'rm -rf "$work"; rm -f "$staged"' EXIT
cat "$work/database.dump.gpg" > "$staged"
ln "$staged" "$output"
sha256sum "$output" > "$output.sha256"
printf 'Encrypted backup created: %s\n' "$output"

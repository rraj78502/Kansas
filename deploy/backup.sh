#!/usr/bin/env bash
# Nightly backup of the database and uploaded photos.
# Keeps the last KEEP_DAYS days in BACKUP_DIR. Run as root (see kansas-backup.timer).
#
# Restore the database:  sudo -u postgres pg_restore --clean --if-exists -d kansas FILE.dump
# Restore photos:        sudo tar -xzf FILE-uploads.tar.gz -C /var/lib/kansas
# Restore documents:     sudo tar -xzf FILE-documents.tar.gz -C /var/lib/kansas
#   (students' passports and statements: keep these archives private; prefer encrypted S3)
set -euo pipefail
umask 077

BACKUP_DIR="${BACKUP_DIR:-/var/backups/kansas}"
KEEP_DAYS="${KEEP_DAYS:-14}"
DB="${DB:-kansas}"
UPLOADS_PARENT="${UPLOADS_PARENT:-/var/lib/kansas}"

stamp="$(date -u +%Y%m%d-%H%M%S)"
mkdir -p "$BACKUP_DIR"
chmod 700 "$BACKUP_DIR"

tmp="$BACKUP_DIR/.kansas-$stamp.dump.partial"
sudo -u postgres pg_dump --format=custom --compress=9 "$DB" > "$tmp"
mv "$tmp" "$BACKUP_DIR/kansas-$stamp.dump"

if [ -d "$UPLOADS_PARENT/uploads" ]; then
  tar -czf "$BACKUP_DIR/kansas-$stamp-uploads.tar.gz" -C "$UPLOADS_PARENT" uploads
fi

if [ -d "$UPLOADS_PARENT/documents" ]; then
  tar -czf "$BACKUP_DIR/kansas-$stamp-documents.tar.gz" -C "$UPLOADS_PARENT" documents
fi

# Optional off-server copy, e.g. BACKUP_S3_URI=s3://my-bucket/kansas (needs the AWS CLI with credentials)
if [ -n "${BACKUP_S3_URI:-}" ]; then
  aws s3 cp "$BACKUP_DIR/kansas-$stamp.dump" "$BACKUP_S3_URI/" --only-show-errors
  [ -f "$BACKUP_DIR/kansas-$stamp-uploads.tar.gz" ] && aws s3 cp "$BACKUP_DIR/kansas-$stamp-uploads.tar.gz" "$BACKUP_S3_URI/" --only-show-errors
  [ -f "$BACKUP_DIR/kansas-$stamp-documents.tar.gz" ] && aws s3 cp "$BACKUP_DIR/kansas-$stamp-documents.tar.gz" "$BACKUP_S3_URI/" --sse AES256 --only-show-errors
fi

find "$BACKUP_DIR" -maxdepth 1 -name 'kansas-*' -mtime +"$KEEP_DAYS" -delete
echo "backup ok: $BACKUP_DIR/kansas-$stamp.dump ($(du -h "$BACKUP_DIR/kansas-$stamp.dump" | cut -f1))"

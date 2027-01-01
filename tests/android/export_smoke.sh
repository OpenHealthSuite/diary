#!/bin/sh
set -eu

ADB="${ADB:-adb}"
DOWNLOAD_DIR="/sdcard/Download"
WORKDIR="$(mktemp -d)"
trap 'rm -rf "$WORKDIR"' EXIT

fail() {
	echo "FAIL: $1" >&2
	exit 1
}

latest_exported() {
	$ADB shell ls -t "$DOWNLOAD_DIR" 2>/dev/null | tr -d '\r' | grep -E "^$1" | head -n 1 || true
}

CSV_NAME="$(latest_exported 'food_logs.*\.csv')"
DB_NAME="$(latest_exported 'diary.*\.sqlite')"
[ -n "$CSV_NAME" ] || fail "no exported CSV found in $DOWNLOAD_DIR - tap 'Download CSV' first"
[ -n "$DB_NAME" ] || fail "no exported database found in $DOWNLOAD_DIR - tap 'Download DB' first"

$ADB pull "$DOWNLOAD_DIR/$CSV_NAME" "$WORKDIR/export.csv" >/dev/null
$ADB pull "$DOWNLOAD_DIR/$DB_NAME" "$WORKDIR/export.sqlite" >/dev/null

HEADER="$(head -n 1 "$WORKDIR/export.csv" | tr -d '\r')"
[ "$HEADER" = "id,name,timeStart,timeEnd,metrics,labels" ] || fail "unexpected CSV header: $HEADER"

command -v sqlite3 >/dev/null 2>&1 || fail "the sqlite3 CLI is required to check the database export"
INTEGRITY="$(sqlite3 "$WORKDIR/export.sqlite" 'PRAGMA integrity_check;')"
[ "$INTEGRITY" = "ok" ] || fail "database integrity check failed: $INTEGRITY"
ROWS="$(sqlite3 "$WORKDIR/export.sqlite" 'SELECT COUNT(*) FROM user_foodlogentry WHERE deleted_at IS NULL;')"

echo "OK: $CSV_NAME and $DB_NAME exported; CSV header matches the webapp format; database integrity ok ($ROWS live log rows)"
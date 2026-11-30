#!/usr/bin/env bash
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
source "$ROOT/scripts/common.sh"

DB="$RUN/library.db"
require sqlite3
[ -f "$DB" ] || fail "${DB#"$ROOT"/} not found, run ./scripts/run.sh first"

if [ "$#" -gt 0 ]; then
  sqlite3 -header -column "$DB" "$*" || fail "query failed"
  exit 0
fi
log "opening ${DB#"$ROOT"/}, try: SELECT * FROM books;  .tables  .quit"
sqlite3 -header -column "$DB"

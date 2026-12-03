#!/usr/bin/env bash
set -euo pipefail
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/common.sh"

require git
build
if [ -t 0 ] && [ -t 1 ]; then
  "$BIN" "$@" || fail "gitdash exited with status $?"
else
  log "no terminal, printing the table once"
  "$BIN" -once "$@" || fail "gitdash exited with status $?"
fi

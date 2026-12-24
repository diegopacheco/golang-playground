#!/usr/bin/env bash
set -euo pipefail
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/common.sh"

if needs_build; then
  build
fi
"$BIN" "$@" || fail "sync-cond-queue-fun exited with an error"

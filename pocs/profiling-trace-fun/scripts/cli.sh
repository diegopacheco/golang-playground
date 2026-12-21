#!/usr/bin/env bash
set -euo pipefail
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/common.sh"

if stale; then
  build
fi
"$BIN" "$@" || fail "profiling-trace-fun exited with an error"

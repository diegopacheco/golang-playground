#!/usr/bin/env bash
set -euo pipefail
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/common.sh"

if stale "$BIN"; then
  build "$BIN" ./cmd/go-generate-fun
fi
"$BIN" "$@" || fail "go-generate-fun exited with an error"

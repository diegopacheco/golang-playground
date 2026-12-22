#!/usr/bin/env bash
set -euo pipefail
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/common.sh"

if needs_build; then
  build
fi
"$BIN" "$@" || fail "singleflight-cache-fun exited with an error"

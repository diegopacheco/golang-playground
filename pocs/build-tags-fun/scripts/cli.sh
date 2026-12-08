#!/usr/bin/env bash
set -euo pipefail
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/common.sh"

target="$BIN"
tags=""
if [ "${EDITION:-free}" = "pro" ]; then
  target="$BIN_PRO"
  tags="pro"
fi
if stale "$target"; then
  build "$target" "$tags"
fi
"$target" "$@" || fail "build-tags-fun exited with an error"

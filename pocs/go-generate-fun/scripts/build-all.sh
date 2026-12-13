#!/usr/bin/env bash
set -euo pipefail
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/common.sh"

build "$BIN" ./cmd/go-generate-fun
build "$GEN" ./cmd/gen
log "built both binaries"

#!/usr/bin/env bash
set -euo pipefail
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/common.sh"

build "$BIN"
build "$BIN_PRO" pro
log "built both editions"

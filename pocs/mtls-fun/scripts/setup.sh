#!/usr/bin/env bash
set -euo pipefail
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/common.sh"

require go
require lsof
log "downloading go modules"
go mod download || fail "go mod download failed"
build
ensure_certs
log "setup done, run: scripts/start-all.sh"

#!/usr/bin/env bash
set -euo pipefail
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/common.sh"

log "setup started"

require temporal
log "$(temporal --version)"

require go
go mod download || fail "go mod download failed"
build
log "built bin/worker and bin/starter"

log "setup done"

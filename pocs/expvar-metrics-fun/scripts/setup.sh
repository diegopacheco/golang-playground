#!/usr/bin/env bash
set -euo pipefail
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/common.sh"

require go
require lsof
require curl
log "downloading go modules"
go mod download || fail "go mod download failed"
"$SCRIPTS/build-all.sh"
log "setup done, run: scripts/start-all.sh"

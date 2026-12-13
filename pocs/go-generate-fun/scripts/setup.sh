#!/usr/bin/env bash
set -euo pipefail
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/common.sh"

require go
log "downloading go modules"
go mod download || fail "go mod download failed"
log "building the stringer tool"
go tool stringer -help >/dev/null 2>&1 || go build -o /dev/null golang.org/x/tools/cmd/stringer || fail "stringer tool is not available"
"$SCRIPTS/build-all.sh"
log "setup done, run: scripts/cli.sh"

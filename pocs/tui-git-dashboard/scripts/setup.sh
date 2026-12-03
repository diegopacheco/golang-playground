#!/usr/bin/env bash
set -euo pipefail
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/common.sh"

require go
require git
log "downloading go modules"
go mod download || fail "go mod download failed"
build
log "creating sample repos in .run/repos"
make_repos
log "setup done, run: scripts/run.sh -root .run/repos"

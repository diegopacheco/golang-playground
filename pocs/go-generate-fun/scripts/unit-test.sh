#!/usr/bin/env bash
set -euo pipefail
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/common.sh"

require go
log "unit tests"
go test -race -count=1 ./... || fail "unit tests failed"

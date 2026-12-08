#!/usr/bin/env bash
set -euo pipefail
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/common.sh"

require go
log "unit tests, free edition"
go test -race -count=1 ./... || fail "free unit tests failed"
log "unit tests, pro edition"
go test -race -count=1 -tags pro ./... || fail "pro unit tests failed"

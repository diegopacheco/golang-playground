#!/usr/bin/env bash
set -euo pipefail
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/common.sh"

require go
log "benchmarks"
go test -run '^$' -bench . -benchmem ./internal/render || fail "benchmarks failed"

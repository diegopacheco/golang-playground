#!/usr/bin/env bash
set -euo pipefail
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/common.sh"

require go
log "benchmarks"
go test -run '^$' -bench . -benchmem -benchtime "${BENCHTIME:-20x}" ./internal/workload || fail "benchmarks failed"

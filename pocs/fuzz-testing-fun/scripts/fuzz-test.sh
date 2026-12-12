#!/usr/bin/env bash
set -euo pipefail
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/common.sh"

require go
log "fuzz tests"
go test -run '^$' -fuzz=FuzzParse -fuzztime=10s ./internal/query || fail "fuzzing found a failing input, see internal/query/testdata/fuzz/FuzzParse"

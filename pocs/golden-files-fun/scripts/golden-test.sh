#!/usr/bin/env bash
set -euo pipefail
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/common.sh"

require go
log "golden file tests"
go test -count=1 -run 'TestReportMatchesGoldenFile' -v . "$@" || fail "golden files differ, run scripts/golden-test.sh -update to accept the new output"

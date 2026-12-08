#!/usr/bin/env bash
set -euo pipefail
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/common.sh"

require go
log "integration tests"
go test -count=1 -timeout 300s -tags integration -v -run 'TestTagsSwap|TestEveryPlatform' . || fail "integration tests failed"

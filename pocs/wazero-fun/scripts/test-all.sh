#!/usr/bin/env bash
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
source "$ROOT/scripts/common.sh"

require go

log "bash syntax"
for script in "$SCRIPTS"/*.sh; do
  bash -n "$script" || fail "syntax error in $script"
done

log "gofmt"
UNFORMATTED="$(gofmt -l .)"
[ -z "$UNFORMATTED" ] || fail "files need gofmt: $UNFORMATTED"

log "go vet host"
go vet ./... || fail "go vet failed"

log "go vet guest"
(cd "$ROOT/guest" && GOOS=wasip1 GOARCH=wasm go vet ./...) || fail "go vet guest failed"

log "committed guest.wasm matches guest/ source"
mkdir -p "$RUN"
"$SCRIPTS/build-guest.sh" "$RUN/guest.wasm" >/dev/null
cmp -s "$RUN/guest.wasm" "$ROOT/internal/guest/guest.wasm" || fail "internal/guest/guest.wasm is stale, run ./scripts/build-guest.sh"

log "unit tests"
go test -race -count=1 -timeout 300s ./... || fail "unit tests failed"

build
log "smoke run without cgo"
"$BIN" -runs 1 -calls 10 >/dev/null || fail "$BIN smoke run failed"

log "all tests passed"

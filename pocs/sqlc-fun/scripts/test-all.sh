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

log "go vet"
go vet ./... || fail "go vet failed"

log "sqlc diff (generated code matches schema and queries)"
go tool sqlc diff || fail "internal/db is stale, run ./scripts/generate.sh"

log "unit tests"
go test -race -count=1 -timeout 300s ./... || fail "unit tests failed"

build
log "smoke run on a fresh database"
rm -rf "$RUN/smoke"
"$BIN" -db "$RUN/smoke/library.db" >/dev/null || fail "$BIN smoke run failed"
"$BIN" -db "$RUN/smoke/library.db" >/dev/null || fail "$BIN second run on the same database failed"

log "all tests passed"

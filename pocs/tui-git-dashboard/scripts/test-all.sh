#!/usr/bin/env bash
set -euo pipefail
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/common.sh"

require go
require git

log "bash syntax"
for script in "$SCRIPTS"/*.sh; do
  bash -n "$script" || fail "syntax error in $script"
done

log "gofmt"
UNFORMATTED="$(gofmt -l main.go internal)" || fail "gofmt could not parse the sources"
[ -z "$UNFORMATTED" ] || fail "files need gofmt: $UNFORMATTED"

log "go vet"
go vet ./... || fail "go vet failed"

log "unit and integration tests"
go test -race -count=1 -timeout 180s ./... || fail "tests failed"

build

log "end to end scan of sample repos"
make_repos
OUT="$("$BIN" -once -root "$RUN/repos")" || fail "gitdash -once failed"
for want in billing-api "↑2 ↓1" "↓4" "local only" "no commits yet" "detached@" legacy-reports "8 repos"; do
  case "$OUT" in
    *"$want"*) ;;
    *) fail "scan output is missing: $want" ;;
  esac
done
if "$BIN" -once -root "$RUN/does-not-exist" >/dev/null 2>&1; then
  fail "a missing root was accepted"
fi

log "all tests passed"

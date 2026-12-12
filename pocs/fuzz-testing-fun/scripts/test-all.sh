#!/usr/bin/env bash
set -euo pipefail
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/common.sh"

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

"$SCRIPTS/unit-test.sh"
"$SCRIPTS/fuzz-test.sh"

log "cli smoke run"
"$SCRIPTS/cli.sh" 'a=1&b=x%26y' >/dev/null || fail "cli smoke run failed"

log "all tests passed"

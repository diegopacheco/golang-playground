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

log "go generate drift check"
BEFORE="$(go_sums)"
go generate ./... || fail "go generate failed"
AFTER="$(go_sums)"
if [ "$BEFORE" != "$AFTER" ]; then
  diff <(printf "%s\n" "$BEFORE") <(printf "%s\n" "$AFTER") >&2 || true
  fail "go generate changed files, commit the regenerated code"
fi

log "go vet"
go vet ./... || fail "go vet failed"

"$SCRIPTS/unit-test.sh"

log "all tests passed"

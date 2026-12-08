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
for tags in "" pro integration; do
  go vet -tags "$tags" ./... || fail "go vet failed for tags [$tags]"
done

"$SCRIPTS/unit-test.sh"
"$SCRIPTS/integration-test.sh"

log "all tests passed"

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
"$SCRIPTS/bench-test.sh"

log "profile smoke run"
SMOKE="$RUN/smoke"
rm -rf "$SMOKE"
"$SCRIPTS/cli.sh" -items 2000 -cpuprofile "$SMOKE/cpu.pprof" -memprofile "$SMOKE/mem.pprof" -trace "$SMOKE/trace.out" >/dev/null
for f in cpu.pprof mem.pprof trace.out; do
  [ -s "$SMOKE/$f" ] || fail "$SMOKE/$f was not written"
done
go tool pprof -top "$BIN" "$SMOKE/cpu.pprof" >/dev/null 2>&1 || fail "go tool pprof cannot read the cpu profile"

log "all tests passed"

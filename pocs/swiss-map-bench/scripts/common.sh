#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SCRIPTS="$ROOT/scripts"
RUN="$ROOT/.run"
BIN="$ROOT/bin/benchsum"
cd "$ROOT"

log() {
  printf "%s\n" "$*"
}

fail() {
  printf "ERROR: %s\n" "$*" >&2
  exit 1
}

require() {
  command -v "$1" >/dev/null 2>&1 || fail "$1 is required but not installed"
}

build() {
  require go
  log "building ${BIN#"$ROOT"/}"
  mkdir -p "$(dirname "$BIN")"
  go build -trimpath -o "$BIN" ./cmd/benchsum || fail "go build failed"
}

bench() {
  local out
  out="$1"
  shift
  mkdir -p "$RUN"
  go test -run '^$' -bench '^BenchmarkMaps$' -count=1 -timeout 30m ./internal/bench "$@" >"$out" ||
    fail "benchmarks failed, see ${out#"$ROOT"/}"
  "$BIN" <"$out" || fail "benchsum could not summarize ${out#"$ROOT"/}"
}

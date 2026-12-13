#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SCRIPTS="$ROOT/scripts"
BIN="$ROOT/bin/go-generate-fun"
GEN="$ROOT/bin/gen"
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
  log "building ${1#"$ROOT"/}"
  mkdir -p "$(dirname "$1")"
  go build -trimpath -o "$1" "$2" || fail "go build $2 failed"
}

stale() {
  [ ! -x "$1" ] || [ -n "$(find . -name '*.go' -newer "$1" | head -1)" ] || [ go.mod -nt "$1" ]
}

go_sums() {
  find . -name '*.go' -not -path './bin/*' | sort | xargs shasum
}

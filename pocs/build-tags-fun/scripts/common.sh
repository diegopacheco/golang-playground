#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SCRIPTS="$ROOT/scripts"
BIN="$ROOT/bin/build-tags-fun"
BIN_PRO="$ROOT/bin/build-tags-fun-pro"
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
  local out tags
  out="$1"
  tags="${2:-}"
  require go
  log "building ${out#"$ROOT"/} tags=[${tags}]"
  mkdir -p "$(dirname "$out")"
  go build -trimpath -tags "$tags" -o "$out" . || fail "go build failed for tags [$tags]"
}

stale() {
  [ ! -x "$1" ] || [ -n "$(find . -name '*.go' -newer "$1" | head -1)" ] || [ go.mod -nt "$1" ]
}

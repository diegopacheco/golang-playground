#!/usr/bin/env bash
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
source "$ROOT/scripts/common.sh"

OUT="${1:-$ROOT/internal/guest/guest.wasm}"
case "$OUT" in
  /*) ;;
  *) OUT="$ROOT/$OUT" ;;
esac

require go
log "building ${OUT#"$ROOT"/} from guest/ with GOOS=wasip1 GOARCH=wasm"
(cd "$ROOT/guest" && GOOS=wasip1 GOARCH=wasm go build -trimpath -buildvcs=false -buildmode=c-shared -o "$OUT" .) || fail "guest build failed"

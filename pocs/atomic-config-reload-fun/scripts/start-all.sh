#!/usr/bin/env bash
set -euo pipefail
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/common.sh"

if [ ! -x "$BIN" ] || [ -n "$(find . -name '*.go' -newer "$BIN" -print -quit)" ]; then
  build
fi

PORT="$(service_port api)"
start_bg api "$BIN" -port "$PORT" -config .run/config.json
wait_port_up "$PORT" 60 || fail "api did not open port $PORT, see $LOGS/api.log"

"$SCRIPTS/status.sh"

log "links"
printf "%-6s %s\n" api "$(service_url api)/config"
log "edit .run/config.json to hot reload it"

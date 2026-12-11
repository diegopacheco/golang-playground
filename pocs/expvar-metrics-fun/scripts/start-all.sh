#!/usr/bin/env bash
set -euo pipefail
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/common.sh"

require lsof
port="$(service_port api)"
if stale; then
  build
fi
if port_up "$port" && [ ! -f "$RUN/api.pid" ]; then
  fail "port $port is taken by pid $(port_pid "$port"), not by this app"
fi
start_bg api "$BIN" -port "$port"
wait_port_up "$port" 60 || fail "api did not open port $port, see $LOGS/api.log"
log "api up on $(service_url api)"

"$SCRIPTS/status.sh"

log "links"
printf "%-14s %s\n" "orders" "$(service_url api)/orders"
printf "%-14s %s\n" "metrics" "$(service_url api)/debug/vars"

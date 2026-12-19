#!/usr/bin/env bash
set -euo pipefail
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/common.sh"

ensure_built
seed
port="$(service_port server)"
start_bg server "$BIN/os-root-fun" -addr ":$port" -dir .run/www
wait_port_up "$port" 60 || fail "server did not open port $port, see $LOGS/server.log"

"$SCRIPTS/status.sh"
log "safe  $(service_url server)/safe?file=hello.txt"
log "naive $(service_url server)/naive?file=hello.txt"

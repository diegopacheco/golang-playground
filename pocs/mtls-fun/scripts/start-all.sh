#!/usr/bin/env bash
set -euo pipefail
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/common.sh"

ensure_certs
port="$(service_port server)"
start_bg server "$BIN/server" -addr ":$port" -certs "$RUN/certs"
wait_port_up "$port" 60 || fail "server did not open port $port, see $LOGS/server.log"

"$SCRIPTS/status.sh"
log "server up on $(service_url server)/hello"
log "try: scripts/cli.sh -identity client"

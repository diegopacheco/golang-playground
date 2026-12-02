#!/usr/bin/env bash
set -euo pipefail
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/common.sh"

log "starting"

require temporal
start_bg temporal "$ROOT" temporal server start-dev \
  --port "$(service_port temporal)" \
  --ui-port "$(service_port temporalui)" \
  --db-filename "$RUN/temporal.db" \
  --log-level warn
for name in temporal temporalui; do
  port="$(service_port "$name")"
  wait_port_up "$port" 60 || fail "$name did not open port $port, see .run/logs/temporal.log"
  log "$name up on $(service_url "$name")"
done

build
start_bg worker "$ROOT" env TEMPORAL_ADDRESS="$(temporal_address)" TEMPORAL_NAMESPACE="$NAMESPACE" "$BIN/worker"
wait_log "$LOGS/worker.log" "Started Worker" 60 || fail "worker did not start polling, see .run/logs/worker.log"
log "worker polling task queue trip-saga"

"$SCRIPTS/status.sh"

log "links"
for name in $(service_names); do
  printf "%-12s %s\n" "$name" "$(service_url "$name")"
done
printf "%-12s %s\n" workflows "$(service_url temporalui)/namespaces/$NAMESPACE/workflows"

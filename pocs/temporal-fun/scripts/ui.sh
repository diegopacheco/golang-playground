#!/usr/bin/env bash
set -euo pipefail
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/common.sh"

port="$(service_port temporalui)"
[ -n "$port" ] || fail "temporalui is not declared in scripts/ports.env"
port_up "$port" || fail "temporal ui is not running on $port, run ./scripts/start-all.sh first"

url="$(service_url temporalui)/namespaces/$NAMESPACE/workflows"
log "opening $url"
open_url "$url"

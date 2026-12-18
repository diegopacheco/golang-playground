#!/usr/bin/env bash
set -euo pipefail
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/common.sh"

ensure_certs
"$BIN/client" -url "$(service_url server)" -certs "$RUN/certs" "$@"

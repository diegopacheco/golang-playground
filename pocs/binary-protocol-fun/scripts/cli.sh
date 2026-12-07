#!/usr/bin/env bash
set -euo pipefail
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/common.sh"

ensure_built
"$BIN/client" -addr "localhost:$(service_port server)" "$@"

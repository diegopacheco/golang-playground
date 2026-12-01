#!/usr/bin/env bash
set -euo pipefail
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/common.sh"

SIZES="${SIZES:-8,1024,65536,1048576}"
BENCHTIME="${BENCHTIME:-200ms}"

build
log "benchmarking sizes $SIZES with benchtime $BENCHTIME"
bench "$RUN/bench.txt" -benchtime "$BENCHTIME" -args -sizes "$SIZES"
log "raw output: .run/bench.txt"

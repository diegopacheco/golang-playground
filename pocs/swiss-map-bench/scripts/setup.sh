#!/usr/bin/env bash
set -euo pipefail
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/common.sh"

require go
log "go version: $(go env GOVERSION)"
build
if probe="$(GOEXPERIMENT=noswissmap go build -o /dev/null ./cmd/benchsum 2>&1)"; then
  log "GOEXPERIMENT=noswissmap is supported by this toolchain"
else
  log "GOEXPERIMENT=noswissmap is not supported by this toolchain: $probe"
fi
log "setup done, run: ./scripts/run.sh"

#!/usr/bin/env bash
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
source "$ROOT/scripts/common.sh"

require go
log "go tool sqlc generate (sqlc pinned by the tool directive in go.mod)"
go tool sqlc generate || fail "sqlc generate failed"
log "generated internal/db"

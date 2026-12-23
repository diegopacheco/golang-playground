#!/usr/bin/env bash
set -euo pipefail
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/common.sh"

url="$(service_url server)/"
port_up "$(service_port server)" || fail "server is down, run scripts/start-all.sh first"
if command -v open >/dev/null 2>&1; then
  open "$url"
elif command -v xdg-open >/dev/null 2>&1; then
  xdg-open "$url"
else
  fail "no browser opener found, open $url manually"
fi

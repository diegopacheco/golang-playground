#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SCRIPTS="$ROOT/scripts"
RUN="$ROOT/.run"
BIN="$ROOT/bin/gitdash"
cd "$ROOT"

log() {
  printf "%s\n" "$*"
}

fail() {
  printf "ERROR: %s\n" "$*" >&2
  exit 1
}

require() {
  command -v "$1" >/dev/null 2>&1 || fail "$1 is required but not installed"
}

build() {
  require go
  log "building ${BIN#"$ROOT"/}"
  mkdir -p "$(dirname "$BIN")"
  go build -trimpath -o "$BIN" . || fail "go build failed"
}

isolate_git() {
  export GIT_CONFIG_GLOBAL=/dev/null
  export GIT_CONFIG_NOSYSTEM=1
  export GIT_AUTHOR_NAME=dev
  export GIT_AUTHOR_EMAIL=dev@localhost
  export GIT_COMMITTER_NAME=dev
  export GIT_COMMITTER_EMAIL=dev@localhost
}

g() {
  git -C "$1" "${@:2}" >/dev/null 2>&1 || fail "git ${*:2} failed in ${1#"$ROOT"/}"
}

commit_ago() {
  local repo="$1" file="$2" msg="$3" secs="$4" stamp
  stamp="$(($(date +%s) - secs)) +0000"
  printf "%s\n" "$msg" >>"$repo/$file"
  g "$repo" add "$file"
  GIT_AUTHOR_DATE="$stamp" GIT_COMMITTER_DATE="$stamp" g "$repo" commit -q -m "$msg"
}

clone_with_remote() {
  local name="$1" remote="$REMOTES/$1.git"
  g "$REMOTES" init -q --bare -b main "$remote"
  g "$REPOS" clone -q "$remote" "$REPOS/$name"
}

push_from_peer() {
  local name="$1" peer="$REMOTES/$1-peer" n="$2" i=1
  g "$REMOTES" clone -q "$REMOTES/$name.git" "$peer"
  while [ "$i" -le "$n" ]; do
    commit_ago "$peer" "peer.txt" "teammate change $i" $((3600 * (n - i + 1)))
    i=$((i + 1))
  done
  g "$peer" push -q
  g "$REPOS/$name" fetch -q
}

make_repos() {
  require git
  isolate_git
  REPOS="$RUN/repos"
  REMOTES="$RUN/remotes"
  rm -rf "$REPOS" "$REMOTES"
  mkdir -p "$REPOS" "$REMOTES"

  clone_with_remote billing-api
  commit_ago "$REPOS/billing-api" README.md "initial billing service" 864000
  g "$REPOS/billing-api" push -q -u origin main
  push_from_peer billing-api 1
  commit_ago "$REPOS/billing-api" invoice.go "add invoice totals" 10800
  commit_ago "$REPOS/billing-api" invoice.go "fix rounding on invoice totals" 7200
  printf "draft\n" >"$REPOS/billing-api/notes.md"
  printf "edit\n" >>"$REPOS/billing-api/README.md"
  printf "tmp\n" >"$REPOS/billing-api/scratch.txt"

  clone_with_remote payments-gateway
  commit_ago "$REPOS/payments-gateway" README.md "initial gateway" 2592000
  g "$REPOS/payments-gateway" push -q -u origin main
  push_from_peer payments-gateway 4

  clone_with_remote inventory-worker
  commit_ago "$REPOS/inventory-worker" README.md "nightly stock sync job" 1814400
  g "$REPOS/inventory-worker" push -q -u origin main

  clone_with_remote web-frontend
  commit_ago "$REPOS/web-frontend" README.md "initial frontend" 172800
  g "$REPOS/web-frontend" push -q -u origin main
  commit_ago "$REPOS/web-frontend" app.ts "dark mode toggle in settings" 600

  mkdir -p "$REPOS/notification-hub"
  g "$REPOS/notification-hub" init -q -b develop
  commit_ago "$REPOS/notification-hub" README.md "email and sms fan out" 13132800
  printf "wip\n" >"$REPOS/notification-hub/push.go"

  mkdir -p "$REPOS/team/search-indexer"
  g "$REPOS/team/search-indexer" init -q -b main
  commit_ago "$REPOS/team/search-indexer" README.md "index rebuild v1" 40000000
  commit_ago "$REPOS/team/search-indexer" README.md "index rebuild v2" 35000000
  g "$REPOS/team/search-indexer" checkout -q --detach HEAD~1

  mkdir -p "$REPOS/alpha-service"
  g "$REPOS/alpha-service" init -q -b main
  printf "package main\n" >"$REPOS/alpha-service/main.go"

  mkdir -p "$REPOS/legacy-reports"
  printf "gitdir: missing\n" >"$REPOS/legacy-reports/.git"

  mkdir -p "$REPOS/docs-site-notes"
}

screenshot() {
  local page="$1" out="$2" size
  size="$(grep -o 'data-size="[0-9]*,[0-9]*"' "$page" | head -1 | tr -dc '0-9,')"
  [ -n "$size" ] || fail "no data-size in $page"
  npx -y playwright screenshot --browser chromium --viewport-size "$size" "file://$page" "$out" >/dev/null ||
    fail "playwright could not screenshot $page"
}

render_svg() {
  local svg="$1" out="$2" w h
  w="$(grep -o 'width="[0-9]*"' "$svg" | head -1 | tr -dc '0-9')"
  h="$(grep -o 'height="[0-9]*"' "$svg" | head -1 | tr -dc '0-9')"
  [ -n "$w" ] && [ -n "$h" ] || fail "no width or height in $svg"
  npx -y playwright screenshot --browser chromium --wait-for-timeout 1500 --viewport-size "$w,$h" "file://$svg" "$out" >/dev/null ||
    fail "playwright could not render $svg"
}

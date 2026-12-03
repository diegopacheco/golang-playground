<p align="center"><img src="assets/logo.png" width="620" alt="gitdash"></p>

# tui-git-dashboard

`gitdash` is a [Bubble Tea](https://github.com/charmbracelet/bubbletea) terminal dashboard that finds every git repository under a folder and shows, per repo: current branch, number of dirty entries, ahead/behind its upstream, the last commit subject and how long ago it was made. Rows can be sorted by name, dirty count, ahead, behind or age, refreshed with one key, and the same table can be printed once for scripts.

## How it Works

1. `main.go` resolves `-root` (default the current folder) and builds a `Loader` that runs discovery plus scan with a `-timeout`.
2. `internal/discover` walks the tree with `filepath.WalkDir` up to `-depth` levels, records a folder when it has a `.git` dir or file and does not descend into it (no nested repos, hidden folders skipped).
3. `internal/scan` inspects the repos with a bounded worker pool of `-workers` goroutines; the feeder stops on `ctx.Done()`, workers drain and exit, results keep the discovery order.
4. `internal/git` runs `git status --porcelain=v2 --branch` (branch, upstream, `+ahead -behind`, one line per dirty entry) and `git log -1 --format=%ct%x1f%s` through a small `Runner` interface backed by `exec.CommandContext`.
5. `internal/dashboard` is the Bubble Tea model: the load runs as a `tea.Cmd`, `loadedMsg` fills the rows, keys change sort or cursor, and a lipgloss table renders a window of rows that follows the cursor.
6. A repo that fails, such as one with a broken `.git` file, becomes a red error row instead of failing the whole scan.
7. `-once` renders one frame to stdout; `-capture DIR` drives the model through every screen and writes them as HTML for `scripts/printscreens.sh`.

## Architecture

![gitdash architecture](assets/architecture.png)

The [SVG source](assets/architecture.svg) uses the Caveat font, a wobble filter, pastel boxes and solid arrows.

## Features

- Recursive discovery with depth limit, worktree `.git` files supported, nested repos and hidden folders skipped.
- Branch, detached HEAD (`detached@<sha>`), dirty count, ahead/behind, `local only` when there is no upstream, `no commits yet` for empty repos.
- Last commit subject and relative age (`10m ago`, `2h ago`, `3w ago`, `1y ago`).
- Header totals: repos, dirty repos, repos behind upstream, scan duration.
- Sort by name, dirty, ahead, behind or age; the same key twice flips the order.
- Refresh while keeping the old rows on screen; refresh is ignored while a scan is running.
- Cursor with scrolling for long lists.
- Concurrent scan with a bounded worker pool and a scan timeout, cancelled by ctrl+c.
- `-once` mode for scripts and pipes.

## Stack

- Go 1.26
- [charm.land/bubbletea/v2](https://github.com/charmbracelet/bubbletea) v2.1.2
- [charm.land/lipgloss/v2](https://github.com/charmbracelet/lipgloss) v2.1.1 (styles and `lipgloss/table`)
- The `git` binary
- Playwright through `npx`, only to turn captured HTML into PNGs

`bubbles/table` was not used: its cells are plain strings, while `lipgloss/table` takes a per-cell `StyleFunc`, which is what colors dirty counts and sync state.

## Contracts

| Flag | Default | Meaning |
|------|---------|---------|
| `-root` | `.` | folder to scan |
| `-depth` | `3` | folder levels below root to search |
| `-workers` | `8` | max concurrent git processes |
| `-timeout` | `30s` | max time for one full scan |
| `-once` | `false` | print the table once and exit, no TUI |
| `-capture` | empty | write every screen as HTML into this folder and exit |

| Key | Action |
|-----|--------|
| `r` | refresh (ignored while scanning) |
| `n` | sort by name |
| `d` | sort by dirty count |
| `a` | sort by ahead |
| `b` | sort by behind |
| `t` | sort by last commit age |
| same sort key again | flip direction |
| `up`/`k`, `down`/`j` | move the cursor |
| `g`/`home`, `G`/`end` | first / last row |
| `q`, `esc`, `ctrl+c` | quit |

Git commands used: `git -C <repo> status --porcelain=v2 --branch` and `git -C <repo> log -1 --format=%ct%x1f%s`, with `GIT_OPTIONAL_LOCKS=0` so the dashboard never takes the index lock away from your own git commands.

## Key data structures and design decisions

- `git.Status{Branch, Detached, Dirty, Upstream, Ahead, Behind, HasCommits, Subject, CommitTime}` is the parsed row; `ParseStatus` and `ParseLog` are pure functions with table tests.
- `git.Runner` is the only seam to the git binary; unit tests use a fake runner, `integration_test.go` creates real temp repos (bare remote, two clones, diverged history, empty repo, detached HEAD, plain folder, cancelled context).
- `scan.Inspector` is defined by the consumer (`internal/scan`), so the pool is tested with a fake that measures peak concurrency and cancellation.
- `scan.Repo{Path, Status, Err}` keeps per-repo errors so one broken repo does not hide the others.
- `dashboard.Loader func(ctx) ([]scan.Repo, error)` decouples the model from discovery and git, so the model is tested with static data.
- `Sort` is stable and always breaks ties by name, so rows do not jump between refreshes.
- The unit separator `%x1f` in the log format keeps subjects with spaces or colons intact.
- `GIT_CONFIG_GLOBAL=/dev/null` and fixed author values isolate tests and sample repos from the machine's git config.

## How to run and test

```bash
scripts/setup.sh
scripts/run.sh
scripts/run.sh -root .run/repos
scripts/run.sh -root .run/repos -once
scripts/test-all.sh
scripts/printscreens.sh
```

`scripts/setup.sh` also creates sample repos in `.run/repos` (alpha-service, billing-api, inventory-worker, legacy-reports, notification-hub, payments-gateway, team/search-indexer, web-frontend) with remotes in `.run/remotes`. Without a terminal `scripts/run.sh` falls back to `-once`. `scripts/test-all.sh` checks bash syntax, gofmt, go vet, runs `go test -race` (unit and integration), builds, scans the sample repos end to end and checks that a missing root fails.

## Printscreens

All screens come from the sample repos created by the scripts, never from real projects.

### 1. Scanning

![Scanning](printscreens/01-scanning.png)

The first frame while the initial scan runs in a `tea.Cmd`.

### 2. Sorted by name

![Sorted by name](printscreens/02-by-name.png)

Default view: every state at once. `billing-api` is 2 ahead and 1 behind with 3 dirty entries, `payments-gateway` is 4 behind, `alpha-service` has no commits, `notification-hub` has no upstream, `team/search-indexer` is on a detached HEAD and `legacy-reports` has a broken `.git` file shown as an error row.

### 3. Sorted by dirty

![Sorted by dirty](printscreens/03-by-dirty.png)

`d` puts repos with the most uncommitted entries first.

### 4. Sorted by behind

![Sorted by behind](printscreens/04-by-behind.png)

`b` puts the repos that need a pull first.

### 5. Sorted by age with the cursor moved

![Sorted by age](printscreens/05-by-age.png)

`t` lists the most recently touched repos first; the highlighted row follows `down`.

### 6. Age flipped

![Age flipped](printscreens/06-age-flipped.png)

Pressing `t` again flips the order: repos without commits and stale repos come first.

### 7. Refreshing

![Refreshing](printscreens/07-refreshing.png)

`r` starts a new scan; the old rows stay visible and the header shows the scanning state.

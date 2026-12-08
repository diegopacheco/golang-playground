<p align="center"><img src="assets/logo.png" width="620" alt="build-tags-fun"></p>

`build-tags-fun` is a CLI that shows how `//go:build` constraints pick which files go into a binary. The same source builds a free and a pro edition, picks a platform file per OS, and keeps slow integration tests out of the normal `go test` run. Standard library only.

## How it Works?

- `internal/platform` has three files with the same functions. Go picks `info_darwin.go` or `info_linux.go` from the file name suffix, and `info_other.go` from its `//go:build !darwin && !linux` line. Exactly one is compiled for any `GOOS`.
- `internal/edition/edition.go` holds the shared `Plan` type. `features_free.go` (`//go:build !pro`) and `features_pro.go` (`//go:build pro`) both define `Current() Plan`. `go build -tags pro` swaps one for the other.
- `main.go` never checks the edition at run time. It calls `edition.Current()` and `platform.Name()` and prints what it got.
- `integration_test.go` has `//go:build integration`. Plain `go test` does not even compile it. With `-tags integration` it builds both editions into a temp dir, runs them, and cross compiles for 4 `GOOS` values.
- `features_free_test.go` and `features_pro_test.go` carry the same tags as the code they test, so each edition has its own tests.

## Architecture

![build-tags-fun architecture](assets/architecture.png)

The [SVG source](assets/architecture.svg) uses the Caveat font, a wobble filter, pastel boxes and solid arrows.

## Features

- **Platform files:** file name suffixes (`_darwin`, `_linux`) plus a `!darwin && !linux` fallback, so every OS compiles.
- **Feature tag `pro`:** two files define the same function; the tag decides which one is in the binary. Pro code is not in the free binary at all.
- **Integration tag:** slow tests (go build, cross compiles) only run with `-tags integration`.
- **Tests per variant:** `scripts/unit-test.sh` runs the suite twice, without and with `-tags pro`.

## Stack

- **Go 1.26:** `//go:build` constraint lines and file name OS suffixes.
- **Go standard library only:** `flag`, `os/exec` (integration tests), `slices`, `path/filepath`.

## Contracts

`build-tags-fun` is a CLI. It prints to stdout and exits non-zero on error.

| Flag | Default | What it does |
|---|---|---|
| `-projects` | `5` | projects to try to create; the free edition allows 3 |

Build variants:

| Command | Binary | Edition |
|---|---|---|
| `go build .` | `bin/build-tags-fun` | free |
| `go build -tags pro .` | `bin/build-tags-fun-pro` | pro |
| `GOOS=linux go build .` | cross compiled | uses `info_linux.go` |

Output: `platform`, `config` (shown relative to `~`), `edition`, `features` and `projects: N requested, M allowed`.

## Key data structures and design decisions

- **`Plan{Name, Limit, Features}` lives in an untagged file:** only the constructor `Current()` is tagged. Both editions share `Allowed` and `Has`, so tagged files stay tiny and cannot drift.
- **`Unlimited = math.MaxInt`:** `Allowed` is `min(requested, Limit)` with no special case for pro.
- **`info_darwin.go` and `info_linux.go` have no `//go:build` line:** the file name suffix is already a constraint. Only the fallback file needs an explicit line.
- **`ConfigDir(home)` takes the home dir as a parameter:** tests pass a fake home, and `main.go` prints the path relative to `~` so no username shows up.
- **The integration test builds real binaries:** a unit test can only see the edition it was compiled with; building both proves the tag really changes the binary.

## How to run

```bash
scripts/setup.sh
scripts/cli.sh -projects 10
EDITION=pro scripts/cli.sh -projects 10
```

## Tests

```bash
scripts/test-all.sh
```

It runs `bash -n` on every script, `gofmt`, `go vet` for the tag sets `""`, `pro` and `integration`, then `unit-test.sh` and `integration-test.sh`. The tests check that:

- the compiled `info_*.go` file matches `runtime.GOOS`, so a wrong constraint is caught;
- the free build has a limit of 3 and none of the pro features, so pro code never leaks into the free binary;
- the pro build has no cap and all three features;
- `Allowed` caps at the limit and `Unlimited` never caps;
- the free and pro binaries print different editions and limits;
- the free and pro editions both compile for darwin, linux, windows and freebsd;
- the CLI output never contains the real home dir.

## Results

`scripts/cli.sh -projects 10`:

```
platform: macOS (darwin/arm64)
config:   ~/Library/Application Support/build-tags-fun
edition:  free
features: export-csv
projects: 10 requested, 3 allowed
```

`EDITION=pro scripts/cli.sh -projects 10`:

```
platform: macOS (darwin/arm64)
config:   ~/Library/Application Support/build-tags-fun
edition:  pro
features: export-csv, export-json, audit-log
projects: 10 requested, 10 allowed
```

`go test -list . .` without the tag lists only `TestRunReportsTheCompiledEdition` and `TestRunRejectsNegativeProjects`. With `-tags integration` (`scripts/integration-test.sh`):

```
=== RUN   TestTagsSwapTheEditionInTheBinary
=== RUN   TestTagsSwapTheEditionInTheBinary/free_build_caps_projects_at_3
=== RUN   TestTagsSwapTheEditionInTheBinary/pro_build_lifts_the_cap_and_adds_features
--- PASS: TestTagsSwapTheEditionInTheBinary (Xs)
    --- PASS: TestTagsSwapTheEditionInTheBinary/free_build_caps_projects_at_3 (Xs)
    --- PASS: TestTagsSwapTheEditionInTheBinary/pro_build_lifts_the_cap_and_adds_features (Xs)
=== RUN   TestEveryPlatformFileCompiles
=== RUN   TestEveryPlatformFileCompiles/darwin
=== RUN   TestEveryPlatformFileCompiles/linux
=== RUN   TestEveryPlatformFileCompiles/windows
=== RUN   TestEveryPlatformFileCompiles/freebsd
--- PASS: TestEveryPlatformFileCompiles (Xs)
    --- PASS: TestEveryPlatformFileCompiles/darwin (Xs)
    --- PASS: TestEveryPlatformFileCompiles/linux (Xs)
    --- PASS: TestEveryPlatformFileCompiles/windows (Xs)
    --- PASS: TestEveryPlatformFileCompiles/freebsd (Xs)
PASS
ok  	github.com/diegopacheco/golang-playground/pocs/build-tags-fun	Xs
```

What this shows: the same `main.go` gives a different binary per tag and per OS, and the slow tests only run when asked for.

## Scripts

All scripts live in `scripts/` and run from any directory of the repository.

| Script | What it does |
|---|---|
| `./scripts/setup.sh` | Downloads modules and builds both editions |
| `./scripts/build-all.sh` | Builds `bin/build-tags-fun` and `bin/build-tags-fun-pro` |
| `./scripts/cli.sh` | Runs the CLI, set `EDITION=pro` for the pro build |
| `./scripts/test-all.sh` | Runs every check and test suite |
| `./scripts/unit-test.sh` | Runs the unit tests without and with `-tags pro` |
| `./scripts/integration-test.sh` | Runs the `-tags integration` tests |

```bash
./scripts/setup.sh
./scripts/build-all.sh
./scripts/cli.sh -projects 10
EDITION=pro ./scripts/cli.sh -projects 10
./scripts/test-all.sh
```

<p align="center"><img src="assets/logo.png" width="620" alt="os-root-fun"></p>

`os-root-fun` is an HTTP file server on port 8094 that serves one folder in two ways. `/naive` joins the folder and the requested name with `filepath.Join` and opens it, so `../` and symlinks read files outside the folder. `/safe` uses `os.OpenRoot` (Go 1.24), so the operating system level API refuses every path that leaves the folder. Standard library only.

## How it Works?

- `main.go` opens the served folder once with `files.OpenRooted`, which calls `os.OpenRoot(dir)` and keeps the `*os.Root`.
- `internal/web` reads the `file` query parameter and asks an `opener` for it. `/naive` gets `files.Naive`, `/safe` gets `files.Rooted`. Both have the same `Open(name) (*os.File, error)` method.
- `files.Naive.Open` is `os.Open(filepath.Join(dir, name))`. `filepath.Join` cleans `../` against the folder path, so `../outside.txt` becomes a sibling of the folder. A symlink inside the folder is followed wherever it points.
- `files.Rooted.Open` is `root.Open(name)`. It resolves each path element relative to the open folder, refuses absolute paths and `..` that climbs above the root, and refuses symlinks whose target is outside the root. The error is `path escapes from parent`.
- Percent-encoded names (`%2e%2e%2f`) are decoded by `net/url` before the opener sees them, so they are the same attack as plain `../`.
- `internal/web` maps `fs.ErrNotExist` to 404 and every other open error to 403, and logs blocked paths at WARN.

## Architecture

![os-root-fun architecture](assets/architecture.png)

The [SVG source](assets/architecture.svg) uses the Caveat font, a wobble filter, pastel boxes and solid arrows.

## Features

- **Side by side routes:** the same request against `/naive` and `/safe` shows the leak and the fix.
- **Traversal blocked by the OS API:** no string checks on the name; `os.Root` does the work.
- **Symlink escapes blocked:** a link inside the folder that points outside is refused, a link that stays inside still works.
- **Safe test data:** the tests and the scripts build their own folder and their own outside file, and never read real system files.
- **Structured logs:** served and blocked files go to slog JSON with a correlation id.

## Stack

- **Go 1.26:** `os.Root` (added in Go 1.24), `net/http` method patterns, `log/slog`.
- **Go standard library only:** no third party modules.

## Contracts

| Route | Query | Response |
|---|---|---|
| `GET /naive` | `file=NAME` | `200` file body, `404` not found, `400` folder. Follows `../` and symlinks |
| `GET /safe` | `file=NAME` | `200` file body, `404` not found, `400` folder, `403` path not allowed |

| Flag | Default | What it does |
|---|---|---|
| `-addr` | `:8094` | listen address |
| `-dir` | `.run/www` | folder to serve |

## Key data structures and design decisions

- **`opener` interface in `internal/web`:** the handler only needs `Open(name) (*os.File, error)`, so it is defined where it is used and both file types satisfy it without knowing about it.
- **`files.Naive{Dir}`** is kept on purpose as the vulnerable version. It is what many file servers do.
- **`files.Rooted` wraps one `*os.Root` opened at start:** the folder is pinned by a file descriptor, so renaming or replacing the path later does not change what is served.
- **No name filtering:** there is no `strings.Contains(name, "..")`. The point is that the kernel calls (`openat` relative to the root) do the check, including symlinks, which string checks miss.
- **Query parameter, not URL path:** `http.ServeMux` cleans `..` in the URL path and redirects, which hides the bug. A query parameter is where real handlers take file names, so the attack reaches the opener.
- **403 for every non not-found error:** `os.Root` does not export a sentinel for escapes, so the error is not matched by string; anything that is not `fs.ErrNotExist` is refused.

## How to run

```bash
./scripts/setup.sh
./scripts/start-all.sh
./scripts/stop-all.sh
```

`start-all.sh` seeds `.run/www` with `hello.txt`, `docs/readme.txt` and a symlink `escape` to `../outside.txt`, which sits outside the served folder. Then open `http://localhost:8094/naive?file=../outside.txt` and `http://localhost:8094/safe?file=../outside.txt`.

## Tests

```bash
./scripts/test-all.sh
```

It runs `bash -n` on every script, `gofmt`, `go vet` and `go test -race`. Each test builds a temp tree `srv/www` with a fake `etc/passwd` two levels up, so `../../etc/passwd` from the root hits the temp file and never the real one. The tests check that:

- `../../etc/passwd`, `docs/../../../etc/passwd`, the percent-encoded form and a symlink to the outside file all return the file through the naive version (so the attack is real) and fail through `os.Root`;
- the HTTP routes return 200 with the file for `/naive` and 403 without it for `/safe`;
- `os.Root` still serves normal files, nested files, `..` that stays inside, and symlinks that stay inside;
- a missing file is 404 and the root folder is 400 on `/safe`.

## Results

`go test -v ./internal/...`:

```
--- PASS: TestRootBlocksEscapesThatTheNaiveJoinAllows
    --- PASS: TestRootBlocksEscapesThatTheNaiveJoinAllows/dot_dot_climbs_out_of_the_root
    --- PASS: TestRootBlocksEscapesThatTheNaiveJoinAllows/dot_dot_hidden_after_a_real_folder
    --- PASS: TestRootBlocksEscapesThatTheNaiveJoinAllows/symlink_inside_the_root_points_outside
--- PASS: TestRootStillServesFilesInsideIt
    --- PASS: TestRootStillServesFilesInsideIt/plain_file
    --- PASS: TestRootStillServesFilesInsideIt/nested_file
    --- PASS: TestRootStillServesFilesInsideIt/dot_dot_that_stays_inside
    --- PASS: TestRootStillServesFilesInsideIt/symlink_that_stays_inside
ok  	github.com/diegopacheco/golang-playground/pocs/os-root-fun/internal/files
--- PASS: TestMiddlewareKeepsOrCreatesTheCorrelationID
    --- PASS: TestMiddlewareKeepsOrCreatesTheCorrelationID/an_upstream_id_is_kept_so_logs_join_across_services
    --- PASS: TestMiddlewareKeepsOrCreatesTheCorrelationID/a_missing_id_is_created_so_every_request_is_traceable
ok  	github.com/diegopacheco/golang-playground/pocs/os-root-fun/internal/logx
--- PASS: TestTraversalLeaksThroughNaiveAndIsForbiddenThroughRoot
    --- PASS: TestTraversalLeaksThroughNaiveAndIsForbiddenThroughRoot/plain_dot_dot
    --- PASS: TestTraversalLeaksThroughNaiveAndIsForbiddenThroughRoot/percent_encoded_dot_dot
    --- PASS: TestTraversalLeaksThroughNaiveAndIsForbiddenThroughRoot/symlink_to_a_file_outside_the_root
--- PASS: TestSafeRouteServesFilesAndReportsMissingOnes
    --- PASS: TestSafeRouteServesFilesAndReportsMissingOnes/file_inside_the_root_is_served
    --- PASS: TestSafeRouteServesFilesAndReportsMissingOnes/missing_file_is_404,_not_403
    --- PASS: TestSafeRouteServesFilesAndReportsMissingOnes/the_root_folder_itself_is_not_a_file
ok  	github.com/diegopacheco/golang-playground/pocs/os-root-fun/internal/web
```

Requests against the running server (`./scripts/start-all.sh`):

```
GET /safe?file=hello.txt -> 200 hello from inside the root
GET /naive?file=hello.txt -> 200 hello from inside the root
GET /naive?file=../outside.txt -> 200 file outside the root, must never be served
GET /safe?file=../outside.txt -> 403 path not allowed
GET /naive?file=%2e%2e%2foutside.txt -> 200 file outside the root, must never be served
GET /safe?file=%2e%2e%2foutside.txt -> 403 path not allowed
GET /naive?file=escape -> 200 file outside the root, must never be served
GET /safe?file=escape -> 403 path not allowed
GET /safe?file=missing.txt -> 404 not found
```

Server log for the `../outside.txt` requests:

```
{"time":"2026-12-05T13:07:58.979396-08:00","level":"INFO","msg":"served","file":"../outside.txt","bytes":44,"correlation_id":"7JB726B5SN4HKGJ4IMWFRRD5L3","path":"/naive","user_id":"","service":"os-root-fun"}
{"time":"2026-12-05T13:07:58.979596-08:00","level":"WARN","msg":"blocked","file":"../outside.txt","err":"openat ../outside.txt: path escapes from parent","correlation_id":"6GVB3AXEW42XLCNAIBZSI5PWPI","path":"/safe","user_id":"","service":"os-root-fun"}
{"time":"2026-12-05T13:07:58.97976-08:00","level":"INFO","msg":"served","file":"../outside.txt","bytes":44,"correlation_id":"O6ODJXJSTQBGXAHZINDXHDLYXQ","path":"/naive","user_id":"","service":"os-root-fun"}
{"time":"2026-12-05T13:07:58.979894-08:00","level":"WARN","msg":"blocked","file":"../outside.txt","err":"openat ../outside.txt: path escapes from parent","correlation_id":"KTLHFLPKHZENKEWDLGT2BQJJRO","path":"/safe","user_id":"","service":"os-root-fun"}
```

What this shows: every escape that reads the outside file through `/naive` gets 403 through `/safe`, and the error comes from `os.Root` itself (`openat ../outside.txt: path escapes from parent`).

## Scripts

All scripts live in `scripts/` and run from any directory of the repository.

| Script | What it does |
|---|---|
| `./scripts/setup.sh` | Downloads modules, builds the binary and seeds `.run/www` |
| `./scripts/build-all.sh` | Builds `bin/os-root-fun` |
| `./scripts/start-all.sh` | Seeds the folder, starts the server and prints its full links |
| `./scripts/status.sh` | Shows the server port as UP or DOWN |
| `./scripts/test-all.sh` | Runs bash -n, gofmt, go vet and the unit tests |
| `./scripts/unit-test.sh` | Runs the unit tests with the race detector |
| `./scripts/stop-all.sh` | Stops the server |

Ports are declared in `scripts/ports.env`.

```bash
./scripts/setup.sh
./scripts/build-all.sh
./scripts/start-all.sh
./scripts/status.sh
./scripts/stop-all.sh
```

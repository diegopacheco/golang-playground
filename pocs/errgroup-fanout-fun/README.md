<p align="center"><img src="assets/logo.png" width="620" alt="errgroup-fanout-fun"></p>

`errgroup-fanout-fun` fetches N URLs at the same time with `golang.org/x/sync/errgroup`. The CLI starts its own HTTP server inside the process on a random loopback port (`net.Listen("tcp", "127.0.0.1:0")`), so nothing else needs to run. Some items are slow and one item can fail through a flag. The report shows two things: the first error cancels every other request through the shared `ctx`, and `SetLimit` keeps the number of requests in flight at or below the limit.

## How it Works?

- `main.go` starts `internal/server` on `127.0.0.1:0`, builds the paths `/items/0` to `/items/N-1` and calls `fanout.Run`.
- `internal/server` answers `GET /items/{id}`. One item in every 3 waits `-slow`, the rest wait `-fast`. The `-fail` item answers `500` after the fast delay, so it fails while slow items are still in flight.
- `internal/fanout.Run` creates `errgroup.WithContext`, calls `SetLimit(limit)` and starts one `g.Go` per path. `g.Go` blocks when `limit` goroutines are already running.
- Each goroutine writes only to `results[i]`, so the results keep the input order without a mutex.
- When a request fails, errgroup cancels the shared `ctx`. Requests in flight stop (status `canceled`). Goroutines that start after that see `ctx.Err()` and never send (status `skipped`).
- An `atomic.Int64` gauge counts requests in flight and keeps the max with a compare-and-swap loop.
- `internal/httpc` is the only HTTP client: one `*http.Client` with a timeout and a base URL.

## Architecture

![errgroup-fanout-fun architecture](assets/architecture.png)

The [SVG source](assets/architecture.svg) uses the Caveat font, a wobble filter, pastel boxes and solid arrows.

## Features

- **Server inside the process:** a random loopback port, so the CLI runs anywhere with no setup and no port conflicts.
- **Fail fast:** the first error cancels the rest through `ctx`, so a failing call does not wait for slow ones.
- **Bounded concurrency:** `SetLimit` caps requests in flight, measured with an atomic gauge.
- **Ordered results:** results come back in input order, whatever order the requests finish in.
- **Per item status:** `ok`, `failed`, `canceled` (sent, then canceled) or `skipped` (never sent).

## Stack

- **Go 1.26:** `net/http` method patterns in `ServeMux`, `testing/synctest` for fake time in tests.
- **golang.org/x/sync v0.22.0:** `errgroup` with `WithContext` and `SetLimit`. v0.22.0 is the newest release that keeps `go 1.26` in `go.mod`; v0.23.0 and later need `go 1.26.0`.
- **Go standard library:** everything else (`sync/atomic`, `text/tabwriter`, `net`).

## Contracts

`errgroup-fanout-fun` is a CLI. It prints the report to stdout. It exits non-zero only when it cannot start the server or a flag is invalid; a failing item is part of the report.

| Flag | Default | What it does |
|---|---|---|
| `-n` | `12` | number of URLs to fetch |
| `-limit` | `4` | max requests in flight (`errgroup.SetLimit`) |
| `-fail` | `-1` | item id that answers `500`, `-1` for none |
| `-slow-every` | `3` | one item in every N is slow |
| `-slow` | `400ms` | delay of a slow item |
| `-fast` | `20ms` | delay of a fast item |
| `-timeout` | `5s` | HTTP client timeout |

The server has one route: `GET /items/{id}` answers `item-<id>` with `200`, `500` for the fail item, `400` for an id that is not a number.

## Key data structures and design decisions

- **`fanout.Result{Path, Status, Body, Took}` in a slice sized up front:** goroutine `i` owns `results[i]`, so there is no lock and no reordering.
- **`Status` is a typed int** with `Skipped` as the zero value, so an item that never ran needs no extra write.
- **`getter` interface in `fanout`:** `Get(ctx, path) (string, error)`. `httpc.Client` meets it, tests pass a fake.
- **Canceled is decided by `ctx.Err()`, not by the error value:** errgroup cancels with a cause, and `net/http` returns that cause (the first error), not `context.Canceled`. The first version used `errors.Is(err, context.Canceled)` and marked canceled requests as `failed`. The fake store in the tests now returns `context.Cause(ctx)` like `net/http` does, and `main_test.go` runs the whole flow over real HTTP.
- **The server handler selects on `r.Context().Done()`:** a canceled request stops server work too.
- **`server.Close` calls `Shutdown` and then reads the `Serve` error,** so the server goroutine always ends.

## How to run

```bash
./scripts/setup.sh
./scripts/cli.sh
./scripts/cli.sh -fail 4
./scripts/cli.sh -n 30 -limit 8 -slow 100ms
```

## Tests

```bash
./scripts/test-all.sh
```

It runs `bash -n` on every script, `gofmt -l`, `go vet` and `go test -race`. The tests check that:

- the first error cancels the slow requests: with `testing/synctest`, `Run` returns after exactly 10ms instead of 1 hour, the slow ones are `canceled`, the queued ones are `skipped` and never reach the store;
- the limit is never exceeded: for limits 1, 3 and 8 the store sees exactly `limit` calls at once, and 20 calls of 100ms take `ceil(20/limit)` waves;
- results keep the input order even when the last request finishes first;
- the real CLI flow over HTTP cancels slow items when item 4 fails and finishes in under 1 second;
- the client maps non-200 to `ErrStatus` and its timeout stops a hung server;
- a canceled request stops the server handler.

Removing `g.SetLimit(limit)` makes `TestLimitIsNeverExceeded` fail (20 in flight). Removing the `ctx.Err()` check makes `TestFirstErrorCancelsTheRest` fail (queued requests are sent after the error).

## Results

`./scripts/cli.sh` (no failure, 12 items, limit 4):

```
server: in-process on 127.0.0.1:0, 1 in every 3 items is slow (400ms), fast 20ms, fail item -1
fan-out: 12 requests, errgroup limit 4

path       status  took   body
/items/0   ok      23ms   item-0
/items/1   ok      22ms   item-1
/items/2   ok      402ms  item-2
/items/3   ok      23ms   item-3
/items/4   ok      21ms   item-4
/items/5   ok      403ms  item-5
/items/6   ok      21ms   item-6
/items/7   ok      21ms   item-7
/items/8   ok      401ms  item-8
/items/9   ok      22ms   item-9
/items/10  ok      21ms   item-10
/items/11  ok      401ms  item-11

max in flight: 4 (limit 4)
ok 12, failed 0, canceled 0, skipped 0
elapsed: 510ms
```

`./scripts/cli.sh -fail 4`:

```
server: in-process on 127.0.0.1:0, 1 in every 3 items is slow (400ms), fast 20ms, fail item 4
fan-out: 12 requests, errgroup limit 4

path       status    took  body
/items/0   ok        22ms  item-0
/items/1   ok        22ms  item-1
/items/2   canceled  43ms  
/items/3   ok        22ms  item-3
/items/4   failed    21ms  
/items/5   canceled  21ms  
/items/6   ok        21ms  item-6
/items/7   canceled  0s    
/items/8   skipped   0s    
/items/9   skipped   0s    
/items/10  skipped   0s    
/items/11  skipped   0s    

max in flight: 4 (limit 4)
ok 4, failed 1, canceled 3, skipped 4
first error: fan-out: get /items/4: unexpected status 500
elapsed: 43ms
```

What this shows: with no failure, 12 requests with 4 slow ones finish in about 0.5s and never go over 4 in flight. With item 4 failing, the run ends after 43ms: items 2, 5 and 7 were in flight and got canceled, and items 8 to 11 were never sent.

## Scripts

All scripts live in `scripts/` and run from any directory of the repository.

| Script | What it does |
|---|---|
| `./scripts/setup.sh` | Downloads Go modules and builds the binary |
| `./scripts/build-all.sh` | Builds the binary into `bin/` |
| `./scripts/cli.sh` | Builds when needed and runs the CLI, passing every argument through |
| `./scripts/test-all.sh` | Runs bash -n, gofmt, go vet, then every test script |
| `./scripts/unit-test.sh` | Runs the unit tests with `-race` |

There is no server and no port, so there is no `ports.env`, `start-all.sh`, `stop-all.sh` or `status.sh`.

```bash
./scripts/setup.sh
./scripts/build-all.sh
./scripts/test-all.sh
./scripts/cli.sh
```

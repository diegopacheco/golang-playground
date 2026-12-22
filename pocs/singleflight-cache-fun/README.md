<p align="center"><img src="assets/logo.png" width="620" alt="singleflight-cache-fun"></p>

`singleflight-cache-fun` puts `golang.org/x/sync/singleflight` in front of a slow fake store. 1000 goroutines ask for the same key on a cold cache. Without singleflight the store gets 1000 reads. With singleflight it gets 1. The CLI prints a table with the store hits, then shows that an error is shared by every waiter, what `Forget` does during a load, and how `DoChan` lets a caller stop waiting at a deadline while the load goes on.

## How it Works?

- `internal/store.Slow` is the fake store. Every `Get` counts one hit with an `atomic.Int64`, sleeps `-delay` and returns the value or `ErrNotFound`.
- `internal/cache.Cache` holds a `map[string]string` behind a `sync.RWMutex`. It takes the store through a small `source` interface, so the store is injected.
- On a miss, `Direct` mode reads the store right away, so 1000 concurrent misses mean 1000 reads.
- `Deduped` mode calls `group.Do(key, flight)`. The first caller runs `flight`, the others block and get the same value and the same error.
- `flight` checks the cache again before it loads, so a caller that missed the cache just before the last flight ended does not start a second load.
- `flight` loads with `context.WithoutCancel(ctx)`, so the first caller canceling does not fail everyone who joined.
- `GetChan` uses `group.DoChan` and a `select` on `ctx.Done()`: the caller can give up, the load keeps running and fills the cache.
- `Forget(key)` drops the key from the group, so the next caller starts a new load even while one is running.
- `internal/scenario` runs each case with a fresh store and cache and returns plain rows. `main.go` prints them.

## Architecture

![singleflight-cache-fun architecture](assets/architecture.png)

The [SVG source](assets/architecture.svg) uses the Caveat font, a wobble filter, pastel boxes and solid arrows.

## Features

- **Stampede table:** store hits, errors and time for 1000 callers, with and without singleflight.
- **Shared error:** a missing key fails all 1000 callers with one store read, and the error is not cached.
- **Forget:** shows a second caller joining a load, then starting its own load after `Forget`.
- **DoChan with a timeout:** the caller returns at its deadline, and the next `Get` joins the load that is still running.
- **Injected store:** the cache only knows `Get(ctx, key) (string, error)`.

## Stack

- **Go 1.26:** `sync.WaitGroup.Go`, `context.WithoutCancel`, `testing/synctest` for fake time in tests.
- **golang.org/x/sync v0.22.0:** `singleflight.Group` with `Do`, `DoChan` and `Forget`. v0.22.0 is the newest release that keeps `go 1.26` in `go.mod`.
- **Go standard library:** everything else.

## Contracts

`singleflight-cache-fun` is a CLI. It prints the report to stdout and exits non-zero on error.

| Flag | Default | What it does |
|---|---|---|
| `-callers` | `1000` | goroutines asking for the same key |
| `-delay` | `100ms` | latency of one store read |
| `-timeout` | `30ms` | how long the `DoChan` caller waits |

Cache API (`internal/cache`):

| Method | What it does |
|---|---|
| `New(s source, mode Mode) *Cache` | `Direct` or `Deduped` |
| `Get(ctx, key) (string, error)` | cache, then the store (`Direct`) or `group.Do` (`Deduped`) |
| `GetChan(ctx, key) (string, error)` | cache, then `group.DoChan`; returns `ctx.Err()` wrapped when `ctx` ends first |
| `Forget(key)` | `group.Forget` |

## Key data structures and design decisions

- **`Mode` is a typed int** (`Direct`, `Deduped`) with a `String` method, so the same cache code runs both sides of the table.
- **Only successful loads go in the map.** A failed load is returned to every waiter and the next call tries again.
- **`context.WithoutCancel` inside the flight:** without it, the first caller's cancel or deadline becomes everyone's error. `TestFirstCallerCancelDoesNotFailTheOthers` and `TestGetChanStopsWaitingAtTheDeadline` fail when it is removed.
- **Second cache check inside the flight:** `TestLateCallerThatMissedTheCacheDoesNotReload` fails without it (2 store hits instead of 1).
- **The `any` values from singleflight stay inside `cache`.** The public methods return `string`.
- **The `Forget` scenario waits `delay/4` before the second caller** with `time.Sleep`. That is fine in the CLI and exact in tests, where `testing/synctest` controls time.

## How to run

```bash
./scripts/setup.sh
./scripts/cli.sh
./scripts/cli.sh -callers 10000 -delay 50ms -timeout 10ms
```

## Tests

```bash
./scripts/test-all.sh
```

It runs `bash -n` on every script, `gofmt -l`, `go vet` and `go test -race`. All time-based tests run inside `testing/synctest`, so the counts and durations are exact. The tests check that:

- a cold stampede of 1000 callers makes exactly 1000 store reads in `Direct` mode and exactly 1 in `Deduped` mode;
- all 1000 waiters get the same `ErrNotFound` error value from 1 read, and the next call reads again;
- the cache keeps the result: 10 more reads cost 0 store hits and 0 time;
- a late caller that missed the cache does not start a second load;
- the first caller canceling does not fail the others;
- `GetChan` returns at exactly 30ms, and the next `Get` joins the same load (1 hit, done at 100ms);
- `Forget` during a load gives 2 store hits, no `Forget` gives 1.

## Results

`./scripts/cli.sh`:

```
cold cache stampede: 1000 goroutines, store delay 100ms

          mode      key  callers  store hits  errors   took
        direct  user:42     1000        1000       0  104ms
  singleflight  user:42     1000           1       0  101ms
  singleflight  missing     1000           1    1000  101ms

shared error: load missing: store get missing: key not found

Forget: second caller arrives 25ms into a 100ms load
  without Forget: store hits 1 (joins the flight)
  with Forget:    store hits 2 (starts a new flight)

DoChan: caller waits at most 30ms for a 100ms load
  caller result: wait user:42: context deadline exceeded after 30ms
  next Get joins the same flight: value "ana", store hits 1
```

What this shows: the same 1000 concurrent misses cost 1000 store reads without singleflight and 1 read with it, in the same 100ms. The error for a missing key reaches all 1000 callers from 1 read. The `DoChan` caller gives up at 30ms, and the load it started still serves the next caller with no extra read.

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

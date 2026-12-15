<p align="center"><img src="assets/logo.png" width="620" alt="goroutine-leak-fun"></p>

`goroutine-leak-fun` is a CLI and a test suite about 3 classic goroutine leaks. Each leak has a Leaky and a Fixed version. The CLI runs both and prints `runtime.NumGoroutine` before and after each run. The tests run `goleak.VerifyNone` on every Fixed version and count the goroutines left by every Leaky version, so a broken fix or a leak that silently goes away both fail the build.

## How it Works?

- `leak.FirstLeaky` races N backends and sends their replies on an unbuffered channel. The caller reads the first reply and returns. The other N-1 senders block on `ch <- reply` forever.
- `leak.FirstFixed` buffers the channel to `len(backends)`, so every sender can finish even when nobody reads.
- `leak.PollLeaky` starts a goroutine with `for range ticker.C`. There is no context and no `Stop`, so the goroutine and the ticker live until the process exits.
- `leak.PollFixed` selects on `ctx.Done()` and `ticker.C`, and calls `defer ticker.Stop()`.
- `leak.LeakyWorker` ranges over a jobs channel that nobody closes, so the worker waits forever after the last job.
- `leak.Worker` has `Stop()`: it closes the jobs channel and waits on a `done` channel until the worker has handled every job and returned.
- `internal/gcount.Measure` reads `runtime.NumGoroutine` before a run, then waits up to 200ms for the count to settle back, and reports `Leaked()`.

## Architecture

![goroutine-leak-fun architecture](assets/architecture.png)

The [SVG source](assets/architecture.svg) uses the Caveat font, a wobble filter, pastel boxes and solid arrows.

## Features

- **3 leaks side by side:** unbuffered send nobody reads, a ticker loop with no stop path, a worker with no stop path.
- **Goroutine table:** before, after and leaked count for every Leaky and Fixed run.
- **goleak on the fixes:** any goroutine left by a Fixed version fails its test and prints its stack.
- **Leak counters on the leaks:** the tests assert the exact number of leaked goroutines.
- **synctest for the ticker:** the poller test uses fake time, so 3.5 seconds of ticks run in microseconds.

## Stack

- **Go 1.26:** `testing/synctest`, `runtime.NumGoroutine`, `text/tabwriter`.
- **go.uber.org/goleak v1.3.0:** finds goroutines left after a test and prints their stacks. It is the only dependency.

## Contracts

`goroutine-leak-fun` is a CLI. It prints the table to stdout and exits non-zero on bad flags.

| Flag | Default | What it does |
|---|---|---|
| `-backends` | `8` | backends raced by the first reply scenario, the leaky version leaks `backends - 1` goroutines |

Go API in `internal/leak`:

```go
func FirstLeaky(backends ...func() string) string
func FirstFixed(backends ...func() string) string
func PollLeaky(interval time.Duration, poll func())
func PollFixed(ctx context.Context, interval time.Duration, poll func())
func StartLeakyWorker(handle func(string)) *LeakyWorker
func StartWorker(handle func(string)) *Worker
func (w *Worker) Stop()
```

## Key data structures and design decisions

- **Leaky and Fixed have the same shape,** so the diff between them is the fix: a buffer size, a `select` on `ctx.Done()` with `defer ticker.Stop()`, a `Stop` that closes and waits.
- **`gcount.Count{Before, After}` with `Leaked()`:** `Measure` waits for the count to settle, because a Fixed goroutine can still be on its way out right after the call returns.
- **`goleak.VerifyNone(t, goleak.IgnoreCurrent())`:** the Leaky tests leave goroutines in the test process on purpose, so each Fixed test ignores what was running before it started and checks only what it created.
- **`Worker.Stop` waits on `done`:** closing the channel alone is not enough to know the last job finished.
- **The leaky ticker in the tests uses a 1 hour interval:** the leaked goroutine stays asleep and does not burn CPU for the rest of the test run.

## How to run

```bash
scripts/setup.sh
scripts/cli.sh
scripts/cli.sh -backends 32
```

## Tests

```bash
scripts/test-all.sh
```

It runs `bash -n` on every script, `gofmt`, `go vet`, `go test -race` and a CLI smoke run. The tests check that:

- `FirstLeaky` with 5 backends leaks exactly 4 goroutines, `PollLeaky` leaks 1 and `LeakyWorker` leaks 1;
- `FirstFixed` returns a reply and `goleak.VerifyNone` finds nothing. Making its channel unbuffered again fails with `found unexpected goroutines ... FirstFixed.func1`;
- `PollFixed` polls 3 times in 3.5 fake seconds, stops after cancel and leaves nothing. Removing the `ctx.Done()` case fails with `polls = 8 after cancel`;
- `Worker.Stop` waits until every submitted job is handled and leaves nothing. A `Stop` that does not close the jobs channel fails in goleak;
- `gcount.Measure` counts goroutines that never exit and does not count ones that exit on their own.

## Results

`scripts/cli.sh`:

```
scenario                       version  before  after  leaked
unbuffered send nobody reads   leaky    1       8      7
unbuffered send nobody reads   fixed    8       8      0
ticker loop with no stop path  leaky    8       9      1
ticker loop with no stop path  fixed    9       9      0
worker without a stop path     leaky    9       10     1
worker without a stop path     fixed    10      10     0

leaky versions left 9 goroutines running, fixed versions left 0 extra
```

The leaky runs keep their goroutines, so the `before` of each row includes the leaks of the rows above it. The fixed runs always end where they started.

Tests (`go test -v ./...`):

```
--- PASS: TestMeasureCountsGoroutinesThatNeverExit (0.23s)
--- PASS: TestMeasureWaitsForGoroutinesThatExitSoon (0.00s)
ok  	goroutine-leak-fun/internal/gcount	0.324s
--- PASS: TestLeakyVersionsReallyLeak (0.69s)
--- PASS: TestFirstFixedReturnsAReplyAndLeavesNoSenderBlocked (0.00s)
--- PASS: TestPollFixedPollsOnEveryTickAndStopsOnCancel (0.00s)
--- PASS: TestWorkerStopHandlesEveryJobThenExits (0.00s)
ok  	goroutine-leak-fun/internal/leak	0.781s
```

## Scripts

All scripts live in `scripts/` and run from any directory of the repository.

| Script | What it does |
|---|---|
| `./scripts/setup.sh` | Downloads Go modules and builds the binary |
| `./scripts/build-all.sh` | Builds the binary into `bin/` |
| `./scripts/cli.sh` | Builds when needed and runs the CLI with every argument passed through |
| `./scripts/test-all.sh` | Runs `bash -n`, `gofmt`, `go vet`, every test kind and a CLI smoke run |
| `./scripts/unit-test.sh` | Runs the unit tests with `-race` |

There are no services and no ports, so there is no `ports.env`, `start-all.sh`, `stop-all.sh` or `status.sh`.

```bash
./scripts/setup.sh
./scripts/build-all.sh
./scripts/test-all.sh
./scripts/cli.sh
```

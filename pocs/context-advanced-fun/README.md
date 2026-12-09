<p align="center"><img src="assets/logo.png" width="620" alt="context-advanced-fun"></p>

`context-advanced-fun` is a CLI that runs five small scenarios with the newer `context` and `sync` APIs: `context.WithCancelCause` with `context.Cause`, `context.WithTimeoutCause`, `context.AfterFunc` with its stop func, `context.WithoutCancel` for an audit write that must finish after the request is cancelled, and `sync.OnceValue` / `sync.OnceValues` for lazy config. Each scenario prints what happened. Standard library only.

## How it Works?

- `internal/cause.FirstFailure` runs tasks with a `WithCancelCause` context. The first task that fails calls `cancel(fmt.Errorf("task %d: %w", i, err))`. The others see `ctx.Err() == context.Canceled`, but `context.Cause(ctx)` tells them why.
- `internal/cause.WithBudget` wraps a call in `WithTimeoutCause(ctx, budget, ErrUpstreamSlow)`. On timeout the error wraps both `context.DeadlineExceeded` and `ErrUpstreamSlow`.
- `internal/cleanup.Pool.Acquire` registers `context.AfterFunc(ctx, release)`. If the request is cancelled, the connection is released. `Conn.Close` calls the stop func: `true` means the AfterFunc did not run, so Close releases; `false` means it already ran.
- `internal/audit.Handle` runs the work with the request context, then writes the audit entry with `context.WithTimeout(context.WithoutCancel(ctx), budget)`. The entry keeps the request id from the context and gets its own deadline.
- `internal/lazyconf.New` returns `Config` built with `sync.OnceValues` (read and parse once, value and error cached) and `Summary` built with `sync.OnceValue`.
- `main.go` runs each scenario and prints its lines through one `report` function.

## Architecture

![context-advanced-fun architecture](assets/architecture.png)

The [SVG source](assets/architecture.svg) uses the Caveat font, a wobble filter, pastel boxes and solid arrows.

## Features

- **Cancel with a reason:** `context.Cause` carries the real error to every goroutine that sees the cancel.
- **Timeout with a reason:** callers can match `ErrUpstreamSlow` or `context.DeadlineExceeded` with `errors.Is`.
- **Cleanup on cancel:** `context.AfterFunc` frees resources of abandoned requests without a watcher goroutine per request.
- **Exactly once release:** the AfterFunc stop func decides who releases, so the pool count never goes negative.
- **Detached audit write:** `context.WithoutCancel` keeps the values and drops the cancel, with a separate timeout so it cannot hang.
- **Lazy config:** nothing is read until first use, and 11 concurrent calls read the source once.

## Stack

- **Go 1.26:** `context.WithCancelCause` / `Cause` (Go 1.20), `WithTimeoutCause`, `AfterFunc`, `WithoutCancel` (Go 1.21), `sync.OnceValue` / `OnceValues` (Go 1.21), `sync.WaitGroup.Go` (Go 1.25), `testing/synctest`.
- **Go standard library only:** `encoding/json`, `sync/atomic`.

## Contracts

`context-advanced-fun` is a CLI. It prints to stdout and exits non-zero on error.

| Flag | Default | What it does |
|---|---|---|
| `-only` | empty (all) | run one scenario: `cancel-cause`, `timeout-cause`, `after-func`, `without-cancel`, `once-values` |

Package API:

```go
func FirstFailure(ctx context.Context, tasks ...cause.Task) error
func WithBudget(ctx context.Context, budget time.Duration, call cause.Task) error
func (p *Pool) Acquire(ctx context.Context) *Conn
func (c *Conn) Close() bool
func Handle(ctx context.Context, s sink, action string, budget time.Duration, work func(context.Context) error) error
func New(read func() ([]byte, error)) lazyconf.Lazy
```

## Key data structures and design decisions

- **First cause wins:** `WithCancelCause` keeps only the first cause. Siblings that return `ctx.Err()` later call `cancel` again, which is a no-op, so the result always names the task that broke first.
- **`fmt.Errorf("%w: %w", err, cause)`:** two `%w` verbs keep both errors in the chain.
- **`Conn.stop func() bool`:** the value returned by `context.AfterFunc`. The pool uses its result instead of a `sync.Once`, which is what the stop func is for.
- **`audit.Handle` takes a small `sink` interface:** the in-memory `audit.Log` waits a delay to act like a slow store and respects the context, so a cancelled context would really fail the write.
- **`WithoutCancel` is always paired with `WithTimeout`:** a detached context never ends by itself.
- **`OnceValues` caches the error:** a failing source is not retried. That is simple and safe at startup, but a long running service that needs retries should not use it for config.

## How to run

```bash
scripts/setup.sh
scripts/cli.sh
scripts/cli.sh -only after-func
```

## Tests

```bash
scripts/test-all.sh
```

It runs `bash -n` on every script, `gofmt`, `go vet`, `go test -race` and a CLI run. Every time based test runs inside `synctest.Test`, so budgets are checked to the exact duration with no real waiting. The tests check that:

- `FirstFailure` returns the first failing task, and both siblings see `ErrReplicaDown` through `context.Cause`;
- `WithBudget` gives up at exactly 50ms with an error matching both `ErrUpstreamSlow` and `DeadlineExceeded`, leaves fast calls alone, and does not label a fast failure as slow;
- a cancelled request releases its connection, and `Close` before or after the cancel never releases twice;
- the audit entry is written with the request id after the request is cancelled, and a hanging audit store gives up at its own 2s budget;
- the config source is read once under 50 concurrent calls, nothing is read by `New`, and the error is cached.

Changing `context.WithoutCancel(ctx)` to `ctx` in `audit.Handle`, or ignoring the stop func result in `Conn.Close`, makes these tests fail.

```
--- PASS: TestAuditIsWrittenAfterTheRequestIsCancelled (0.00s)
--- PASS: TestAuditStillHasItsOwnDeadline (0.00s)
ok  	github.com/diegopacheco/golang-playground/pocs/context-advanced-fun/internal/audit
--- PASS: TestFirstFailureCancelsSiblingsWithTheRealReason (0.00s)
--- PASS: TestFirstFailureReturnsNilWhenAllSucceed (0.00s)
--- PASS: TestWithBudget (0.00s)
    --- PASS: TestWithBudget/call_over_budget_reports_the_custom_cause_and_the_deadline (0.00s)
    --- PASS: TestWithBudget/call_within_budget_is_untouched (0.00s)
--- PASS: TestWithBudgetKeepsCallErrorsThatAreNotTimeouts (0.00s)
ok  	github.com/diegopacheco/golang-playground/pocs/context-advanced-fun/internal/cause
--- PASS: TestConnIsReleasedExactlyOnce (0.00s)
    --- PASS: TestConnIsReleasedExactlyOnce/cancel_releases_it_and_a_later_Close_does_nothing (0.00s)
    --- PASS: TestConnIsReleasedExactlyOnce/Close_stops_the_AfterFunc_so_a_later_cancel_does_nothing (0.00s)
ok  	github.com/diegopacheco/golang-playground/pocs/context-advanced-fun/internal/cleanup
--- PASS: TestConfigIsReadOnceUnderConcurrency (0.00s)
--- PASS: TestErrorIsCachedToo (0.00s)
ok  	github.com/diegopacheco/golang-playground/pocs/context-advanced-fun/internal/lazyconf
```

## Results

`scripts/cli.sh`:

```
building bin/context-advanced-fun
== context.WithCancelCause + context.Cause
   2 replica queries, replica 1 fails after 20ms
   sibling saw ctx.Err() = context canceled, context.Cause = task 1: replica down
   FirstFailure returned: task 1: replica down
   errors.Is(err, ErrReplicaDown) = true

== context.WithTimeoutCause
   budget 50ms, slow call takes 200ms, fast call takes 5ms
   slow call error: context deadline exceeded: upstream too slow
   errors.Is(err, DeadlineExceeded) = true, errors.Is(err, ErrUpstreamSlow) = true
   fast call error: <nil>

== context.AfterFunc and its stop func
   acquired 2 connections, in use = 2
   request A cancelled, AfterFunc released its conn, in use = 1
   request A Close() released again = false
   request B finished, Close() stopped the AfterFunc and released = true
   request B cancelled later, in use = 0 (no double release)

== context.WithoutCancel
   request req-42 is cancelled after 10ms, the audit write takes 30ms
   request error: context canceled
   audit entry written: request=req-42 action=refund outcome="context canceled"

== sync.OnceValue + sync.OnceValues
   reads after New = 0 (nothing loaded yet)
   11 calls from 10 goroutines, reads = 1
   config = {Region:sa-east-1 Workers:8}, err = <nil>
   summary (OnceValue) = sa-east-1 with 8 workers
   failing source, call 1: read config: disk offline
   failing source, call 2: read config: disk offline (same cached error)
```

## Scripts

All scripts live in `scripts/` and run from any directory of the repository.

| Script | What it does |
|---|---|
| `./scripts/setup.sh` | Installs dependencies and prepares the app |
| `./scripts/build-all.sh` | Builds every part of the app |
| `./scripts/cli.sh` | Runs the project CLI |
| `./scripts/test-all.sh` | Runs every test suite |
| `./scripts/unit-test.sh` | Runs the unit tests |

```bash
./scripts/setup.sh
./scripts/build-all.sh
./scripts/cli.sh
./scripts/test-all.sh
```

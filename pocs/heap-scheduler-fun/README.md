<p align="center"><img src="assets/logo.png" width="620" alt="heap-scheduler-fun"></p>

`heap-scheduler-fun` is a delayed job scheduler built on `container/heap`. Jobs have a `runAt` time and a priority. One goroutine sleeps on a single timer until the next job is due, re-arms the timer when an earlier job arrives, and stops on context cancel. The CLI runs a 6 job plan and prints when each job was due and when it ran. Standard library only.

## How it Works?

- `internal/jobqueue.Queue` wraps a slice that implements `heap.Interface`. `Less` orders by `runAt`, then by higher priority, then by insert sequence.
- `internal/scheduler.Start` starts one loop goroutine that owns the queue. Nothing else touches the heap, so there is no mutex.
- `Schedule(job)` sends the job on an unbuffered channel to the loop.
- The loop keeps one `time.Timer`. When the head of the heap changes (a new earliest job), it calls `timer.Reset(head.RunAt - clock.Now())`.
- When the timer fires, `runDue` pops every job whose `runAt` is not after `clock.Now()` and calls the `Runner` callback.
- `Stop()` cancels the context, waits for the loop to exit and returns how many jobs were still in the heap. After that `Schedule` returns `ErrStopped`.
- The clock is injected (`scheduler.Clock`). Tests run inside `testing/synctest`, so time is fake and jobs run at the exact nanosecond.

## Architecture

![heap-scheduler-fun architecture](assets/architecture.png)

The [SVG source](assets/architecture.svg) uses the Caveat font, a wobble filter, pastel boxes and solid arrows.

## Features

- **Earliest job first:** a min-heap gives O(log n) insert and pop, and O(1) look at the next job.
- **One timer, re-armed:** no polling loop and no goroutine per job. An earlier job inserted later moves the wake-up time forward.
- **Priority tie break:** jobs due at the same time run by priority, then in insert order, so equal jobs are fair.
- **Clean stop:** `Stop` and parent context cancel both end the goroutine. Callers never block on a stopped scheduler.
- **Injected clock:** due decisions come from `Clock.Now()`, so tests control time.

## Stack

- **Go 1.26:** `container/heap`, `time.Timer` with the Go 1.23 reset semantics (no stale tick after `Reset`), `testing/synctest`.
- **Go standard library only:** `context`, `text/tabwriter`, `flag`.

## Contracts

`heap-scheduler-fun` is a CLI. It prints to stdout and exits non-zero on error.

| Flag | Default | What it does |
|---|---|---|
| `-unit` | `100ms` | time unit that the plan offsets are multiplied by |
| `-window` | `6` | units to run before stopping the scheduler |

The plan (offsets in units):

| Job | Inserted | Due | Priority |
|---|---|---|---|
| nightly-report | 0 | 5 | 1 |
| cache-warmup | 0 | 3 | 1 |
| email-digest | 0 | 2 | 1 |
| fraud-alert | 0 | 2 | 9 |
| weekly-cleanup | 0 | 60 | 1 |
| hotfix-deploy | 1 | 1.5 | 5 |

Output: one row per job that ran, with `inserted · due · ran · late by`, then the number of jobs still pending when the scheduler stopped.

Library API:

```go
func Start(ctx context.Context, clock Clock, run Runner) *Scheduler
func (s *Scheduler) Schedule(j jobqueue.Job) error
func (s *Scheduler) Stop() int
```

## Key data structures and design decisions

- **`entries []entry` implements `heap.Interface`, hidden behind `Queue`:** callers use typed `Push(Job)`, `Pop() (Job, bool)`, `Peek() (Job, bool)` and never see `any`.
- **Insert sequence in every entry:** `container/heap` is not stable. The sequence number makes full ties pop in insert order.
- **The loop goroutine owns the heap:** all changes go through the `add` channel, so the heap needs no lock and the race detector stays quiet.
- **`armed` remembers which `runAt` the timer is set for:** the timer is only reset when the head changes, not on every insert.
- **Jobs run on the loop goroutine:** simple and ordered, but a slow job delays the next one. A real system would hand jobs to a worker pool.
- **`runAt` beats priority:** a high priority job never runs before its time.

## How to run

```bash
scripts/setup.sh
scripts/cli.sh
scripts/cli.sh -unit 50ms -window 8
```

## Tests

```bash
scripts/test-all.sh
```

It runs `bash -n` on every script, `gofmt`, `go vet`, `go test -race` and a short CLI run. The scheduler tests run inside `synctest.Test`, so a 2 hour sleep takes no real time. The tests check that:

- jobs run in `runAt` order and at their exact time, never early;
- a job inserted later with an earlier `runAt` runs first, which only works if the timer is re-armed;
- jobs due at the same time run by priority;
- `Stop` and parent context cancel both end the loop, report the pending count, and make `Schedule` return `ErrStopped`;
- the due decision uses the injected clock;
- the heap pops by `runAt`, then priority, then insert order.

```
--- PASS: TestPopOrder (0.00s)
--- PASS: TestPeekDoesNotRemoveAndEmptyQueueReportsFalse (0.00s)
ok  	github.com/diegopacheco/golang-playground/pocs/heap-scheduler-fun/internal/jobqueue
--- PASS: TestJobsRunInRunAtOrderAtTheirExactTime (0.00s)
--- PASS: TestEarlierJobInsertedLaterResetsTheTimer (0.00s)
--- PASS: TestTiesAreBrokenByPriority (0.00s)
--- PASS: TestStopExitsCleanly (0.00s)
--- PASS: TestDueTimeComesFromTheInjectedClock (0.00s)
ok  	github.com/diegopacheco/golang-playground/pocs/heap-scheduler-fun/internal/scheduler
```

## Results

`scripts/cli.sh` (the late by column depends on the machine and its load):

```
building bin/heap-scheduler-fun
unit 100ms, 6 jobs planned

#  job             priority  inserted  due     ran     late by
1  hotfix-deploy   5         +100ms    +150ms  +151ms  1ms
2  fraud-alert     9         +0s       +200ms  +201ms  1ms
3  email-digest    1         +0s       +200ms  +201ms  1ms
4  cache-warmup    1         +0s       +300ms  +301ms  1ms
5  nightly-report  1         +0s       +500ms  +501ms  1ms

stopped with 1 pending job(s) still in the heap
```

What this shows: `hotfix-deploy` was inserted after the others but is due first, so the timer was moved forward and it ran first. `fraud-alert` and `email-digest` share the same due time and `fraud-alert` ran first because of its priority. `weekly-cleanup` was due after the window, so it was still in the heap when `Stop` was called.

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

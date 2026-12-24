<p align="center"><img src="assets/logo.png" width="620" alt="sync-cond-queue-fun"></p>

`sync-cond-queue-fun` builds a bounded blocking FIFO queue two ways: with `sync.Mutex` + `sync.Cond`, and with a buffered channel. Both have the same API: `Put` blocks when the queue is full, `Take` blocks when it is empty, and `Close` wakes every waiter, which then gets `ErrClosed`. The CLI runs producers and consumers through both queues, checks that every item arrived once, and prints the throughput. Standard library only.

## How it Works?

- `queue.Cond` keeps a ring buffer (`buf`, `head`, `size`) behind one `sync.Mutex` and two `sync.Cond` on that mutex: `notEmpty` and `notFull`.
- `Put` waits with `for size == len(buf) && !closed { notFull.Wait() }`, writes at `(head+size) % len(buf)`, then `notEmpty.Signal()`.
- `Take` waits with `for size == 0 && !closed { notEmpty.Wait() }`, reads at `head`, then `notFull.Signal()`. `cond.Wait` sits in a `for` loop because a woken goroutine must check the condition again: another goroutine can take the item first.
- `Close` sets `closed` and calls `Broadcast` on both conds, so every waiter wakes, not just one.
- `queue.Chan` uses a buffered `chan int` for the items and a `done` channel that `Close` closes once with `sync.Once`. The item channel is never closed, so a `Put` racing with `Close` cannot panic.
- After `Close`, both queues still hand out the items already inside, then return `ErrClosed`.
- `internal/load.Run` starts the producers and consumers, closes the queue when the producers are done, and checks the count and the sum of the taken items. A lost or duplicated item returns `ErrLost`.

## Architecture

![sync-cond-queue-fun architecture](assets/architecture.png)

The [SVG source](assets/architecture.svg) uses the Caveat font, a wobble filter, pastel boxes and solid arrows.

## Features

- **Two implementations, one API:** `Put(v) error`, `Take() (int, error)`, `Close()`, so the same tests and the same load run on both.
- **Bounded:** producers block when the queue is full, so they cannot outrun consumers.
- **Close wakes everyone:** blocked `Put` and `Take` calls return `ErrClosed`.
- **Drain after Close:** items already in the queue are still delivered.
- **Throughput table:** items per second for both queues at capacity 1 and at `-capacity`, with every run checked for lost items.

## Stack

- **Go 1.26:** `sync.Cond`, `sync.WaitGroup.Go`, `testing/synctest` (`synctest.Wait` knows when a goroutine is blocked in `cond.Wait` or on a channel).
- **Go standard library only.**

## Contracts

`sync-cond-queue-fun` is a CLI. It prints the report to stdout and exits non-zero on error, including a lost item.

| Flag | Default | What it does |
|---|---|---|
| `-producers` | `4` | producer goroutines |
| `-consumers` | `4` | consumer goroutines |
| `-items` | `1000000` | items to move through each queue |
| `-capacity` | `64` | queue capacity, also compared with capacity 1 |

Queue API (`internal/queue`), the same on `*Cond` and `*Chan`:

| Method | Behavior |
|---|---|
| `NewCond(capacity)`, `NewChan(capacity)` | an empty queue with room for `capacity` items |
| `Put(v int) error` | blocks while full; `ErrClosed` after `Close` |
| `Take() (int, error)` | blocks while empty; after `Close` drains what is left, then `ErrClosed` |
| `Close()` | wakes every waiter; calling it twice is fine |

## Key data structures and design decisions

- **Ring buffer with `head` and `size`:** no slice shifting, and full vs empty is clear (`size == len(buf)` vs `size == 0`).
- **Two conds on one mutex:** `Put` only wakes takers and `Take` only wakes putters, so `Signal` is enough there. `Close` must use `Broadcast`; with `Signal` only one waiter wakes and `TestCloseUnblocksEveryWaiterWithErrClosed` fails.
- **`for`, not `if`, around `cond.Wait`:** `TestCondWaiterChecksAgainAfterAWakeupWithNoChange` wakes the waiters with `Broadcast` while nothing changed and checks they keep waiting. With `if`, it fails for both `Put` and `Take`. A race test with two takers did not catch the `if` version, so this test reaches into the cond on purpose.
- **`done` channel instead of closing the item channel:** a send on a closed channel panics, and producers may still be sending when `Close` runs.
- **`load` and `main` define their own small `blockingQueue` interface:** the queue package only exports concrete types.

## How to run

```bash
./scripts/setup.sh
./scripts/cli.sh
./scripts/cli.sh -producers 8 -consumers 2 -items 2000000 -capacity 1024
```

## Tests

```bash
./scripts/test-all.sh
```

It runs `bash -n` on every script, `gofmt -l`, `go vet` and `go test -race`. Every queue test runs on both implementations. The tests check that:

- items leave in FIFO order, also after the ring buffer wraps around;
- `Put` blocks on a full queue and `Take` blocks on an empty one until the other side acts (`testing/synctest`);
- `Close` wakes 5 blocked takers and 5 blocked putters, and all of them get `ErrClosed`;
- after `Close`, `Put` fails, `Take` drains the items left and then fails, and a second `Close` is fine;
- a cond waiter woken with no change keeps waiting;
- 8 producers and 8 consumers move 40000 items under `-race` and each item is taken exactly once;
- `load.Run` catches a queue that drops one item.

## Results

`./scripts/cli.sh` (timings depend on the machine and its load):

```
4 producers, 4 consumers, 1000000 items per run, every item checked (count and sum)

      queue  capacity    taken   took  items/s
  sync.Cond         1  1000000  187ms  5335906
    channel         1  1000000  279ms  3579968
  sync.Cond        64  1000000  226ms  4425979
    channel        64  1000000  129ms  7742120
```

What this shows: at capacity 1 the `sync.Cond` queue moved more items per second than the channel queue in this run, and at capacity 64 the channel queue was faster. Each row moved 1,000,000 items with no item lost. The numbers change from run to run, so compare them with several runs on your own machine.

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

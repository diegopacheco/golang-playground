<p align="center"><img src="assets/logo.png" width="620" alt="profiling-trace-fun"></p>

`profiling-trace-fun` is a CLI with a deliberately slow workload and a fixed one that gives the same result. It builds a CSV report of order lines and totals per category. The slow version concatenates strings in a loop, holds one mutex while scoring each item, and allocates on every step. `-cpuprofile`, `-memprofile` and `-trace` write `runtime/pprof` and `runtime/trace` files, so you can find each problem with `go tool pprof` and `go tool trace`, then run `-fixed` and see it gone. Standard library only.

## How it Works?

- `internal/workload` makes item `i` from its index (category `i % 5`, amount `i*7919 % 1000`), so both versions see the same data.
- Each item gets a score: 8 rounds of CRC32 over `category:amount:round`. The total per category and the CRC32 of the report make up the `Result`.
- `Slow`: every worker locks one `sync.Mutex`, builds the map key with `fmt.Sprint`, and scores inside the lock, with a new `[]byte(fmt.Sprintf(...))` per round. Then it builds the report with `report += fmt.Sprintf(...)`, which copies the whole string on every line.
- `Fixed`: every worker keeps its own `[5]int` totals and one reused `[]byte`, with no lock. The totals are summed after `wg.Wait()`. The report goes into a `strings.Builder` sized up front with `Grow`.
- `internal/profile.Start` starts the CPU profile and the trace, and returns a `stop` func. `stop` ends them in reverse order and then writes the `allocs` heap profile.
- `main.go` checks nothing at run time: the tests prove `Slow` and `Fixed` return equal `Result` values.

## Architecture

![profiling-trace-fun architecture](assets/architecture.png)

The [SVG source](assets/architecture.svg) uses the Caveat font, a wobble filter, pastel boxes and solid arrows.

## Features

- **Three hot spots in one program:** quadratic string concatenation, a mutex held during work, and allocations in the inner loop.
- **Standard profiling flags:** `-cpuprofile`, `-memprofile`, `-trace`, written with `runtime/pprof` and `runtime/trace`; folders are created.
- **`-fixed` switch:** the same input and output, so before and after profiles compare like for like.
- **Equality and allocation tests:** the fix must not change the result, and must allocate at least 20x less.
- **Benchmarks:** `BenchmarkWorkload/slow` and `/fixed` with `-benchmem`.

## Stack

- **Go 1.26:** `sync.WaitGroup.Go`, `testing.B.Loop`, range over int.
- **Go standard library only:** `runtime/pprof`, `runtime/trace`, `hash/crc32`, `strconv`, `strings.Builder`.

## Contracts

`profiling-trace-fun` prints to stdout and exits non-zero on error.

| Flag | Default | What it does |
|---|---|---|
| `-items` | `50000` | order lines to process |
| `-workers` | `GOMAXPROCS` | goroutines that score items |
| `-fixed` | `false` | run the optimized version |
| `-cpuprofile` | none | write a CPU profile, such as `.run/cpu.pprof` |
| `-memprofile` | none | write an `allocs` profile, such as `.run/mem.pprof` |
| `-trace` | none | write an execution trace, such as `.run/trace.out` |

Output: `mode`, `report` (lines, bytes, crc32), `totals` per category, `elapsed`, and one line per profile file written.

## Key data structures and design decisions

- **`Result{Lines, Bytes, Checksum, Totals [5]int}` is comparable:** tests use `slow != fixed`, no deep compare needed.
- **Workers take items `w, w+n, w+2n...`:** no shared index and no channel, so the only shared state in `Slow` is the mutex and the map.
- **Per worker totals in `Fixed`:** each goroutine writes `partial[w]` once at the end, so there is no lock and no false sharing in the hot loop.
- **`-memprofile` writes the `allocs` profile, not `heap`:** the problem is allocation volume, which `-sample_index=alloc_space` shows; the live heap at exit is small in both versions.
- **`profile.Start` stops what it already started when a later step fails:** a failed `-trace` path must not leave CPU profiling running. A test checks this.
- **CPU profiles for the README were taken without `-trace`:** tracing at the same time adds runtime noise to the CPU profile.

## How to run

```bash
scripts/setup.sh
scripts/cli.sh -cpuprofile .run/slow/cpu.pprof -memprofile .run/slow/mem.pprof -trace .run/slow/trace.out
scripts/cli.sh -fixed -cpuprofile .run/fixed/cpu.pprof -memprofile .run/fixed/mem.pprof -trace .run/fixed/trace.out
go tool pprof -top bin/profiling-trace-fun .run/slow/cpu.pprof
go tool pprof -top -sample_index=alloc_space bin/profiling-trace-fun .run/slow/mem.pprof
go tool trace .run/slow/trace.out
```

`go tool trace` opens a page in the browser. Look at "Goroutine analysis" for `workload.Slow.func1` (time blocked on sync) and at "Synchronization blocking profile". The same data as text:

```bash
go tool trace -pprof=sync .run/slow/trace.out > .run/slow/sync.pprof
go tool pprof -top -focus workload .run/slow/sync.pprof
```

## Tests

```bash
scripts/test-all.sh
```

It runs `bash -n` on every script, `gofmt`, `go vet`, `unit-test.sh` (`go test -race`), `bench-test.sh`, then a smoke run that writes all three files and reads the CPU profile with `go tool pprof`. The tests check that:

- `Slow` and `Fixed` return the same `Result` for 0 items, 1 worker, more workers than items, uneven splits and 0 workers;
- `Fixed` gives the same totals for 1, 2, 3, 8 and 32 workers, so no partial total is lost in the merge;
- `Fixed` allocates at least 20x less than `Slow` (`testing.AllocsPerRun`);
- the CPU and allocs files are gzipped pprof and the trace starts with the Go trace header;
- a failed `Start` leaves no CPU profile running;
- the CLI prints the same report and totals line in both modes.

## Results

Runs on an Apple M4 Max; timings change with the machine. The module prefix is trimmed from function names.

`scripts/cli.sh` and `scripts/cli.sh -fixed`:

```
mode:    slow (items=50000 workers=16)
report:  50000 lines, 773390 bytes, crc32 8d21fc10
totals:  books=3945000 games=3885200 food=3990000 tools=3928200 music=4012000
elapsed: 1.163s

mode:    fixed (items=50000 workers=16)
report:  50000 lines, 773390 bytes, crc32 8d21fc10
totals:  books=3945000 games=3885200 food=3990000 tools=3928200 music=4012000
elapsed: 3ms
```

Benchmarks (`scripts/bench-test.sh`, 5000 items, 8 workers):

```
BenchmarkWorkload/slow-16         	      20	  17357681 ns/op	194636895 B/op	  183584 allocs/op
BenchmarkWorkload/fixed-16        	      20	    257456 ns/op	  200095 B/op	      32 allocs/op
```

### CPU, before (`go tool pprof -top`, slow, 50k items)

```
Type: cpu
Duration: 1.40s, Total samples = 2.03s (144.83%)
Showing nodes accounting for 1.95s, 96.06% of 2.03s total
Dropped 27 nodes (cum <= 0.01s)
Showing top 10 nodes out of 80
      flat  flat%   sum%        cum   cum%
     0.52s 25.62% 25.62%      0.52s 25.62%  runtime.pthread_cond_wait
     0.38s 18.72% 44.33%      0.38s 18.72%  runtime.madvise
     0.36s 17.73% 62.07%      0.36s 17.73%  runtime.pthread_cond_signal
     0.24s 11.82% 73.89%      0.24s 11.82%  runtime.kevent
     0.14s  6.90% 80.79%      0.14s  6.90%  runtime.pthread_kill
     0.14s  6.90% 87.68%      0.14s  6.90%  runtime.usleep
     0.09s  4.43% 92.12%      0.09s  4.43%  runtime.memmove
     0.03s  1.48% 93.60%      0.03s  1.48%  runtime.pthread_cond_timedwait_relative_np
     0.03s  1.48% 95.07%      0.03s  1.48%  runtime.typePointers.next
     0.02s  0.99% 96.06%      0.04s  1.97%  runtime.scanblock
```

The slow run spends almost all its CPU in the runtime: `madvise`, `pthread_cond_*` and `kevent` are the garbage collector and the scheduler waking threads, and `memmove` is `report += ...` copying the string. User code barely shows up; the allocations are the cost.

### CPU, after (`-fixed`, 5M items so the profile has samples; 50k items finish in 3ms)

```
Type: cpu
Duration: 303.34ms, Total samples = 700ms (230.76%)
Showing nodes accounting for 600ms, 85.71% of 700ms total
Showing top 8 nodes out of 29
      flat  flat%   sum%        cum   cum%
     190ms 27.14% 27.14%      190ms 27.14%  runtime.memmove
      70ms 10.00% 37.14%       70ms 10.00%  hash/crc32.ieeeUpdate
      70ms 10.00% 47.14%      230ms 32.86%  internal/strconv.AppendInt
      60ms  8.57% 55.71%      330ms 47.14%  internal/workload.appendKey
      60ms  8.57% 64.29%       70ms 10.00%  hash/crc32.init.OnceFunc.func4
      50ms  7.14% 71.43%      590ms 84.29%  internal/workload.fixedScore
      50ms  7.14% 78.57%      210ms 30.00%  hash/crc32.ChecksumIEEE
      50ms  7.14% 85.71%      160ms 22.86%  internal/strconv.AppendUint
```

Now the profile shows the real work: `fixedScore`, `appendKey`, `strconv.AppendInt` and CRC32.

### Allocations, before and after (`-sample_index=alloc_space`, 50k items)

```
Type: alloc_space
Showing nodes accounting for 18.05GB, 99.80% of 18.09GB total
Dropped 56 nodes (cum <= 0.09GB)
      flat  flat%   sum%        cum   cum%
   18.05GB 99.80% 99.80%    18.06GB 99.84%  internal/workload.Slow
         0     0% 99.80%    18.07GB 99.86%  main.main
         0     0% 99.80%    18.07GB 99.86%  main.run
         0     0% 99.80%    18.07GB 99.86%  runtime.main
```

```
Type: alloc_space
Active filters:
   focus=workload
Showing nodes accounting for 2.78MB, 25.51% of 10.89MB total
Showing top 4 nodes out of 9
      flat  flat%   sum%        cum   cum%
    1.50MB 13.78% 13.78%     1.50MB 13.78%  internal/workload.Fixed.func1
    1.28MB 11.73% 25.51%     1.28MB 11.73%  internal/bytealg.MakeNoZero
         0     0% 25.51%     1.28MB 11.73%  internal/workload.Fixed
         0     0% 25.51%     1.28MB 11.73%  main.main
```

18 GB allocated by `workload.Slow` for a 773 KB report, against about 1.5 MB in `workload.Fixed` (the rest of the 10.89 MB total is the profiler and tracer buffers).

### Mutex wait from the trace (`go tool trace -pprof=sync`, `-focus workload`)

Slow:

```
Type: delay
Active filters:
   focus=workload
Showing nodes accounting for 670.84ms, 24.19% of 2773.26ms total
Dropped 10 nodes (cum <= 13.87ms)
Showing top 4 nodes out of 7
      flat  flat%   sum%        cum   cum%
  619.37ms 22.33% 22.33%   619.37ms 22.33%  sync.(*Mutex).Lock
   51.46ms  1.86% 24.19%    51.46ms  1.86%  sync.(*WaitGroup).Wait
         0     0% 24.19%    53.09ms  1.91%  internal/workload.Slow
         0     0% 24.19%   619.37ms 22.33%  internal/workload.Slow.func1
```

Fixed:

```
Type: delay
Active filters:
   focus=workload
Showing nodes accounting for 1.63ms, 100% of 1.63ms total
      flat  flat%   sum%        cum   cum%
    1.63ms   100%   100%     1.63ms   100%  sync.(*WaitGroup).Wait
         0     0%   100%     1.63ms   100%  internal/workload.Fixed
         0     0%   100%     1.63ms   100%  main.main
         0     0%   100%     1.63ms   100%  main.run
```

The slow workers wait 619 ms in total on `sync.(*Mutex).Lock`. The fixed version has no lock, and the only wait is `WaitGroup.Wait` in the caller.

## Scripts

All scripts live in `scripts/` and run from any directory of the repository.

| Script | What it does |
|---|---|
| `./scripts/setup.sh` | Downloads modules and builds the binary |
| `./scripts/build-all.sh` | Builds `bin/profiling-trace-fun` |
| `./scripts/cli.sh` | Runs the CLI, passing every flag through |
| `./scripts/test-all.sh` | Runs every check, test suite and a profile smoke run |
| `./scripts/unit-test.sh` | Runs the unit tests with `-race` |
| `./scripts/bench-test.sh` | Runs the slow vs fixed benchmarks with `-benchmem` |

```bash
./scripts/setup.sh
./scripts/build-all.sh
./scripts/cli.sh -cpuprofile .run/cpu.pprof
./scripts/test-all.sh
```

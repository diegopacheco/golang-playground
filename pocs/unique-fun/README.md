<p align="center"><img src="assets/logo.png" width="620" alt="unique-fun"></p>

`unique-fun` compares plain `string` fields with `unique.Handle[string]` fields when parsing a large log with few distinct values. It generates 1M log lines with 16 hosts and 4 levels, parses them both ways, and prints a table with allocations, retained heap (from `runtime.MemStats`) and the time of one compare pass. Go benchmarks show the same comparison. Standard library only.

## How it Works?

- `internal/logsynth` writes `host level request N served` lines into a `bytes.Buffer`, using a seeded PCG so every run gets the same log.
- `internal/entries.ParsePlain` reads each line and makes a new `string` for the host and for the level. That is 2 allocations per line, even though there are only 20 distinct values.
- `internal/entries.ParseInterned` calls `unique.Make(string(bytes))` instead. The `unique` package keeps one canonical copy per value, and each entry stores two 8-byte handles.
- `internal/measure.Heap` runs `runtime.GC`, reads `MemStats`, builds the slice, runs `runtime.GC` again and reports the `Mallocs` and `HeapAlloc` deltas. Since the result is still in use, the delta is the memory it keeps.
- `internal/measure.Time` averages N passes of `CountPlain` vs `CountInterned`. Strings are compared byte by byte (the hosts share a 43-byte prefix). Handles are compared as pointers.
- `main.go` checks that both counts are equal before printing the table, so a faster but wrong result would fail.

## Architecture

![unique-fun architecture](assets/architecture.png)

The [SVG source](assets/architecture.svg) uses the Caveat font, a wobble filter, pastel boxes and solid arrows.

## Features

- **Synthetic log:** 1M lines (configurable), reproducible from a seed, with low-cardinality host and level fields.
- **Two parsers:** the same scanner feeds a `string` version and a `unique.Handle[string]` version.
- **Memory table:** allocations and retained heap for each version, read from `runtime.MemStats`.
- **Compare timing:** average time to count `host=X level=ERROR` matches in all entries.
- **Go benchmarks:** `BenchmarkParse` and `BenchmarkCompare` with `-benchmem`.

## Stack

- **Go 1.26:** `unique` package (added in Go 1.23) and `testing.B.Loop`.
- **Go standard library only:** `unique`, `runtime`, `math/rand/v2`, `text/tabwriter`, `bufio`.

## Contracts

`unique-fun` is a CLI. It prints to stdout and exits non-zero on error.

| Flag | Default | What it does |
|---|---|---|
| `-lines` | `1000000` | synthetic log lines to generate |
| `-rounds` | `20` | compare passes to average |
| `-seed` | `42` | random seed for the log |

Output: a log summary line, the query line, a table with `representation · allocs · retained heap · compare pass · matches`, then `retained heap saved` and `compare speedup`.

## Key data structures and design decisions

- **`Plain{Host, Level string}` vs `Interned{Host, Level unique.Handle[string]}`:** the same shape, so the only difference is the field type.
- **Parse from `[]byte`:** each `string(bytes)` copies, which is what a real log parser does. If the strings came from a constant table they would share memory, and the comparison would be unfair.
- **Hosts share a long prefix and differ at the end:** `checkout.prod.us-east-1.cluster.local.node-07`. String equality has to read the whole value; handle equality is one pointer compare.
- **`measure.Heap` is generic (`func Heap[T any](build func() (T, error))`):** it returns the built value, so the value stays alive while it is measured.
- **The log buffer is kept alive with `runtime.KeepAlive` until both measurements are done:** otherwise its 70 MiB is freed during the second measurement and makes the heap delta negative. This happened during development.
- **Malformed lines return `ErrMalformed` with the line number,** for both parsers.

## How to run

```bash
scripts/setup.sh
scripts/run.sh
scripts/run.sh -lines 200000 -rounds 50
```

## Tests

```bash
scripts/test-all.sh
```

It runs `bash -n` on every script, `gofmt`, `go vet`, `go test -race`, the benchmarks with `-benchtime 20x`, builds the binary and runs it on 50k lines. The tests check that:

- both representations give the same count for every host, so interning never changes query results;
- equal text from separate allocations gives equal handles;
- interning keeps less than half the heap of plain strings on 100k lines;
- the generator is reproducible and only uses the small fixed set of hosts and levels.

## Results

`scripts/run.sh` (timings depend on the machine and its load):

```
building bin/unique-fun
log: 1000000 lines, 70.0 MiB, 16 hosts x 4 levels
query: host=checkout.prod.us-east-1.cluster.local.node-07 level=ERROR, 20 compare passes

         representation   allocs  retained heap  compare pass  matches
                 string  2000048       84.1 MiB       9.778ms    15743
  unique.Handle[string]      198       16.9 MiB       1.653ms    15743

retained heap saved: 80%
compare speedup: 5.9x
```

Benchmarks (`go test -run '^$' -bench . -benchmem -benchtime 20x ./internal/entries`, Apple M4 Max):

```
BenchmarkParse/string-16         	      20	   1447662 ns/op	 2011120 B/op	   20021 allocs/op
BenchmarkParse/unique-16         	      20	   1579267 ns/op	  670373 B/op	      27 allocs/op
BenchmarkCompare/string-16       	      20	    808638 ns/op	       0 B/op	       0 allocs/op
BenchmarkCompare/unique-16       	      20	    166183 ns/op	       0 B/op	       0 allocs/op
```

What this shows: interning cuts allocations from 2 per line to almost none (the compiler does not heap-allocate the `string(bytes)` passed to `unique.Make`), keeps about 80% less heap, and compares about 5x faster. Parsing with `unique.Make` is a little slower (10 to 15% in these runs) because each call looks up the value in the internal map.

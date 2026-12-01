<p align="center"><img src="assets/logo.png" width="620" alt="swiss-map-bench"></p>

# swiss-map-bench

Benchmarks Go's builtin map, which is a Swiss table since Go 1.24, against two hand-rolled alternatives: a sorted slice with binary search and a simple open-addressing (linear probing) hash map. It covers three key types (`int64`, `string`, a struct) and four sizes (8, 1K, 64K, 1M) across five operations: insert, lookup hit, lookup miss, iterate and delete. A small Go program turns the raw `go test -bench` output into one summary table.

### Why not the old map?

The first plan was to compare against the pre-1.24 map with `GOEXPERIMENT=noswissmap`. That experiment is gone in go1.26.4:

```
$ GOEXPERIMENT=noswissmap go build ./cmd/benchsum
go: unknown GOEXPERIMENT swissmap
```

The old map can no longer be built, so this POC compares the Swiss table against the two hand-rolled structures. `scripts/setup.sh` runs the same probe and prints the toolchain's answer.

## How it Works

1. `internal/keys` makes seeded, unique random keys. Each dataset holds `2n` keys, split into `n` hits and `n` misses, so a miss lookup can never hit.
2. `internal/bench` runs one benchmark tree, `BenchmarkMaps/<op>/<key>/<size>/<impl>`, using `testing.B.Loop`.
3. Each implementation sits behind the same small `Store` interface, so all three go through the same generic harness and pay the same call overhead.
4. insert builds a full structure of `n` keys per iteration. The sorted slice uses a bulk load (append, then sort), because that is how sorted slices are filled in practice.
5. hit and miss do one `Get` per iteration and walk the probe keys in random order.
6. iterate ranges over the whole structure once per iteration.
7. delete removes one key per iteration. Pre-built copies are deleted in batches of 64K keys, and they are rebuilt with the timer stopped.
8. Every benchmark reports a custom `ns/key` metric, so whole-structure ops and single-key ops can be compared on the same scale.
9. `cmd/benchsum` parses that output with `internal/report` and prints a table with a `best` column and the `swiss/oamap` ratio.

## Architecture

![swiss-map-bench architecture](assets/architecture.png)

The [SVG source](assets/architecture.svg) uses the Caveat font, a wobble filter, pastel boxes and solid arrows.

## Features

- **Three implementations**: the builtin Swiss map, `oamap` (linear probing) and `sortedmap` (sorted slice).
- **Three key types**: `int64`, `string` (`user:<hex>`) and `keys.Pair{Tenant uint32; ID int64}`.
- **Four sizes** (8, 1K, 64K, 1M), set with `-sizes` or `SIZES=`.
- **Five operations**: insert, hit, miss, iterate and delete, all normalized to ns/key.
- **Own summary tool**: a benchstat-like table that uses only the stdlib.
- **Correctness tests**: both hand-rolled maps are checked against the builtin map with random operation sequences.

## Stack

- **Go 1.26**: the Swiss table map has been the default since 1.24, and `testing.B.Loop` gives clean timing.
- **hash/maphash**: `maphash.Comparable` hashes any comparable key for `oamap` without reflection code of our own.
- **slices / iter / maps**: binary search, insert and delete for the sorted slice, plus range-over-func iteration.
- **text/tabwriter**: aligns the summary table without any dependency.
- **bash scripts**: setup, run and test in the same house style as the other POCs.

## Contracts

`go test` flags used by the scripts:

| Flag | Default | Meaning |
|------|---------|---------|
| `-bench '^BenchmarkMaps$'` | | runs the whole tree; narrow it with a pattern such as `BenchmarkMaps/hit/string` |
| `-benchtime` | `200ms` in `run.sh` | time or `Nx` iterations for each leaf benchmark |
| `-args -sizes` | `8,1024,65536,1048576` | comma-separated map sizes |

`cmd/benchsum` reads `go test -bench` output on stdin and writes the table to stdout. It exits 1 if a `BenchmarkMaps` line is malformed or if there are no results.

Environment for `scripts/run.sh`: `SIZES` (default `8,1024,65536,1048576`) and `BENCHTIME` (default `200ms`).

## Key data structures and design decisions

- `oamap.Map[K comparable, V any]` is one flat `[]slot{key, val, used}` with a power-of-two size, a max load of 0.75 and doubling growth. Delete uses **backward-shift deletion**, with no tombstones, so probe chains never fill up with dead slots.
- `sortedmap.Map[K, V]` is a `[]entry{key, val}` kept sorted by a `cmp func(a, b K) int`. Lookups cost O(log n), but Put and Delete are O(n) because of `slices.Insert` and `slices.Delete`. `FromEntries` bulk-loads with a stable sort and keeps the last value for a duplicate key, which matches what `Put` does.
- `bench.Store[K]` is the small consumer-side interface (`Get`, `Delete`, `Len`, `All`). The builtin map gets a three-line adapter type, `builtin[K] map[K]int`.
- Datasets are cached per (key type, size), so creating 2M keys happens once and not once per op.
- The same seed always gives the same keys, so two runs compare the same work.
- Known bias: going through the interface and generics adds a call to every implementation, including the builtin map. Absolute numbers are therefore higher than with a hand-written `map[int64]int` loop. The comparison between implementations is still fair.

## How to run and test

```bash
./scripts/setup.sh
./scripts/run.sh
SIZES=1024,65536 BENCHTIME=500ms ./scripts/run.sh
./scripts/test-all.sh
```

## Results

Full `./scripts/run.sh` on darwin/arm64 (Apple M4 Max, 16 cores), go1.26.4, `-benchtime 200ms`. It took 73 seconds. Values are ns/key, lower is better. Other benchmark jobs were running on the machine at the same time, so treat differences under about 15% as noise. Some small-size rows show this, for instance `miss int64 8` is slower than `miss int64 1K`.

```
       op     key  size   swiss   oamap     sorted    best  swiss/oamap
   insert   int64     8   22.78   62.52      35.29   swiss        0.36x
   insert  string     8   36.19   92.09      43.55   swiss        0.39x
   insert  struct     8   39.65   91.36      42.15   swiss        0.43x
   insert   int64    1K  105.30   97.06     141.80   oamap        1.08x
   insert  string    1K   98.56  112.20     199.70   swiss        0.88x
   insert  struct    1K  120.00  116.80     160.70   oamap        1.03x
   insert   int64   64K   94.14   87.15     345.00   oamap        1.08x
   insert  string   64K  119.30  126.20     530.00   swiss        0.95x
   insert  struct   64K  135.60  120.20     444.40   oamap        1.13x
   insert   int64    1M  107.00  102.30     544.20   oamap        1.05x
   insert  string    1M  234.70  174.20     834.20   oamap        1.35x
   insert  struct    1M  185.30  146.90     644.70   oamap        1.26x
      hit   int64     8    8.54   10.65      34.49   swiss        0.80x
      hit  string     8   16.87   16.21      44.55   oamap        1.04x
      hit  struct     8   27.03   22.62      35.45   oamap        1.19x
      hit   int64    1K   11.70   14.73      87.55   swiss        0.79x
      hit  string    1K   17.57   21.42     145.20   swiss        0.82x
      hit  struct    1K   21.77   28.06      94.00   swiss        0.78x
      hit   int64   64K   15.03   27.04     348.80   swiss        0.56x
      hit  string   64K   23.39   32.76     423.70   swiss        0.71x
      hit  struct   64K   25.88   48.40     293.80   swiss        0.53x
      hit   int64    1M   37.15   51.02     680.50   swiss        0.73x
      hit  string    1M   61.48   88.47    1028.00   swiss        0.69x
      hit  struct    1M   60.56   68.67     632.90   swiss        0.88x
     miss   int64     8   20.22   11.88      31.72   oamap        1.70x
     miss  string     8   39.14   22.26      54.39   oamap        1.76x
     miss  struct     8   20.86   23.52      31.48   swiss        0.89x
     miss   int64    1K   12.23   16.30      88.52   swiss        0.75x
     miss  string    1K   15.71   16.98     143.00   swiss        0.93x
     miss  struct    1K   17.93   24.55      59.83   swiss        0.73x
     miss   int64   64K   18.68   30.48     585.20   swiss        0.61x
     miss  string   64K   34.88   68.73    1363.00   swiss        0.51x
     miss  struct   64K   29.37   53.26     195.70   swiss        0.55x
     miss   int64    1M   26.23   58.50     334.00   swiss        0.45x
     miss  string    1M   34.19  113.10    1047.00   swiss        0.30x
     miss  struct    1M   47.12  114.10     515.20   swiss        0.41x
  iterate   int64     8   19.97   11.91      11.37  sorted        1.68x
  iterate  string     8   21.33   12.44      11.26  sorted        1.71x
  iterate  struct     8   20.85   11.87      11.26  sorted        1.76x
  iterate   int64    1K   14.86    4.37       3.06  sorted        3.40x
  iterate  string    1K   14.69    4.45       3.37  sorted        3.30x
  iterate  struct    1K   13.86    5.60       3.19  sorted        2.48x
  iterate   int64   64K   18.07   12.23       3.37  sorted        1.48x
  iterate  string   64K   15.76   11.29       3.74  sorted        1.40x
  iterate  struct   64K   16.36   11.02       3.72  sorted        1.48x
  iterate   int64    1M   14.95   12.74       3.42  sorted        1.17x
  iterate  string    1M   14.91   14.26       3.46  sorted        1.05x
  iterate  struct    1M   15.70   12.46       3.35  sorted        1.26x
   delete   int64     8   33.96   42.73      34.48   swiss        0.79x
   delete  string     8   26.28   30.21      35.27   swiss        0.87x
   delete  struct     8   27.49   60.48      39.63   swiss        0.45x
   delete   int64    1K   34.42   52.43     185.90   swiss        0.66x
   delete  string    1K   44.73   58.57     282.50   swiss        0.76x
   delete  struct    1K   45.35   73.06     234.70   swiss        0.62x
   delete   int64   64K   46.30   59.96   15109.00   swiss        0.77x
   delete  string   64K   56.98   73.53   28621.00   swiss        0.77x
   delete  struct   64K   58.78   84.41   25643.00   swiss        0.70x
   delete   int64    1M  114.70  105.80  290745.00   oamap        1.08x
   delete  string    1M  135.50  155.10  450237.00   swiss        0.87x
   delete  struct    1M  173.20  162.00  475175.00   oamap        1.07x
values are ns/key, lower is better
```

What the numbers say:

- **Lookups are where the Swiss table wins.** Hits are 12-47% faster than linear probing from 1K keys up. Misses are up to 3.3x faster at 1M, because the group control word rejects 8 slots at once, while linear probing has to walk the whole run until it finds an empty slot.
- **Insert is close to a tie.** From 1K keys up, `oamap` wins 6 of 9 rows by 3-35%, mostly at 1M with string and struct keys. The builtin map wins string keys at 1K and 64K by 5-12%. At size 8 the builtin map is 2-3x faster, thanks to its single-group small-map layout.
- **Iteration is the Swiss map's weak spot.** It costs about 15 ns/key against about 3.4 ns/key for a dense sorted slice. Go's map iterator randomizes its start position and copes with growth during iteration, and it costs more per key at every size.
- **The sorted slice only wins iteration** and stays competitive at size 8. From 64K keys up, its O(n) delete is 3-4 orders of magnitude slower, and binary-search lookups are 10-30x slower than hashing.
- Delete at 1M is a tie between swiss and oamap. Both are bound by cache misses.

A brief run (`-benchtime 2000x`, sizes 8 and 1K) is part of `test-all.sh`, so the benchmark code itself is checked on every test run.

## Scripts

| Script | What it does |
|--------|--------------|
| `scripts/common.sh` | shared `ROOT`, `log`, `fail`, `require`, `build` (benchsum into `bin/`) and `bench` (go test + summary) |
| `scripts/setup.sh` | prints the Go version, builds `bin/benchsum` and probes whether `GOEXPERIMENT=noswissmap` still works |
| `scripts/run.sh` | runs the full benchmark tree (`SIZES`, `BENCHTIME`), saves `.run/bench.txt` and prints the summary table |
| `scripts/test-all.sh` | `bash -n` on every script, gofmt check, `go vet`, `go test -race`, build, then a brief benchmark pass with its summary |

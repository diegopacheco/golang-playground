<p align="center"><img src="assets/logo.png" width="620" alt="sync-pool-fun"></p>

`sync-pool-fun` renders JSON-like records with a `sync.Pool` of `*bytes.Buffer` and without one, then compares them. The CLI renders 200k records both ways, reads allocations and allocated bytes from `runtime.MemStats`, checks that both outputs have the same SHA-256, and shows two pool rules: reset a buffer before `Put`, and drop buffers that grew too big. Go benchmarks with `b.Loop` and `-benchmem` show the same comparison. Standard library only.

## How it Works?

- `internal/record.Generate` builds the records once. One record in `-big-every` has a 128 KiB note, so some buffers grow past the pool limit.
- `internal/render.Write` writes one record into a `*bytes.Buffer` with `strconv.Append*` on `buf.AvailableBuffer()`, so writing allocates nothing by itself.
- `render.Plain` makes a `new(bytes.Buffer)` per record. It grows from empty each time, which is about 4 allocations per record.
- `render.Pooled` takes a buffer from the pool, writes, copies it out with `WriteTo` and gives it back.
- `internal/bufpool.Pool.Put` drops a buffer whose capacity is over `-max-cap` and counts it. Otherwise it calls `Reset` and puts it back.
- `internal/measure.Run` runs `runtime.GC`, reads `MemStats`, renders, and reports the `Mallocs` and `TotalAlloc` deltas and the time.
- `main.go` renders into a `sha256` hash both times, so the output is never kept and both sides do the same work.
- The Reset section renders record 0, puts the buffer back, gets a buffer and renders record 1: once with `bufpool`, once with a raw `sync.Pool` and no `Reset`.

## Architecture

![sync-pool-fun architecture](assets/architecture.png)

The [SVG source](assets/architecture.svg) uses the Caveat font, a wobble filter, pastel boxes and solid arrows.

## Features

- **Pooled vs plain table:** allocations, allocations per record, MiB allocated, time and SHA-256 of the output.
- **Same output check:** both outputs hash to the same value, so pooling never changes what gets written.
- **Reset before Put:** shows the old record still in the buffer when `Reset` is skipped.
- **Oversized buffers dropped:** a buffer that grew past `-max-cap` is not kept, so one big record does not keep a big buffer alive in the pool.
- **Benchmarks:** `BenchmarkRender/plain` and `BenchmarkRender/pooled` with `b.Loop` and `-benchmem`.

## Stack

- **Go 1.26:** `sync.Pool`, `bytes.Buffer.AvailableBuffer`, `testing.B.Loop`, `testing.AllocsPerRun`.
- **Go standard library only:** `runtime`, `crypto/sha256`, `strconv`, `text/tabwriter`.

## Contracts

`sync-pool-fun` is a CLI. It prints the report to stdout and exits non-zero on error.

| Flag | Default | What it does |
|---|---|---|
| `-records` | `200000` | records to render |
| `-big-every` | `1000` | one record in N has a big note, `0` for none |
| `-big-size` | `131072` | bytes in a big note |
| `-max-cap` | `65536` | largest buffer capacity the pool keeps |

Pool API (`internal/bufpool`): `New(maxCap) *Pool`, `Get() *bytes.Buffer`, `Put(b) bool` (false when dropped), `Dropped() int64`.

## Key data structures and design decisions

- **`bufpool.Pool` wraps `sync.Pool`:** the type assertion, the `Reset` and the size check live in one place, so no caller can forget them.
- **`render` depends on a `bufferPool` interface** (`Get`, `Put`) that it defines itself.
- **`Put` resets the buffer, `Get` does not:** a buffer is clean when it goes in, so every `Get` returns an empty buffer.
- **`WriteTo` also empties the buffer:** `bytes.Buffer.WriteTo` drains it and resets it when it is empty, so `render.Pooled` would still write the right output without `Reset`. The bug shows up when code reads `String()` or `Bytes()` instead, which is what the CLI's Reset section does. `TestPut` checks `Reset` directly for that reason.
- **The max capacity check is on `Cap()`, not `Len()`:** a buffer that held a 128 KiB record keeps its 128 KiB array after `Reset`.
- **`-race` drops 1 in 4 pooled items on purpose,** so `TestPooledAllocatesLessThanPlain` asks for at least 2x fewer allocations, not near zero.

## How to run

```bash
./scripts/setup.sh
./scripts/cli.sh
./scripts/cli.sh -records 50000 -big-every 0
./scripts/bench-test.sh
```

## Tests

```bash
./scripts/test-all.sh
```

It runs `bash -n` on every script, `gofmt -l`, `go vet`, `go test -race` and the benchmarks. The tests check that:

- pooled and plain outputs are byte for byte the same, with and without oversized records;
- every rendered line is valid JSON with the right id and the escaped quotes;
- pooled makes at least 2x fewer allocations than plain (`testing.AllocsPerRun`), and plain makes at least one per record;
- `Put` resets a normal buffer, drops an oversized one, counts the drop, and `Get` never returns an oversized or dirty buffer;
- a write error stops rendering at once;
- `measure.Run` counts allocations and bytes and passes errors through.

Removing `b.Reset()` or the capacity check from `Put` makes `TestPut` fail.

## Results

`./scripts/cli.sh` (timings depend on the machine and its load):

```
rendering 200000 records, 1 in 1000 with a 128 KiB note, pool keeps buffers up to 64 KiB

       mode  allocs  allocs/record  bytes allocated   time        sha256
      plain  877895           4.39        147.1 MiB  181ms  a09855aaadc9
  sync.Pool    1596           0.01         53.2 MiB  165ms  a09855aaadc9

same output: true
allocs saved: 99.8%, bytes saved: 63.8%
oversized buffers dropped by Put: 200

Reset before Put, render record 0, put the buffer back, then render record 1:
  with Reset:    {"id":1,"name":"user 1","email":"user1@mail.test","tags":["go","pool"],"score":0.1,"active":false,"note":"regular \"quoted\" note"}
  without Reset: {"id":0,"name":"user 0","email":"user0@mail.test","tags":["go"],"score":0.0,"active":true,"note":"regular \"quoted\" note"}
                 {"id":1,"name":"user 1","email":"user1@mail.test","tags":["go","pool"],"score":0.1,"active":false,"note":"regular \"quoted\" note"}
```

`./scripts/bench-test.sh` (Apple M4 Max):

```
BenchmarkRender/plain-16         	    3159	    372265 ns/op	  500285 B/op	    5387 allocs/op
BenchmarkRender/pooled-16        	    4262	    276831 ns/op	       0 B/op	       0 allocs/op
```

What this shows: with the pool, rendering goes from about 4.4 allocations per record to almost 0, and the benchmark goes to 0 B/op and 0 allocs/op. Both outputs have the same hash. Bytes saved is lower than allocations saved because the 200 big records allocate a new 128 KiB+ buffer every time in both modes: the pool drops those buffers on purpose. Without `Reset`, the buffer still holds record 0 when record 1 is written.

## Scripts

All scripts live in `scripts/` and run from any directory of the repository.

| Script | What it does |
|---|---|
| `./scripts/setup.sh` | Downloads Go modules and builds the binary |
| `./scripts/build-all.sh` | Builds the binary into `bin/` |
| `./scripts/cli.sh` | Builds when needed and runs the CLI, passing every argument through |
| `./scripts/test-all.sh` | Runs bash -n, gofmt, go vet, then every test script |
| `./scripts/unit-test.sh` | Runs the unit tests with `-race` |
| `./scripts/bench-test.sh` | Runs the benchmarks with `-benchmem` |

There is no server and no port, so there is no `ports.env`, `start-all.sh`, `stop-all.sh` or `status.sh`.

```bash
./scripts/setup.sh
./scripts/build-all.sh
./scripts/test-all.sh
./scripts/cli.sh
```

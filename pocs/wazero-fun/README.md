<p align="center"><img src="assets/logo.png" width="620" alt="wazero-fun"></p>

`wazero-fun` runs WebAssembly from Go with [tetratelabs/wazero](https://github.com/tetratelabs/wazero), a runtime written in pure Go. It is built with `CGO_ENABLED=0`. The guest module is also written in Go and built by the Go toolchain (`GOOS=wasip1 GOARCH=wasm`, `//go:wasmexport`), so no other compiler is needed. The host loads the module, calls exported functions, passes strings through linear memory, and gives the guest a host function (`env.log`). It also measures startup and call cost, and compares with `../wasmer-go-fun`.

## How it Works

- `guest/` is its own Go module (so the host's `./...` never builds it for the wrong OS). It exports `add`, `alloc`, `free` and `greet` with `//go:wasmexport` and imports `env.log` with `//go:wasmimport`.
- `scripts/build-guest.sh` builds it with `-buildmode=c-shared` (a WASI *reactor*: `_initialize` runs once, then exports can be called) into `internal/guest/guest.wasm`. The file is committed and embedded with `go:embed`.
- `internal/host.Load` creates a wazero runtime (compiler or interpreter), adds WASI preview1 and a host module `env` with `log(ptr, len)`, then compiles and instantiates the guest with `WithStartFunctions("_initialize")`.
- **Strings:** the host calls `alloc(len)`, writes the bytes with `Memory().Write`, and calls `greet(ptr, len)`. `greet` returns a `uint64` packed as `ptr<<32 | len`. The host reads the result with `Memory().Read` and calls `free` on both buffers. While running, `greet` calls `env.log`, and the host prints it as `[guest] ...`.
- `internal/startup.Measure` times "new runtime + compile + instantiate" and the average cost of one call. It reports the median of N runs for each engine and module. A second module, `sum.wasm` (139 bytes, compiled from Rust, copied from `../wasmer-go-fun`), gives a fair comparison with wasmer.

## Architecture

![wazero-fun architecture](assets/architecture.png)

The [SVG source](assets/architecture.svg) uses the Caveat font, a wobble filter, pastel boxes and solid arrows.

## Features

- **Pure Go host:** `CGO_ENABLED=0` build. The binary links only `libSystem` (macOS) and needs no shared library next to it.
- **Go guest, no extra toolchain:** `//go:wasmexport` / `//go:wasmimport` with plain `go build`.
- **Exported functions:** `add(i32, i32) i32` and `greet(ptr, len) u64`.
- **Strings through linear memory:** an alloc/write/call/read/free protocol. UTF-8 safe, and works for empty and long strings.
- **Host function:** the guest calls `env.log`, which the host implements in Go.
- **Two engines:** the compiler (native code ahead of time) and the interpreter give the same results. Both are timed.
- **Reproducible guest:** `test-all.sh` rebuilds the guest and fails if the committed `guest.wasm` is different from the source.

## Stack

- **Go 1.26:** host and guest. `//go:wasmexport` needs Go 1.24+.
- **tetratelabs/wazero v1.12.0:** the library being explored, a zero-dependency WebAssembly runtime.
- **Playwright (npx):** only used to render the SVGs into PNGs.

## Contracts

| Flag | Default | Meaning |
|---|---|---|
| `-name` | `gopher` | Name passed to the guest `greet` |
| `-runs` | `5` | Startup measurements per engine and module (the median is printed) |
| `-calls` | `100000` | Calls per measurement for the per-call time |

Guest ABI (`internal/guest/guest.wasm`):

| Export / import | Signature | Meaning |
|---|---|---|
| `add` | `(i32, i32) -> i32` | Sum |
| `alloc` | `(u32 size) -> u32 ptr` | Allocates a guest buffer and keeps it alive until `free` |
| `free` | `(u32 ptr)` | Releases a buffer |
| `greet` | `(u32 ptr, u32 len) -> u64` | Returns `ptr<<32 \| len` of `"hello " + upper(name) + " from go wasm"` |
| import `env.log` | `(ptr, u32 len)` | Host prints the guest string |

## Key data structures and design decisions

- **`host.Module`** holds the runtime, the instance and a cache of `api.Function` by name. Looking up `ExportedFunction` on every call cost about 2 µs per call with the compiler engine. Looking it up once brought the per-call time down to about 50-115 ns.
- **Guest buffers live in a `map[uint32][]byte`** inside the guest, so the Go GC in the guest does not free memory the host still plans to read. `alloc(0)` returns a 1-byte buffer so it never gives back a shared zero-size address.
- **Reproducible guest build:** `-trimpath -buildvcs=false`. Without `-buildvcs=false` the wasm includes the git revision, so every commit in the repo would make the committed file look out of date.
- **Packed `uint64` return** avoids a second call or an out-pointer just to return two values.
- **`guest/` is a separate module:** `//go:wasmimport` only compiles for wasm. With its own module, `go vet ./...` and `go test ./...` on the host stay clean, and `test-all.sh` vets the guest with `GOOS=wasip1`.
- **Compiler directives are not comments:** `//go:wasmexport`, `//go:wasmimport` and `//go:embed` are the only `//` lines in the code. The Go toolchain needs them.

## wazero vs wasmer-go (../wasmer-go-fun)

Measured on the same Apple Silicon Mac. The wasmer numbers come from a throwaway probe built outside this repo (not committed, because committing it would add a cgo dependency to this POC).

| | wazero-fun (this POC) | wasmer-go-fun as written | wasmer-go v1.0.4 probe |
|---|---|---|---|
| cgo | no (`CGO_ENABLED=0`) | yes | yes |
| Builds on arm64 macOS | yes | **no**: `go-ext-wasm` v0.3.1 ships an amd64-only `libwasmer.dylib`, so linking fails with "symbol(s) not found for architecture arm64". Newer versions moved to `github.com/wasmerio/wasmer-go`, so the import path in `main.go` no longer resolves | yes |
| Builds with `GOARCH=amd64` (Rosetta) | n/a | yes, prints `42` | n/a |
| Binary size | 9.5 MB static, includes 1.9 MB + 139 B of embedded wasm (about 7.6 MB of host code) | 2.8 MB + 3.6 MB `libwasmer.dylib` next to it | 2.8 MB + 8.9 MB `libwasmer.dylib` next to it |
| Load `sum.wasm` (139 B) | compiler 0.40-0.80 ms, interpreter 0.09-0.19 ms | not measured (Rosetta numbers would not be fair) | 0.39-0.40 ms |
| Per call `sum` | compiler 52-70 ns, interpreter 86-139 ns | not measured | 1.59-1.63 µs (cgo crossing per call) |

Summary: wazero gives a single static binary with no native library and cross-compiles like any Go program. Calls from Go are more than 20x cheaper because they never cross cgo. Loading a tiny module costs about the same. The cost of wazero is compiling large modules: the 1.9 MB Go guest takes 0.47-1.3 s to compile with the compiler engine (interpreter: 46-81 ms). Long-running hosts pay that once, and a `wazero.CompilationCache` can cache it.

## How to run and test

```bash
./scripts/setup.sh
./scripts/run.sh
./scripts/run.sh -name joão -runs 3
./scripts/build-guest.sh
./scripts/test-all.sh
```

Tests:

- `internal/host`: compiler and interpreter give the same `add` and `greet`. UTF-8, empty and 5,000-byte strings round-trip through memory. `env.log` gets the guest message. An unknown export is an error. Bytes that are not wasm are rejected.
- `internal/startup`: both modules can be measured (the Rust one needs no imports). An unknown function fails instead of reporting a fake time. Zero runs is rejected. The median ignores an outlier.

## Results

Real output of `./scripts/run.sh` (Apple Silicon, macOS):

```
== Guest module: 1912392 bytes, built with GOOS=wasip1 GOARCH=wasm
add(5, 37) = 42
[guest] greet called with gopher
greet("gopher") = "hello GOPHER from go wasm"
== Startup, median of 5 runs, 100000 calls each
  module                 engine       load           per call
  go guest (1867 KiB)    compiler     466.882ms      53ns
  go guest (1867 KiB)    interpreter  46.356ms       401ns
  rust sum (139 B)       compiler     395µs          52ns
  rust sum (139 B)       interpreter  92µs           86ns
```

Timings depend on machine load (other builds were running at the same time). Across runs the Go guest took 0.47 s to 1.3 s to compile with the compiler engine.

`./scripts/test-all.sh`:

```
bash syntax
gofmt
go vet host
go vet guest
committed guest.wasm matches guest/ source
unit tests
?   	github.com/diegopacheco/golang-playground/pocs/wazero-fun	[no test files]
?   	github.com/diegopacheco/golang-playground/pocs/wazero-fun/internal/guest	[no test files]
ok  	github.com/diegopacheco/golang-playground/pocs/wazero-fun/internal/host	11.219s
ok  	github.com/diegopacheco/golang-playground/pocs/wazero-fun/internal/startup	1.792s
building bin/wazero-fun
smoke run without cgo
all tests passed
```

## Scripts

All scripts live in `scripts/` and work from any directory. This is a CLI with no services, so there are no start, stop or status scripts.

| Script | What it does |
|---|---|
| `./scripts/setup.sh` | Downloads Go modules, builds the guest and builds `bin/wazero-fun` with `CGO_ENABLED=0` |
| `./scripts/build-guest.sh [out]` | Builds `guest/` into `internal/guest/guest.wasm` (or `out`) with `GOOS=wasip1 GOARCH=wasm -buildmode=c-shared` |
| `./scripts/run.sh` | Builds and runs the host. Extra flags are passed through |
| `./scripts/test-all.sh` | Bash syntax, gofmt, go vet (host and guest), guest reproducibility check, `go test -race`, build and smoke run |

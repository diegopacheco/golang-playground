<p align="center"><img src="assets/logo.png" width="620" alt="weak-pointers-fun"></p>

`weak-pointers-fun` builds a generic cache that the garbage collector can clear on its own, using `weak.Pointer` and `runtime.AddCleanup`. The cache holds values only weakly. When a value has no other references and the GC runs, it is freed, and a cleanup removes its key from the map. The CLI caches 1000 images, keeps 100, and prints the cache size and heap before and after a forced GC. Standard library only.

## How it Works?

- `weakcache.Cache[K, V]` is a mutex plus a `map[K]weak.Pointer[V]`. It never stores a `*V`, so it never keeps a value alive.
- `Put(key, value)` saves `weak.Make(value)` and calls `runtime.AddCleanup(value, c.evict, entry{key, ptr})`. The cleanup argument does not reference the value, which `AddCleanup` requires.
- `Get(key)` calls `ptr.Value()`. If it is `nil`, the value was collected and `Get` reports a miss, even before the cleanup has run.
- After the GC frees a value, the runtime runs `evict` on its cleanup goroutine. `evict` deletes the key only if the map still holds the same weak pointer, so it never removes a newer value put under the same key.
- `collect.Until(ctx, attempts, cond)` calls `runtime.GC()`, checks the condition, and waits a little. It has a fixed retry budget, so the CLI and the tests cannot hang.
- `main.go` renders 1000 images of 64 KiB, puts them all in the cache, keeps strong references to the first 100, then waits until `Len() == 100`.

## Architecture

![weak-pointers-fun architecture](assets/architecture.png)

The [SVG source](assets/architecture.svg) uses the Caveat font, a wobble filter, pastel boxes and solid arrows.

## Features

- **GC-cleared cache:** entries disappear without any manual eviction once their values are unreachable.
- **Key cleanup:** `runtime.AddCleanup` removes the map entry, so the cache does not keep dead keys forever.
- **Safe replacement:** the cleanup for an old value does not delete a new value put under the same key.
- **Bounded GC wait:** `collect.Until` stops with `ErrNotReached` or the context error.
- **CLI report:** cache size and live heap before and after GC, hits for kept images, and a miss for a dropped one.

## Stack

- **Go 1.26:** `weak` package and `runtime.AddCleanup` (added in Go 1.24).
- **Go standard library only:** `weak`, `runtime`, `sync`, `context`, `flag`.

## Contracts

`weak-pointers-fun` is a CLI. It prints to stdout and exits non-zero on error, including when the cache does not shrink to the kept count within the GC budget.

| Flag | Default | What it does |
|---|---|---|
| `-items` | `1000` | images to render and cache |
| `-keep` | `100` | images the program keeps strong references to |
| `-size` | `65536` | pixel bytes per image |
| `-attempts` | `50` | max GC cycles to wait for cleanups |

Go API:

```go
func New[K comparable, V any]() *Cache[K, V]
func (c *Cache[K, V]) Put(key K, value *V)
func (c *Cache[K, V]) Get(key K) (*V, bool)
func (c *Cache[K, V]) Len() int
func Until(ctx context.Context, attempts int, cond func() bool) (int, error)
```

## Key data structures and design decisions

- **`map[K]weak.Pointer[V]`:** a weak pointer is comparable, which is how `evict` checks that the entry is still the one it was registered for.
- **`entry[K, V]{key, ptr}` as the cleanup argument:** it holds the key and the weak pointer, never the value. If the argument referenced the value, the value would never be collected.
- **`AddCleanup` instead of `SetFinalizer`:** cleanups do not bring the object back to life, a value can have several of them, and they work with any pointer.
- **Mutex on every access:** cleanups run on a separate runtime goroutine, so `evict` runs at the same time as `Get` and `Put`. `go test -race` checks this.
- **Values must not be tiny:** `Image` holds a slice, so it is not batched by the tiny allocator. Tiny pointer-free objects can stay alive together, and their cleanups may run late or never.
- **Background GC is not disabled:** while 62 MiB of images are created the GC already runs, so the "before" size is already below 1000. The CLI says this instead of hiding it.

## How to run

```bash
scripts/setup.sh
scripts/run.sh
scripts/run.sh -items 5000 -keep 10 -size 16384
```

## Tests

```bash
scripts/test-all.sh
```

It runs `bash -n` on every script, `gofmt`, `go vet`, `go test -race`, builds the binary and runs it once. The tests check that:

- a value the caller still holds survives 5 forced GC cycles and is returned as the same pointer;
- a dropped value is removed from the map (`Len() == 0`) within a bounded number of GC cycles;
- with mixed kept and dropped values, only the dropped ones are evicted;
- the cleanup for a replaced value does not delete its replacement (removing the pointer check in `evict` makes this test fail);
- `collect.Until` stops after its attempt budget or on a canceled context.

## Results

`scripts/run.sh`:

```
building bin/weak-pointers-fun
cached 1000 images of 64 KiB, holding strong references to 100
before forced GC: cache size  134, live heap    8.7 MiB (background GC may already have evicted some)
after forced GC:  cache size  100, live heap    6.6 MiB (2 GC cycles)
kept images still served from cache: 100 of 100
lookup of dropped img-0999: hit=false
```

The "before" size changes from run to run (117 to 134 seen) because the background GC runs while the cache is being filled. The "after" size is always exactly the kept count.

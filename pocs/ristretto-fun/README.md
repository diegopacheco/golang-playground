<p align="center"><img src="assets/logo.png" width="620" alt="ristretto-fun"></p>

`ristretto-fun` compares the hit ratio of [dgraph-io/ristretto v2](https://github.com/dgraph-io/ristretto) (generic API) and [erni27/imcache](https://github.com/erni27/imcache), the library used in `../imcache-fub`. Both get the same capacity and the same Zipf workload. It also shows ristretto's cost-based eviction: items with different costs share one `MaxCost` budget. The CLI prints a table of hit ratios per cache size.

## How it Works

- `internal/workload` makes one seeded Zipf sequence (`math/rand/v2`, skew 1.01, 1M accesses over 1M keys). Both caches replay exactly the same keys.
- `internal/hitratio.Measure` replays the keys against a small `Cache` interface (`Get`, `Set`). A hit is counted. A miss is followed by `Set`, like a read-through cache.
- `internal/caches` wraps both libraries to the same capacity `n`:
  - ristretto: `MaxCost=n`, cost 1 per item, `IgnoreInternalCost`, `NumCounters=10n`, and `Wait()` after each `Set`.
  - imcache: `WithMaxEntriesOption(n)`, which is LRU.
- `internal/cost.Fill` sends items with costs 5, 150 and 20 into a ristretto cache with `MaxCost=100`. It then reports what was kept, what was dropped (rejected or evicted), the cost used and the eviction count.

## Architecture

![ristretto-fun architecture](assets/architecture.png)

The [SVG source](assets/architecture.svg) uses the Caveat font, a wobble filter, pastel boxes and solid arrows.

## Features

- **Same workload for both caches:** a seeded Zipf sequence, generated once and replayed against each cache.
- **Hit ratio table:** one row per capacity (`-sizes`), with the difference in percentage points.
- **Cost-based eviction:** cheap and expensive items share one budget. An item that costs more than `MaxCost` is never stored.
- **Tunable:** `-ops`, `-skew`, `-keyspace`, `-seed`, `-sizes`.

## Stack

- **Go 1.26:** `math/rand/v2` has a Zipf generator, so no workload library is needed.
- **dgraph-io/ristretto v2.4.2:** the library being explored. It uses TinyLFU admission plus sampled LFU eviction, and has generic `Cache[K, V]`.
- **erni27/imcache v1.2.1:** the LRU cache it is compared with (see the version note below).
- **Playwright (npx):** only used to render the SVGs into PNGs.

## Contracts

| Flag | Default | Meaning |
|---|---|---|
| `-ops` | `1000000` | Number of Zipf accesses |
| `-skew` | `1.01` | Zipf `s`, must be > 1 |
| `-keyspace` | `1000000` | Number of distinct keys |
| `-seed` | `42` | Random seed |
| `-sizes` | `100,1000,10000,100000` | Cache capacities, one table row each |

| Package | Public surface |
|---|---|
| `internal/workload` | `Zipf{Ops, Skew, Keyspace, Seed}.Keys() ([]uint64, error)` |
| `internal/hitratio` | `Cache` interface, `Measure(c Cache, keys []uint64) float64` |
| `internal/caches` | `NewRistretto(n) (*Ristretto, error)`, `NewImcache(n) *Imcache` |
| `internal/cost` | `Fill(maxCost, []Item) (Result, error)`, `Result{Kept, Dropped, Used, Evicted}` |

## Key data structures and design decisions

- **The `Cache` interface is defined where it is used** (`hitratio`). Each adapter is a few lines, so the measuring loop never sees library types.
- **`Wait()` after every ristretto `Set`:** ristretto `Set` is async and can drop writes when its buffers are full. Waiting makes the table compare *policies* (TinyLFU vs LRU), not buffer drops in a tight single-threaded loop. Without it, ristretto would score lower than its real policy.
- **Same capacity means:** imcache max entries = ristretto `MaxCost` with cost 1 per item.
- **Ristretto numbers move a little between runs** (about ±0.5 pp), because its eviction samples random keys. imcache is deterministic.
- **`cost.Result.Dropped`** = offered minus kept. ristretto `Set` returning `true` does not mean the item is stored: admission happens later in the policy goroutine. The 150-cost item is accepted by `Set`, then rejected because it is bigger than `MaxCost`.

### imcache version note (found while building this)

`../imcache-fub` pins `github.com/erni27/imcache v1.1.0`. With that version, an LRU cache limited to 100 entries held **207,970 entries** after this Zipf workload, and showed a flat ~79% hit ratio at every size. The v1.1.0 LRU queue does not clear `prev`/`next` when a node is removed and then re-added on `Get`, so the list breaks and evictions remove the wrong entries. **v1.2.1** (latest) has a rewritten queue and keeps exactly 100 entries. This POC uses v1.2.1. `TestSmallCacheMissesMoreThanCompulsory` and `TestLRUHitRatioNeverDropsWhenCapacityGrows` would fail against v1.1.0.

## How to run and test

```bash
./scripts/setup.sh
./scripts/run.sh
./scripts/run.sh -skew 1.2 -sizes 50,500,5000
./scripts/test-all.sh
```

Tests:

- `internal/workload`: the same seed gives the same sequence. The top 10 keys get at least 30% of the accesses. Invalid skew or keyspace is rejected.
- `internal/hitratio`: when everything fits, both caches miss only on first access (exact ratio). LRU hit ratio never drops as capacity grows (the inclusion property). A capacity of 100 really evicts in both caches. An empty workload gives 0, not NaN.
- `internal/cost`: 50 items of cost 1 all fit, 50 items of cost 10 keep at most 10, an item over `MaxCost` is never stored, used cost never goes over `MaxCost`, and cost 180 against a budget of 100 forces evictions.

## Results

Real output of `./scripts/run.sh` (Apple Silicon, macOS):

```
== Hit ratio, Zipf skew 1.01, 1000000 ops over 1000000 keys
  capacity   ristretto v2   imcache (LRU)  difference
  100        22.57%         24.35%         -1.78 pp
  1000       44.01%         42.32%         +1.69 pp
  10000      64.55%         60.28%         +4.27 pp
  100000     77.53%         76.82%         +0.70 pp
== Cost-based eviction, MaxCost 100
  offered   10 x cost 5, 1 x cost 150, 4 x cost 20 (total 280)
  kept      6 x cost 5, 3 x cost 20 (total 90)
  dropped   4 x cost 5, 1 x cost 150, 1 x cost 20 (total 190)
  used cost 90 of 100, keys evicted 5
```

What it shows: ristretto beats LRU by up to about 4 pp at mid-size capacities. At the smallest size (100), LRU was slightly better on this workload. At 100,000 entries both are close to the ceiling. For reference, a perfect "keep the top-n keys" cache would hit about 38% / 54% / 70% / 89% on this sequence (measured offline from the same keys). The cost run rejects the 150-cost video, evicts some items to make room, and stays within the 100 budget. Which items survive changes from run to run, because eviction samples random keys.

`./scripts/test-all.sh`:

```
bash syntax
gofmt
go vet
unit tests
?   	github.com/diegopacheco/golang-playground/pocs/ristretto-fun	[no test files]
?   	github.com/diegopacheco/golang-playground/pocs/ristretto-fun/internal/caches	[no test files]
ok  	github.com/diegopacheco/golang-playground/pocs/ristretto-fun/internal/cost	1.166s
ok  	github.com/diegopacheco/golang-playground/pocs/ristretto-fun/internal/hitratio	3.100s
ok  	github.com/diegopacheco/golang-playground/pocs/ristretto-fun/internal/workload	1.174s
building bin/ristretto-fun
smoke run
all tests passed
```

## Scripts

All scripts live in `scripts/` and work from any directory. This is a CLI with no services, so there are no start, stop or status scripts.

| Script | What it does |
|---|---|
| `./scripts/setup.sh` | Downloads Go modules and builds `bin/ristretto-fun` |
| `./scripts/run.sh` | Builds and prints the hit ratio table and the cost run. Extra flags are passed through |
| `./scripts/test-all.sh` | Bash syntax, gofmt, go vet, `go test -race`, build and a small smoke run |

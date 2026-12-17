<p align="center"><img src="assets/logo.png" width="620" alt="io-streaming-fun"></p>

`io-streaming-fun` streams a large generated CSV through a chain of `io.Reader` and `io.Writer` values in a single pass. A producer goroutine writes CSV into an `io.Pipe`, rows are transformed, and the result is gzipped to `.run/orders.csv.gz` while an `io.MultiWriter` also feeds a sha256 hasher and a byte counter. Then the file is read back with `gzip.Reader` and `io.TeeReader` to check the hash. The heap stays at about 4 MiB for 6 MiB or 63 MiB of CSV. Standard library only.

## How it Works?

- `internal/csvgen.Write` writes `id,customer,country,amount_cents` rows with `encoding/csv`, from a seeded PCG so the output (and its hash) is the same on every run.
- `internal/pipeline.Produce` creates an `io.Pipe` and runs the writer in a goroutine. When the writer returns, the goroutine calls `pw.CloseWithError(err)`: a nil error becomes a clean EOF, any other error reaches the reader.
- `internal/rowxform.Copy` reads records with `csv.Reader` (`ReuseRecord`, fixed field count), uppercases the country, turns cents into `123.45` dollars and writes with `csv.Writer`.
- `internal/pipeline.Compress` points `rowxform.Copy` at `io.MultiWriter(gzipWriter, sha256, counter)`. Each transformed byte goes to all three in the same call.
- `internal/pipeline.Verify` opens the file, wraps it in `gzip.Reader`, then `io.TeeReader` into a new sha256 and counter, and counts records with `csv.Reader`. Rows, bytes and hash must all match or it returns `ErrMismatch`.
- `internal/memwatch` samples `runtime.MemStats` on a ticker during the whole run and reports the peak `HeapAlloc`.

## Architecture

![io-streaming-fun architecture](assets/architecture.png)

The [SVG source](assets/architecture.svg) uses the Caveat font, a wobble filter, pastel boxes and solid arrows.

## Features

- **Single pass:** the CSV is never held in memory and never written to disk uncompressed.
- **Back pressure for free:** `io.Pipe` has no buffer, so the producer can only write as fast as gzip consumes.
- **Errors cross the goroutine:** `CloseWithError` turns a producer failure into the reader's error, so a half written file never looks complete.
- **Hash while writing:** `io.MultiWriter` computes sha256 and the byte count without a second read.
- **Verify on read back:** `io.TeeReader` hashes the decompressed bytes while the CSV reader counts rows.
- **Flat memory:** peak heap is printed from `runtime.MemStats` and tested to stay under 12 MiB.

## Stack

- **Go 1.26:** `io.Pipe`, `io.MultiWriter`, `io.TeeReader`, `compress/gzip`, `encoding/csv`, `crypto/sha256`.
- **Go standard library only:** `runtime`, `math/rand/v2`, `text/tabwriter`.

## Contracts

`io-streaming-fun` is a CLI. It prints to stdout and exits non-zero on error, including a hash mismatch.

| Flag | Default | What it does |
|---|---|---|
| `-rows` | `2000000` | CSV rows to generate |
| `-seed` | `42` | random seed for the generated CSV |
| `-out` | `.run/orders.csv.gz` | gzip file to write (the folder is created) |

Input columns: `id,customer,country,amount_cents`. Output columns: `id,customer,COUNTRY,amount_usd`.

## Key data structures and design decisions

- **`Produce(write func(io.Writer) error) io.ReadCloser`:** the producer is just a function, so tests can plug in a writer that fails halfway.
- **The caller closes the reader:** if the transform fails, `src.Close()` makes the producer's next `Write` return `io.ErrClosedPipe`, so the goroutine exits instead of leaking.
- **`Summary{Rows, PlainBytes, GzipBytes, SHA256}` is comparable:** `Verify` compares the whole struct with `!=`.
- **The hash covers the transformed CSV, not the gzip bytes:** the check proves that decompression gives back exactly what was written, independent of the gzip level.
- **`csv.Reader.ReuseRecord`:** one record slice for all rows, which keeps allocations per row small.
- **`Counter` is a 6 line `io.Writer`:** it only adds `len(p)`.

## How to run

```bash
scripts/setup.sh
scripts/cli.sh
scripts/cli.sh -rows 200000
```

## Tests

```bash
scripts/test-all.sh
```

It runs `bash -n` on every script, `gofmt`, `go vet`, `go test -race` and a short CLI run. The tests check that:

- the decompressed file is byte for byte equal to the in-memory transform of the same CSV;
- `Verify` passes on the untouched file, fails with `ErrMismatch` on a valid gzip with other content, and fails on a flipped byte;
- a producer error reaches `Compress` through the pipe (`errors.Is`), instead of a clean EOF;
- closing the reader stops the producer goroutine with `io.ErrClosedPipe`;
- peak heap stays under 12 MiB while streaming 500k rows (15.5 MiB of CSV);
- bad headers, non-numeric or negative amounts and short rows are rejected.

```
--- PASS: TestWriteIsReproducibleValidCSV (0.00s)
--- PASS: TestWriteReportsWriterFailure (0.00s)
ok  	github.com/diegopacheco/golang-playground/pocs/io-streaming-fun/internal/csvgen
--- PASS: TestPeakSeesMemoryHeldWhileWatching (0.02s)
ok  	github.com/diegopacheco/golang-playground/pocs/io-streaming-fun/internal/memwatch
--- PASS: TestRoundTripGivesBackTheTransformedRows (0.21s)
--- PASS: TestVerifyHashCatchesAnyChange (0.08s)
    --- PASS: TestVerifyHashCatchesAnyChange/untouched_file_matches_the_hash_taken_while_writing (0.04s)
    --- PASS: TestVerifyHashCatchesAnyChange/other_content_with_valid_gzip_fails_the_hash (0.04s)
--- PASS: TestVerifyFailsOnCorruptGzip (0.04s)
--- PASS: TestProducerErrorPropagatesThroughThePipe (0.00s)
--- PASS: TestClosingTheReaderStopsTheProducer (0.00s)
--- PASS: TestMemoryStaysFlatWhileStreaming (12.31s)
ok  	github.com/diegopacheco/golang-playground/pocs/io-streaming-fun/internal/pipeline
--- PASS: TestCopyTransformsEveryRow (0.00s)
--- PASS: TestCopyRejectsBadInput (0.00s)
    --- PASS: TestCopyRejectsBadInput/unknown_header_means_the_columns_would_be_mislabeled (0.00s)
    --- PASS: TestCopyRejectsBadInput/amount_that_is_not_a_number_cannot_become_dollars (0.00s)
    --- PASS: TestCopyRejectsBadInput/negative_amount_is_a_corrupt_order (0.00s)
    --- PASS: TestCopyRejectsBadInput/short_row_is_caught_by_csv_field_count (0.00s)
ok  	github.com/diegopacheco/golang-playground/pocs/io-streaming-fun/internal/rowxform
```

## Results

`scripts/cli.sh` and `scripts/cli.sh -rows 200000` (timings depend on the machine and its load):

```
rows                            2000000
output                          .run/orders.csv.gz
csv bytes (transformed)         63.2 MiB
gzip bytes on disk              19.4 MiB (31% of csv)
sha256 while writing            c27c788cb2c3ef8328f96046008010a3662915d96e7a12c20c5f741a5765d0de
sha256 on read back             c27c788cb2c3ef8328f96046008010a3662915d96e7a12c20c5f741a5765d0de
verify                          ok, 2000000 rows and 66222387 bytes match
peak heap (MemStats.HeapAlloc)  3.8 MiB over 774 samples
total allocated                 242.7 MiB in 87 GC cycles
elapsed                         3.876s

rows                            200000
output                          .run/orders.csv.gz
csv bytes (transformed)         6.1 MiB
gzip bytes on disk              1.9 MiB (31% of csv)
sha256 while writing            2d12f05bdd2e5fb8ff01ab892faaff09eafe0244fb43e6dc4612137f4e7d1d72
sha256 on read back             2d12f05bdd2e5fb8ff01ab892faaff09eafe0244fb43e6dc4612137f4e7d1d72
verify                          ok, 200000 rows and 6422266 bytes match
peak heap (MemStats.HeapAlloc)  3.8 MiB over 82 samples
total allocated                 24.4 MiB in 8 GC cycles
elapsed                         405ms
```

What this shows: 10 times more rows (6.1 MiB to 63.2 MiB of CSV) leaves the peak heap at the same 3.8 MiB. Total allocation grows with the data, but the GC frees it as the stream moves on. The hash taken while writing equals the hash taken on read back.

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

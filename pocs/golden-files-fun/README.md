<p align="center"><img src="assets/logo.png" width="620" alt="golden-files-fun"></p>

`golden-files-fun` is a CLI that reads sales rows from a JSON file and renders a report as a text table or a markdown table. Its tests compare the full output with golden files in `testdata/*.golden`. A `-update` flag in the test rewrites them, and a mismatch prints a line diff that shows exactly which lines changed. Standard library only.

## How it Works?

- `sales.Load` decodes the JSON with `DisallowUnknownFields`, rejects bad rows with `ErrInvalid`, computes revenue per row, ranks rows by revenue and sums the totals.
- `render.Write` prints the report as a `text/tabwriter` table or as a markdown table. Pipes inside cells are escaped as `\|`.
- `main_test.go` declares `var update = flag.Bool("update", ...)` and runs 6 table cases (3 inputs x 2 formats) through the same `run(out, cfg)` the CLI uses.
- Each case calls `golden.Compare(path, got, *update)`. With `-update` it writes the file. Without it, it reads the file and returns `ErrMismatch` with a diff when the bytes differ.
- `golden.Diff` is a small LCS line diff: unchanged lines start with two spaces, removed lines with `- `, added lines with `+ `.
- Golden files are plain files in the repo, so a change to the output shows up as a reviewed diff in the pull request.

## Architecture

![golden-files-fun architecture](assets/architecture.png)

The [SVG source](assets/architecture.svg) uses the Caveat font, a wobble filter, pastel boxes and solid arrows.

## Features

- **Two formats:** a text table for the terminal and a markdown table for docs.
- **Golden tests:** the whole output is compared byte by byte, not a few fields.
- **`-update` flag:** `go test . -update` or `scripts/golden-test.sh -update` rewrites every golden file.
- **Readable failures:** the test error names the file and prints a `- want` / `+ got` line diff.
- **Strict input:** unknown JSON fields, empty titles, empty regions and negative numbers are rejected.

## Stack

- **Go 1.26:** `encoding/json`, `text/tabwriter`, `flag` in tests, `slices.SortStableFunc`.
- **Go standard library only:** the diff is about 40 lines in `internal/golden` instead of a diff library.

## Contracts

`golden-files-fun` is a CLI. It prints the report to stdout and exits 1 on error.

| Flag | Default | What it does |
|---|---|---|
| `-in` | `testdata/sales.json` | sales JSON file to render |
| `-format` | `text` | `text` or `md` |

`scripts/cli.sh` runs from the project root, so a relative `-in` path is read from there.

Input JSON:

```json
{
  "title": "Q3 sales by region",
  "rows": [
    { "region": "North", "product": "Widget", "units": 120, "price_cents": 1999 }
  ]
}
```

Go API in `internal/golden`:

```go
var ErrMismatch error

func Compare(path string, got []byte, update bool) error
func Diff(want, got string) string
```

## Key data structures and design decisions

- **`sales.Report{Title, Lines, Units, RevenueCents}`:** money is `int64` cents, so totals never pick up float rounding.
- **Golden tests go through `run(out, cfg)`,** the same function `main` calls, so flag handling, loading and rendering are all covered by one comparison.
- **`render.Format` is a typed constant** (`Text`, `Markdown`) and `ParseFormat` is the only place that reads the string.
- **`golden.Compare` takes `update` as a parameter** instead of reading the flag itself: the flag lives in the test (`flag.Bool`), and `Compare` can be tested with a temp dir.
- **Rows are ranked with a stable sort and tie breakers** (revenue, region, product), because map or input order would make the golden files flaky.
- **The sales input has a product named `Cable | 2m`** so the markdown golden file proves the pipe escape.

## How to run

```bash
scripts/setup.sh
scripts/cli.sh
scripts/cli.sh -format md
scripts/cli.sh -in testdata/single.json -format md
scripts/golden-test.sh -update
```

## Tests

```bash
scripts/test-all.sh
```

It runs `bash -n` on every script, `gofmt`, `go vet`, `go test -race`, `scripts/golden-test.sh` and a CLI smoke run. The tests check that:

- the text and markdown output of `sales.json`, `single.json` and `empty.json` match their golden files byte for byte;
- `-update` writes the file, the next run matches it, and a different output returns `ErrMismatch` with `- v1` and `+ v2` in the message;
- `Diff` marks only the changed lines;
- rows are ranked by revenue with ties broken by region, and totals add up;
- a missing title, a negative unit count, a missing region and an unknown JSON field are rejected;
- an unknown `-format` is rejected before the input is read.

## Results

`scripts/cli.sh`:

```
Q3 sales by region

  region     product  units  unit price    revenue
    West   Gizmo Pro     12     $249.00   $2988.00
   North      Widget    120      $19.99   $2398.80
   South      Gadget     45      $49.50   $2227.50
    East      Widget     80      $19.99   $1599.20
   North      Gadget     30      $49.50   $1485.00
    East  Cable | 2m    300       $3.99   $1197.00
   total                587              $11895.50
```

`scripts/cli.sh -format md` renders as:

# Q3 sales by region

| Region | Product | Units | Unit price | Revenue |
|---|---|--:|--:|--:|
| West | Gizmo Pro | 12 | $249.00 | $2988.00 |
| North | Widget | 120 | $19.99 | $2398.80 |
| South | Gadget | 45 | $49.50 | $2227.50 |
| East | Widget | 80 | $19.99 | $1599.20 |
| North | Gadget | 30 | $49.50 | $1485.00 |
| East | Cable \| 2m | 300 | $3.99 | $1197.00 |
| **Total** | | 587 | | $11895.50 |

When the markdown header was changed from `Unit price` to `Price` without updating the golden file, the test failed with:

```
--- FAIL: TestReportMatchesGoldenFile (0.00s)
    --- FAIL: TestReportMatchesGoldenFile/markdown_escapes_pipes_so_the_table_keeps_5_columns (0.00s)
        main_test.go:39: testdata/sales.md.golden: output differs from golden file (run go test -update to accept)
            --- want
            +++ got
              # Q3 sales by region
              
            - | Region | Product | Units | Unit price | Revenue |
            + | Region | Product | Units | Price | Revenue |
              |---|---|--:|--:|--:|
              | West | Gizmo Pro | 12 | $249.00 | $2988.00 |
              | North | Widget | 120 | $19.99 | $2398.80 |
              | South | Gadget | 45 | $49.50 | $2227.50 |
              | East | Widget | 80 | $19.99 | $1599.20 |
              | North | Gadget | 30 | $49.50 | $1485.00 |
              | East | Cable \| 2m | 300 | $3.99 | $1197.00 |
              | **Total** | | 587 | | $11895.50 |
```

Running `go test . -update` rewrote `testdata/sales.md.golden` and the next run passed. Reverting the header and running `-update` again gave back a file identical to the original.

Tests (`go test -v ./...`):

```
--- PASS: TestReportMatchesGoldenFile (0.00s)
    --- PASS: TestReportMatchesGoldenFile/text_table_ranks_rows_by_revenue_and_totals_them (0.00s)
    --- PASS: TestReportMatchesGoldenFile/markdown_escapes_pipes_so_the_table_keeps_5_columns (0.00s)
    --- PASS: TestReportMatchesGoldenFile/text_with_one_row_still_prints_the_total_line (0.00s)
    --- PASS: TestReportMatchesGoldenFile/markdown_with_one_row (0.00s)
    --- PASS: TestReportMatchesGoldenFile/text_with_no_rows_prints_headers_and_a_zero_total (0.00s)
    --- PASS: TestReportMatchesGoldenFile/markdown_with_no_rows_prints_headers_and_a_zero_total (0.00s)
--- PASS: TestUnknownFormatIsRejectedBeforeReadingInput (0.00s)
ok  	golden-files-fun	0.077s
--- PASS: TestDiffMarksOnlyTheChangedLines (0.00s)
--- PASS: TestUpdateWritesTheFileThatTheNextRunComparesAgainst (0.00s)
ok  	golden-files-fun/internal/golden	0.072s
--- PASS: TestLoadRanksLinesByRevenueAndTotalsThem (0.00s)
--- PASS: TestLoadRejectsBadInput (0.00s)
    --- PASS: TestLoadRejectsBadInput/a_report_needs_a_title (0.00s)
    --- PASS: TestLoadRejectsBadInput/negative_units_would_make_revenue_negative (0.00s)
    --- PASS: TestLoadRejectsBadInput/a_row_without_a_region_cannot_be_grouped (0.00s)
--- PASS: TestLoadRejectsUnknownFieldsSoTyposAreNotIgnored (0.00s)
ok  	golden-files-fun/internal/sales	0.075s
```

## Scripts

All scripts live in `scripts/` and run from any directory of the repository.

| Script | What it does |
|---|---|
| `./scripts/setup.sh` | Downloads Go modules and builds the binary |
| `./scripts/build-all.sh` | Builds the binary into `bin/` |
| `./scripts/cli.sh` | Builds when needed and runs the CLI with every argument passed through |
| `./scripts/test-all.sh` | Runs `bash -n`, `gofmt`, `go vet`, every test kind and a CLI smoke run |
| `./scripts/unit-test.sh` | Runs the unit tests with `-race` |
| `./scripts/golden-test.sh` | Runs the golden file tests, pass `-update` to rewrite the golden files |

There are no services and no ports, so there is no `ports.env`, `start-all.sh`, `stop-all.sh` or `status.sh`.

```bash
./scripts/setup.sh
./scripts/build-all.sh
./scripts/test-all.sh
./scripts/cli.sh
```

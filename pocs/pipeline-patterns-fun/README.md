<p align="center"><img src="assets/logo.png" width="620" alt="pipeline-patterns-fun"></p>

`pipeline-patterns-fun` is a CLI that runs the classic Go pipeline over the words of a text: a generator, a square stage fanned out to N workers, a fan-in merge and a sink that counts and scores the words. Every stage takes a `context.Context` and stops on `ctx.Done()`, so a cancel or a timeout leaves no goroutine behind. There is also a generator built on `iter.Seq`. Standard library only.

## How it Works?

- `internal/words.Split` returns an `iter.Seq[string]` of lower case words (built on `strings.FieldsFuncSeq`). `Score` sums letter positions, `a=1 .. z=26`.
- `pipeline.Generate` sends a `[]string` on an unbuffered channel. `pipeline.FromSeq` does the same from an `iter.Seq`, so words are produced lazily.
- `pipeline.FanOut` starts N `Square` stages that all read the same input channel. Each one scores a word and squares the score.
- `pipeline.Merge` starts one forwarder per input with `sync.WaitGroup.Go` and closes its output after the last one ends.
- `pipeline.Sink` folds the merged channel into a `Summary` (word count, total score, count per word).
- Every send goes through `send(ctx, out, v)`, a `select` on the send and `ctx.Done()`. Every receive in `Square` and `Sink` also selects on `ctx.Done()`.
- `main.go` runs the pipeline, runs `pipeline.Sequential` on the same text, prints both, and prints `runtime.NumGoroutine` before and after.

## Architecture

![pipeline-patterns-fun architecture](assets/architecture.png)

The [SVG source](assets/architecture.svg) uses the Caveat font, a wobble filter, pastel boxes and solid arrows.

## Features

- **Two generators:** a slice based one and an `iter.Seq` based one, picked with `-iter`.
- **Fan out and fan in:** N square workers share one input channel, one merge collects them.
- **Cancel anywhere:** `-timeout` cancels the run mid-stream and the report shows the partial result.
- **Goroutine check:** the report prints `runtime.NumGoroutine` before and after the run.
- **Sequential check:** the same text is counted without goroutines and compared.

## Stack

- **Go 1.26:** `iter.Seq`, `strings.FieldsFuncSeq`, `sync.WaitGroup.Go`, `testing/synctest`.
- **Go standard library only:** `context`, `sync`, `text/tabwriter`, `embed`.

## Contracts

`pipeline-patterns-fun` is a CLI. It prints to stdout and exits non-zero on error.

| Flag | Default | What it does |
|---|---|---|
| `-file` | built-in corpus | text file to process |
| `-workers` | `4` | square stage workers to fan out to |
| `-top` | `10` | most frequent words to print |
| `-repeat` | `1000` | times to repeat the text |
| `-iter` | `false` | use the `iter.Seq` generator |
| `-timeout` | `0` | cancel the pipeline after this long, `0` means never |

Go API in `internal/pipeline`:

```go
func Generate(ctx context.Context, list []string) <-chan string
func FromSeq(ctx context.Context, seq iter.Seq[string]) <-chan string
func Square(ctx context.Context, in <-chan string) <-chan Scored
func FanOut(ctx context.Context, in <-chan string, workers int) []<-chan Scored
func Merge(ctx context.Context, ins ...<-chan Scored) <-chan Scored
func Sink(ctx context.Context, in <-chan Scored) (Summary, error)
func Run(ctx context.Context, src <-chan string, workers int) (Summary, error)
```

## Key data structures and design decisions

- **`Scored{Word, Value}`** flows between stages. **`Summary{Words, Total, Counts}`** is the sink result. Both are plain values.
- **Each stage owns and closes the channel it returns.** Nobody else closes it, so there is no double close.
- **One `send` helper** (generic, `send[T any]`) holds the `select` on send and `ctx.Done()`. A missing `ctx.Done()` case is the usual cause of a pipeline leak, so it lives in one place.
- **`Square` selects on its input and on `ctx.Done()`**, so it stops even when the upstream never closes its channel.
- **`Sink` returns `ctx.Err()`** with the partial `Summary`, so the caller can tell a full run from a canceled one.
- **Unbuffered channels:** back pressure is visible and a stage that stops reading blocks the stage before it, which is what the cancel test checks.
- **Results are compared as counts, never as order:** fan in gives no order guarantee.

## How to run

```bash
scripts/setup.sh
scripts/cli.sh
scripts/cli.sh -iter -workers 8 -top 5
scripts/cli.sh -repeat 20000 -timeout 20ms -top 3
```

## Tests

```bash
scripts/test-all.sh
```

It runs `bash -n` on every script, `gofmt`, `go vet`, `go test -race` and a CLI smoke run. The tests check that:

- the pipeline gives the same word count, total score and per word counts as the sequential version, for 1, 3 and 16 workers and both generators, so fan out never loses or duplicates work;
- `Merge` delivers every value from every input exactly once, compared after sorting;
- canceling mid-stream returns `context.Canceled` with a partial result and `runtime.NumGoroutine` goes back to the value before the run. Removing the `ctx.Done()` case from `send` makes this test fail with `goroutines before=2 after=13`;
- `Square` stops after cancel even when its input is never closed, checked inside a `testing/synctest` bubble. Removing its `ctx.Done()` case makes this test fail;
- `Split` folds case, drops punctuation and honors `break`; `Score` and `Top` rank as described.

## Results

`scripts/cli.sh -top 5` (timings depend on the machine):

```
generator: slice, workers: 4, text repeated 1000 times
pipeline:   147000 words, 75 distinct, total score 538057000, 294.394ms
sequential: 147000 words, 75 distinct, total score 538057000
match: true
goroutines before: 1, after: 1

   word  count     score
    the  14000  15246000
      a  11000     11000
     is   7000   5488000
    and   5000   1805000
  stage   5000  13520000
```

`scripts/cli.sh -repeat 20000 -timeout 20ms -top 3`, canceled mid-stream:

```
generator: slice, workers: 4, text repeated 20000 times
pipeline stopped early: context deadline exceeded
pipeline:   9556 words, 75 distinct, total score 34968714, 20.026ms
sequential: 2940000 words, 75 distinct, total score 10761140000
match: false
goroutines before: 1, after: 1

  word  count   score
   the    910  990990
     a    716     716
    is    456  357504
```

The canceled run stops after about 10k of 2.9M words, `match` is `false` on purpose, and the goroutine count is back to 1.

Tests (`go test -v ./...`):

```
--- PASS: TestPipelineMatchesSequentialForAnyWorkerCount (0.06s)
--- PASS: TestMergeDeliversEveryValueWithoutAssumingOrder (0.00s)
--- PASS: TestCancelMidStreamLeavesNoGoroutinesRunning (0.00s)
--- PASS: TestSquareStopsOnCancelEvenIfUpstreamNeverCloses (0.00s)
--- PASS: TestTopRanksByCountThenWord (0.00s)
ok  	pipeline-patterns-fun/internal/pipeline	0.139s
--- PASS: TestSplitNormalizesSoTheSameWordIsCountedOnce (0.00s)
--- PASS: TestSplitStopsWhenTheConsumerStops (0.00s)
--- PASS: TestScoreSumsLetterPositions (0.00s)
ok  	pipeline-patterns-fun/internal/words	0.128s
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

There are no services and no ports, so there is no `ports.env`, `start-all.sh`, `stop-all.sh` or `status.sh`.

```bash
./scripts/setup.sh
./scripts/build-all.sh
./scripts/test-all.sh
./scripts/cli.sh
```

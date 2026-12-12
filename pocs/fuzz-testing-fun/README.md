<p align="center"><img src="assets/logo.png" width="620" alt="fuzz-testing-fun"></p>

`fuzz-testing-fun` is a small Go library and CLI that parses query-like text (`key=value&key2=value2` with `%XX` escapes) into ordered pairs and formats them back. A native Go fuzz test, `FuzzParse`, checks that parsing never panics and that `Format(Parse(x))` is stable. The fuzzer found a real panic in the first version of the parser. The fix is in, and the crasher input is kept in `testdata/fuzz/FuzzParse/`, so every `go test` replays it. Standard library only.

## How it Works?

- `query.Parse` splits on `&`, cuts each part on the first `=`, and unescapes `%XX` in the key and the value.
- `query.Format` writes the pairs back and escapes only `%`, `&` and `=`, the 3 bytes that would change the meaning.
- `FuzzParse` seeds the corpus with `f.Add`, then for every generated input: `Parse`, `Format`, `Parse` again. The two pair lists must be equal and `Format` must give the same text twice. Invalid input must return `ErrEmptyKey` or `ErrBadEscape`, never panic.
- `go test -fuzz=FuzzParse` mutates the seeds, guided by coverage, at about 1M inputs per second on this machine.
- When an input fails, Go writes it to `internal/query/testdata/fuzz/FuzzParse/<hash>`. Plain `go test` runs every file there as a sub-test.
- `main.go` parses each argument and prints the pairs and the canonical form, or the error.

## Architecture

![fuzz-testing-fun architecture](assets/architecture.png)

The [SVG source](assets/architecture.svg) uses the Caveat font, a wobble filter, pastel boxes and solid arrows.

## The bug the fuzzer found

The first version of `unescape` read the two hex digits after `%` as `s[i+1:i+3]` without checking the length. The fuzzer needed 0.17 seconds to find it:

```
--- FAIL: FuzzParse (0.00s)
    --- FAIL: FuzzParse/ed853cd85118209a (0.00s)
panic: runtime error: slice bounds out of range [:4] with length 2 [recovered, repanicked]

    Failing input written to testdata/fuzz/FuzzParse/ed853cd85118209a
```

The input is `"0%"`: a `%` at the end of the text. The fix is one check before the slice:

```go
if i+2 >= len(s) {
	return "", fmt.Errorf("%q at byte %d: %w", s[i:], i, ErrBadEscape)
}
```

The file `internal/query/testdata/fuzz/FuzzParse/ed853cd85118209a` holds `go test fuzz v1` and `string("0%")`. It is part of the repo, so removing the check makes `go test` panic again. `TestParseRejectsInvalidInputWithATypedError` also has `"0%"` as a named case.

## Features

- **Ordered pairs:** duplicates and order are kept, like a query string.
- **Escapes:** `%XX` in keys and values, hex in any case.
- **Typed errors:** `ErrEmptyKey` and `ErrBadEscape`, with the pair number and byte offset in the message.
- **Round trip property:** `Format` output always parses back to the same pairs.
- **Native fuzzing:** `FuzzParse` with seeds, plus the committed crasher as a regression.

## Stack

- **Go 1.26:** native fuzzing (`testing.F`, `go test -fuzz`), `strings.Builder`, `strconv.ParseUint`.
- **Go standard library only.**

## Contracts

`fuzz-testing-fun` is a CLI. Every argument is one input.

```bash
fuzz-testing-fun 'key=value&key2=value2' [more inputs]
```

It prints the pairs and the canonical form to stdout. Exit code 0 when every input parses, 1 when one fails, 2 with no arguments.

Go API in `internal/query`:

```go
type Pair struct{ Key, Value string }

var ErrEmptyKey, ErrBadEscape error

func Parse(s string) ([]Pair, error)
func Format(pairs []Pair) string
```

## Key data structures and design decisions

- **`[]Pair`, not `map[string]string`:** a map loses order and duplicates, and then `Format(Parse(x))` could not be stable.
- **The property is `Parse(Format(p)) == p` and `Format` is stable, not `Format(Parse(x)) == x`:** `flag` and `flag=` are the same pairs, and `%2f` and `/` are the same value, so the input text is not always the canonical text.
- **`Format` escapes only `% & =`:** anything else is kept as is, so the canonical form stays readable.
- **Errors are sentinels wrapped with context** (`pair 1 key: "%" at byte 1: bad escape`), and the fuzz test checks them with `errors.Is`, so a new untyped error also fails the fuzz run.

## How to run

```bash
scripts/setup.sh
scripts/cli.sh 'name=go%26fun&expr=a=b&flag'
scripts/fuzz-test.sh
```

## Tests

```bash
scripts/test-all.sh
```

It runs `bash -n` on every script, `gofmt`, `go vet`, `go test -race` (seeds and the committed crasher included), `scripts/fuzz-test.sh` (10 seconds of fuzzing) and a CLI smoke run. The tests check that:

- order and duplicates are kept, only the first `=` splits, escapes decode in keys and values;
- `"0%"`, `"k=%4"`, `"k=%zz"` return `ErrBadEscape` and `"a=1&&b=2"`, `"=v"` return `ErrEmptyKey`;
- `Format` escapes exactly `%`, `&` and `=`;
- for every fuzzed input, parsing never panics and the round trip holds.

## Results

`scripts/cli.sh 'name=go%26fun&expr=a=b&flag' '0%'` (exits 1 because of the second input):

```
input:     "name=go%26fun&expr=a=b&flag"
  #  key     value
  1  "name"  "go&fun"
  2  "expr"  "a=b"
  3  "flag"  ""
canonical: "name=go%26fun&expr=a%3Db&flag="

input:     "0%"
error:     pair 1 key: "%" at byte 1: bad escape
```

Unit tests and the regression (`go test -v ./internal/query`):

```
--- PASS: TestParse (0.00s)
    --- PASS: TestParse/pairs_keep_their_order_because_duplicates_are_allowed (0.00s)
    --- PASS: TestParse/a_key_with_no_equals_sign_has_an_empty_value (0.00s)
    --- PASS: TestParse/only_the_first_equals_sign_splits,_the_rest_belongs_to_the_value (0.00s)
    --- PASS: TestParse/escapes_decode_in_keys_and_values,_any_hex_case (0.00s)
    --- PASS: TestParse/empty_input_is_no_pairs,_not_an_error (0.00s)
--- PASS: TestParseRejectsInvalidInputWithATypedError (0.00s)
    --- PASS: TestParseRejectsInvalidInputWithATypedError/a_percent_at_the_very_end_is_the_fuzzer_crasher,_it_used_to_panic (0.00s)
    --- PASS: TestParseRejectsInvalidInputWithATypedError/a_percent_with_one_hex_digit_is_cut_short (0.00s)
    --- PASS: TestParseRejectsInvalidInputWithATypedError/a_percent_followed_by_non_hex_is_not_an_escape (0.00s)
    --- PASS: TestParseRejectsInvalidInputWithATypedError/an_empty_pair_between_two_ampersands_has_no_key (0.00s)
    --- PASS: TestParseRejectsInvalidInputWithATypedError/a_value_without_a_key_cannot_be_looked_up (0.00s)
--- PASS: TestFormatEscapesOnlyTheBytesThatWouldChangeTheMeaning (0.00s)
--- PASS: FuzzParse (0.00s)
    --- PASS: FuzzParse/seed#0 (0.00s)
    --- PASS: FuzzParse/seed#1 (0.00s)
    --- PASS: FuzzParse/seed#2 (0.00s)
    --- PASS: FuzzParse/seed#3 (0.00s)
    --- PASS: FuzzParse/seed#4 (0.00s)
    --- PASS: FuzzParse/seed#5 (0.00s)
    --- PASS: FuzzParse/ed853cd85118209a (0.00s)
ok  	fuzz-testing-fun/internal/query	0.149s
```

`scripts/fuzz-test.sh` after the fix, about 11M inputs in 10 seconds with no new failure:

```
fuzz: elapsed: 9s, execs: 9910090 (1122864/sec), new interesting: 75 (total: 85)
fuzz: elapsed: 10s, execs: 11010348 (754379/sec), new interesting: 75 (total: 85)
PASS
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
| `./scripts/fuzz-test.sh` | Runs `go test -fuzz=FuzzParse -fuzztime=10s` |

There are no services and no ports, so there is no `ports.env`, `start-all.sh`, `stop-all.sh` or `status.sh`.

```bash
./scripts/setup.sh
./scripts/build-all.sh
./scripts/test-all.sh
./scripts/cli.sh 'name=go%26fun&expr=a=b&flag'
```

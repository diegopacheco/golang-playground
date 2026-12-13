<p align="center"><img src="assets/logo.png" width="620" alt="go-generate-fun"></p>

`go-generate-fun` is a CLI that uses `go generate` two ways: `stringer` (installed with the Go 1.24+ `tool` directive in `go.mod`) writes `String()` for an order status enum, and a small generator in `cmd/gen` turns a spec file into a typed struct with a `Validate()` method. The generated files are committed, and `scripts/test-all.sh` fails when `go generate ./...` would change them.

## How it Works?

- `go get -tool golang.org/x/tools/cmd/stringer` added `tool golang.org/x/tools/cmd/stringer` to `go.mod`. `go tool stringer` runs the version pinned there, so nobody needs a global install.
- `internal/order/status.go` has `//go:generate go tool stringer -type=Status -trimprefix=Status`. It writes `status_string.go`.
- `internal/customer/customer.go` has `//go:generate go run .../cmd/gen -spec customer.spec -out customer_gen.go -pkg $GOPACKAGE`.
- `cmd/gen` calls `internal/spec.Parse` (one `type` line, then one `Name kind rules...` line per field), then `internal/codegen.Render`, which runs a `text/template` and `go/format`.
- `scripts/test-all.sh` takes `shasum` of every `.go` file, runs `go generate ./...`, and compares. Any change fails the run.
- `TestGeneratedFileMatchesTheSpec` does the same check inside `go test`: it renders `customer.spec` in memory and compares bytes with `customer_gen.go`.

## Architecture

![go-generate-fun architecture](assets/architecture.png)

The [SVG source](assets/architecture.svg) uses the Caveat font, a wobble filter, pastel boxes and solid arrows.

## Features

- **stringer as a Go tool:** pinned in `go.mod`, run with `go tool stringer`, same version on every machine.
- **Custom generator:** a 4-rule spec (`required`, `min`, `max`, `contains`) becomes a struct plus `Validate()`.
- **Only the needed imports:** the generator adds `strings`, `unicode/utf8` and `fmt` only when a rule uses them, so the output always compiles.
- **Drift check:** `test-all.sh` fails when a spec or an enum changed but the generated code was not regenerated.
- **Spec errors fail early:** unknown kinds, unknown rules and unexported names stop the generator before it writes a file.

## Stack

- **Go 1.26:** `tool` directive in `go.mod` (Go 1.24+), `go generate`, `errors.Join`.
- **golang.org/x/tools/cmd/stringer:** the standard enum `String()` generator, the only non stdlib dependency.
- **Go standard library:** `text/template`, `go/format`, `go/token`, `go/types` (tests type-check the generated code).

## Contracts

`go-generate-fun` prints to stdout and exits non-zero on error.

| Flag | Default | What it does |
|---|---|---|
| `-name` | `Ada Lovelace` | customer name, required, 2 to 40 characters |
| `-email` | `ada@mail.test` | customer email, required, must contain `@` |
| `-age` | `36` | customer age, 18 to 130 |

`cmd/gen` flags: `-spec <file>`, `-out <file.go>`, `-pkg <name>`, all required.

Spec format (`internal/customer/customer.spec`):

```
type Customer
  Name string required min=2 max=40
  Email string required contains=@
  Age int min=18 max=130
```

| Rule | Kinds | Generated check |
|---|---|---|
| `required` | string | `v.X == ""` |
| `min=N` / `max=N` | string | `utf8.RuneCountInString(v.X)` vs N |
| `min=N` / `max=N` | int | `v.X` vs N |
| `contains=S` | string | `strings.Contains(v.X, S)` |

## Key data structures and design decisions

- **`spec.Field{Name, Kind, Required, Min, HasMin, Max, HasMax, Contains}`:** `HasMin`/`HasMax` instead of pointers so `min=0` works and the template stays plain `{{if .HasMin}}`.
- **The generator writes the struct too:** fields and rules come from one file, so they cannot drift apart.
- **`Validate()` returns `errors.Join` of errors that wrap `ErrInvalid`:** callers use `errors.Is(err, ErrInvalid)` and still see every broken field at once.
- **String length counts runes:** `Zoë` is 3 characters, not 4 bytes.
- **`go/format.Source` runs on the output:** the file is gofmt clean, and a template bug fails at generation time.
- **Generated files carry the standard `// Code generated ... DO NOT EDIT.` line:** Go tools use it to treat the file as generated. These and the `//go:generate` lines are the only `//` lines in the code.
- **The enum type is `order.Status`, not `order.OrderStatus`:** Go avoids repeating the package name.

## How to run

```bash
scripts/setup.sh
scripts/cli.sh
scripts/cli.sh -name A -email ab -age 15
go generate ./...
```

## Tests

```bash
scripts/test-all.sh
```

It runs `bash -n` on every script, `gofmt`, the `go generate` drift check, `go vet` and `unit-test.sh` (`go test -race`). The tests check that:

- the stringer output gives every status its trimmed name, and an unknown value prints `Status(99)`;
- the order state machine only allows real moves (no shipping before payment, no cancelling after shipping);
- the generated `Validate()` rejects each broken rule, reports every broken field at once, and counts runes;
- `customer_gen.go` is byte for byte what the generator makes from `customer.spec`;
- generated code type-checks for every rule mix, so an unused or missing import is caught;
- bad specs (unknown kind, unknown rule, `contains` on int, unexported names) return `ErrSyntax`, and `cmd/gen` writes nothing.

## Results

`scripts/cli.sh`:

```
order statuses (String() from stringer):
  0  Pending    next: Paid, Cancelled
  1  Paid       next: Shipped, Cancelled
  2  Shipped    next: Delivered
  3  Delivered  next: -
  4  Cancelled  next: -

customer (Validate() from cmd/gen): name="Ada Lovelace" email="ada@mail.test" age=36
  valid
```

`scripts/cli.sh -name A -email ab -age 15`:

```
customer (Validate() from cmd/gen): name="A" email="ab" age=15
  invalid: Name must be at least 2 characters
  invalid: Email must contain "@"
  invalid: Age must be at least 18
```

Drift check after changing `max=130` to `max=120` in `customer.spec` without committing the new `customer_gen.go`:

```
go generate drift check
7c7
< c88ae7fcbe4d528a27cd918ef301025dbd359ead  ./internal/customer/customer_gen.go
---
> 8abc2de8f28811f05fde838e99cec10b57e45315  ./internal/customer/customer_gen.go
ERROR: go generate changed files, commit the regenerated code
```

What this shows: the enum names and the validation code come from generators, and the build catches generated code that is out of date.

## Scripts

All scripts live in `scripts/` and run from any directory of the repository.

| Script | What it does |
|---|---|
| `./scripts/setup.sh` | Downloads modules, builds the stringer tool and both binaries |
| `./scripts/build-all.sh` | Builds `bin/go-generate-fun` and `bin/gen` |
| `./scripts/cli.sh` | Runs the CLI |
| `./scripts/test-all.sh` | Runs the drift check and every test suite |
| `./scripts/unit-test.sh` | Runs the unit tests |

```bash
./scripts/setup.sh
./scripts/build-all.sh
./scripts/cli.sh
./scripts/test-all.sh
```

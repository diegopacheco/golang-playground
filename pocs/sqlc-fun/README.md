<p align="center"><img src="assets/logo.png" width="620" alt="sqlc-fun"></p>

`sqlc-fun` writes SQL first and gets type-safe Go from it. [sqlc](https://sqlc.dev) reads numbered migration files (the schema) and annotated queries, and generates `internal/db`. A small repository uses the generated queries on SQLite through the pure Go driver `modernc.org/sqlite` (no cgo). Migrations are plain embedded `.sql` files, applied by a ~100-line `migrate` package. sqlc is not installed globally: it is pinned with the Go 1.24+ `tool` directive in `go.mod` and run as `go tool sqlc`.

## How it Works

- `migrations/0001_*.sql ... 0003_*.sql` are the only schema source. sqlc reads them to know the tables, and `migrations.FS` (`go:embed *.sql`) ships them inside the binary.
- `queries/*.sql` hold annotated queries (`-- name: CreateAuthor :one`). `./scripts/generate.sh` runs `go tool sqlc generate` and writes `internal/db` (models, `Queries`, typed params and rows). The generated code is committed.
- `internal/migrate.Apply` creates `schema_migrations`, sorts files by their number, and applies each pending file plus its version record in one transaction. A broken file rolls back and is not recorded.
- `internal/sqlite.Open` opens `file:...?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)`. It also turns driver error codes into `IsUniqueViolation` / `IsCheckViolation`.
- `internal/library.Repository` wraps `db.Queries`. `AddAuthorWithBooks` runs `CreateAuthor` and every `CreateBook` in one transaction with `queries.WithTx(tx)`, and turns constraint errors into `ErrDuplicateAuthor`, `ErrInvalidBook` and `ErrAuthorNotFound`.
- `main.go` migrates, seeds once (only when the DB is empty), shows the typed errors, a rollback and an `ON DELETE CASCADE`, and prints two reports.

## Architecture

![sqlc-fun architecture](assets/architecture.png)

The [SVG source](assets/architecture.svg) uses the Caveat font, a wobble filter, pastel boxes and solid arrows.

## Features

- **Type-safe queries:** `CreateBook(ctx, CreateBookParams{...}) (Book, error)`. A wrong column or type fails at `go build`, not at runtime.
- **Schema from migrations:** sqlc reads the same numbered files that the app applies, so the generated structs always match the migrated DB (`published_year` from `0003` is a `sql.NullInt64`).
- **Embedded numbered migrations:** idempotent, ordered by number (not by name), one transaction per file. No migration library.
- **Transactional repository:** an author and its books are written together or not at all.
- **Typed domain errors:** unique and check constraint errors become sentinel errors that work with `errors.Is`.
- **Pure Go SQLite:** `modernc.org/sqlite`, `CGO_ENABLED` not needed.
- **sqlc pinned in go.mod:** `go tool sqlc` with the `tool` directive. Nothing to install. `test-all.sh` runs `sqlc diff` so the generated code can never drift from the SQL.
- **SQL console:** `./scripts/sql-console.sh` opens the DB with `sqlite3` (or runs one query).

## Stack

- **Go 1.26:** `database/sql`, `embed`, `io/fs`. The `tool` directive needs Go 1.24+.
- **sqlc v1.31.1 (`go tool`):** generates Go from SQL. It is a build-time tool only and is not linked into the binary, but its dependencies show up as `// indirect` in `go.mod`.
- **modernc.org/sqlite v1.62.0:** SQLite translated to pure Go. It is the only runtime dependency.
- **Playwright (npx):** only used to render the SVGs into PNGs.

## Contracts

CLI: `sqlc-fun -db PATH` (default `.run/library.db`).

Schema after all migrations:

```sql
CREATE TABLE authors (
    id   INTEGER PRIMARY KEY,
    name TEXT    NOT NULL UNIQUE
);
CREATE TABLE books (
    id             INTEGER PRIMARY KEY,
    author_id      INTEGER NOT NULL REFERENCES authors (id) ON DELETE CASCADE,
    title          TEXT    NOT NULL,
    price_cents    INTEGER NOT NULL CHECK (price_cents >= 0),
    published_year INTEGER
);
CREATE INDEX books_author_id ON books (author_id);
CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY, name TEXT NOT NULL, applied_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP);
```

Generated queries (`internal/db`):

| Query | Kind | Go signature |
|---|---|---|
| `CreateAuthor` | `:one` | `CreateAuthor(ctx, name string) (Author, error)` |
| `GetAuthorByName` | `:one` | `GetAuthorByName(ctx, name string) (Author, error)` |
| `ListAuthors` | `:many` | `ListAuthors(ctx) ([]Author, error)` |
| `DeleteAuthor` | `:execrows` | `DeleteAuthor(ctx, name string) (int64, error)` |
| `AuthorStats` | `:many` | `AuthorStats(ctx) ([]AuthorStatsRow{Name, Books, TotalCents}, error)` |
| `CreateBook` | `:one` | `CreateBook(ctx, CreateBookParams) (Book, error)` |
| `ListBooksByAuthor` | `:many` | `ListBooksByAuthor(ctx, name string) ([]Book, error)` |
| `CountBooks` | `:one` | `CountBooks(ctx) (int64, error)` |

Repository (`internal/library`): `AddAuthorWithBooks`, `Books`, `Stats`, `CountBooks`, `RemoveAuthor`, plus `ErrAuthorNotFound`, `ErrDuplicateAuthor`, `ErrInvalidBook`.

## Key data structures and design decisions

- **Migrations are the schema** (`schema: "migrations"` in `sqlc.yaml`). There is no separate `schema.sql` that could drift.
- **The migrate package instead of goose:** about 100 lines cover what this POC needs (ordering, a transaction per file, recording, duplicate and bad-name checks), with no extra dependency. Version numbers are parsed as integers, so `10_x.sql` runs after `9_y.sql`.
- **`DBTX` / `WithTx`:** the generated `Queries` accept `*sql.DB` or `*sql.Tx`, so the transactional method reuses the same generated code.
- **Driver details stay in `internal/sqlite`:** the repository asks `IsUniqueViolation(err)` and never imports driver types.
- **`CAST(COALESCE(SUM(...), 0) AS INTEGER)`** in `AuthorStats` gives the column a concrete integer type, so sqlc generates `int64`. Authors with no books report 0, not NULL.
- **Pragmas in the DSN** apply to every pooled connection. Foreign keys are off by default in SQLite, and the cascade depends on them.
- **SQL comments:** the `-- name:` lines in `queries/*.sql` are sqlc annotations (required). The `// Code generated` headers in `internal/db` are written by sqlc. The Go code written by hand has no comments.

## How to run and test

```bash
./scripts/setup.sh
./scripts/run.sh
./scripts/sql-console.sh
./scripts/sql-console.sh "SELECT * FROM books"
./scripts/generate.sh
./scripts/test-all.sh
```

Tests run against a temporary SQLite file (`t.TempDir()`) with the real migrations:

- `internal/migrate`: the real migrations apply once and then do nothing (restart safe). `10_` runs after `9_`. A failed migration leaves no tables, is not recorded, and applies after it is fixed. Bad names, duplicate versions and version 0 are rejected.
- `internal/library`: a negative price rolls back the author and the earlier books. A duplicate name gives `ErrDuplicateAuthor`. Books are ordered by year then title, with `published_year` set. Stats keep authors with no books at 0. Remove cascades to books. Removing an unknown author gives `ErrAuthorNotFound`.

## Results

Real output of `./scripts/run.sh` on a fresh database:

```
== Migrations
  applied 0001_create_authors
  applied 0002_create_books
  applied 0003_add_books_published_year
== Seed
  author #1 Ursula K. Le Guin with 3 books
  author #2 Frank Herbert with 1 books
  author #3 Iain M. Banks with 0 books
== Typed errors
  add Frank Herbert again      -> duplicate=true
  add Ted Chiang + bad price   -> invalid=true
  Ted Chiang after rollback    -> not found=true
  remove author cascades books -> books 4 -> 5 -> 4
== AuthorStats (LEFT JOIN + GROUP BY)
  Frank Herbert        1 books  $18.99
  Iain M. Banks        0 books  $0.00
  Ursula K. Le Guin    3 books  $43.97
== ListBooksByAuthor("Ursula K. Le Guin")
  #1 A Wizard of Earthsea       1968  $12.99
  #2 The Left Hand of Darkness  1969  $15.99
  #3 The Dispossessed           1974  $14.99
```

Second run on the same database starts with:

```
== Migrations
  schema is up to date
== Seed
  3 authors already stored, skipping
```

`./scripts/sql-console.sh "SELECT version, name FROM schema_migrations"`:

```
version              name
-------  -----------------------------
      1  0001_create_authors
      2  0002_create_books
      3  0003_add_books_published_year
```

`./scripts/test-all.sh`:

```
bash syntax
gofmt
go vet
sqlc diff (generated code matches schema and queries)
unit tests
?   	github.com/diegopacheco/golang-playground/pocs/sqlc-fun	[no test files]
?   	github.com/diegopacheco/golang-playground/pocs/sqlc-fun/internal/db	[no test files]
ok  	github.com/diegopacheco/golang-playground/pocs/sqlc-fun/internal/library	1.368s
ok  	github.com/diegopacheco/golang-playground/pocs/sqlc-fun/internal/migrate	1.298s
?   	github.com/diegopacheco/golang-playground/pocs/sqlc-fun/internal/sqlite	[no test files]
?   	github.com/diegopacheco/golang-playground/pocs/sqlc-fun/migrations	[no test files]
building bin/sqlc-fun
smoke run on a fresh database
all tests passed
```

The first `go tool sqlc` call compiles sqlc and its dependencies (about 40 s). Later calls use the Go build cache.

## Scripts

All scripts live in `scripts/` and work from any directory. This is a CLI with no services, so there are no start, stop or status scripts.

| Script | What it does |
|---|---|
| `./scripts/setup.sh` | Downloads Go modules and builds `bin/sqlc-fun` |
| `./scripts/run.sh` | Builds and runs against `.run/library.db`. Extra flags are passed through |
| `./scripts/generate.sh` | `go tool sqlc generate`, regenerates `internal/db` from `migrations/` and `queries/` |
| `./scripts/sql-console.sh [SQL]` | Opens `.run/library.db` in `sqlite3`, or runs one query. Fails if `sqlite3` is missing |
| `./scripts/test-all.sh` | Bash syntax, gofmt, go vet, `sqlc diff`, `go test -race`, build and two smoke runs on a fresh DB |

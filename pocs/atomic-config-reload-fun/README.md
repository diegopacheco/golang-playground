<p align="center"><img src="assets/logo.png" width="620" alt="atomic-config-reload-fun"></p>

`atomic-config-reload-fun` is an HTTP service on port 8097 that hot reloads its JSON config without locks. The config lives in an `atomic.Pointer[Config]`. A watcher goroutine polls `.run/config.json` for a new mod time, validates the file and swaps the pointer. An invalid file is rejected and the old config stays. `GET /config` returns the config currently in use, with its version. Standard library only.

## How it Works?

- `main.go` writes a default config (version 1) to `.run/config.json` when the file is missing, then loads it once. The service does not start on an invalid first config.
- `internal/watcher.Watcher.Run` ticks every `-poll` (500ms), calls `os.Stat` and only reads the file when its mod time changed.
- `config.Parse` decodes with `DisallowUnknownFields` and validates: version at least 1, greeting not empty, rate_limit in 1..10000. Errors wrap `config.ErrInvalid`.
- On success the watcher calls `Store.Store(newConfig)`: one atomic pointer write. On failure it logs a WARN with the version it keeps.
- `internal/httpapi` handles `GET /config` with one `Store.Load()`. Readers never lock and never copy; they get either the old or the new `*Config`, never a mix.
- A `*Config` is never changed after it is published. A change is always a new value.
- `internal/logx` wraps `slog` and adds `correlation_id`, `path`, `user_id` and `service` to every line. Its middleware reads or creates `X-Correlation-Id`.
- The watcher and the HTTP server both stop on SIGINT or SIGTERM through one signal context.

## Architecture

![atomic-config-reload-fun architecture](assets/architecture.png)

The [SVG source](assets/architecture.svg) uses the Caveat font, a wobble filter, pastel boxes and solid arrows.

## Features

- **Lock-free reads:** `atomic.Pointer[Config].Load` on every request, no `sync.RWMutex`.
- **Hot reload:** edit the file and the next poll swaps the config, no restart.
- **Validation before swap:** a broken or half saved file never reaches a handler.
- **Keeps the last good config:** after a rejected file, the next valid file still loads.
- **Clean stop:** the watcher goroutine exits on context cancel.
- **Correlation id logs:** every request log line can be joined by `X-Correlation-Id`.

## Stack

- **Go 1.26:** `sync/atomic.Pointer[T]` (typed, added in Go 1.19), `net/http` method patterns, `log/slog`, `crypto/rand.Text`, `testing/synctest`.
- **Go standard library only:** `encoding/json`, `os/signal`.

## Contracts

| Method | Route | Response |
|---|---|---|
| `GET` | `/config` | `200` JSON of the current config |
| other | `/config` | `405` (config only changes through the file) |

```json
{"version":2,"greeting":"hola","rate_limit":250,"features":["search","checkout"]}
```

Every response carries `X-Correlation-Id` (the incoming one, or a new one).

| Flag | Default | What it does |
|---|---|---|
| `-port` | `8097` | HTTP port (`scripts/start-all.sh` passes the one in `scripts/ports.env`) |
| `-config` | `.run/config.json` | JSON config file to watch |
| `-poll` | `500ms` | how often to check the file mod time |

Config file rules: `version` >= 1, `greeting` not empty, `rate_limit` in 1..10000, no unknown fields.

## Key data structures and design decisions

- **`config.Store{ptr atomic.Pointer[Config]}`:** the zero value is ready to use. `Load` and `Store` are the only methods.
- **Swap the pointer, never the fields:** an in-place update (`*cur = *next`) would let a reader see version 5 with the greeting of version 4. The concurrency test catches this: with that change `go test -race` reports a data race.
- **Mod time, not file content hash:** one `os.Stat` per poll is cheap. The watcher remembers the last mod time it tried, so a rejected file is not parsed again on every tick.
- **Consumer-defined interfaces:** the watcher needs `Load` and `Store`, the handler needs only `Load`. Each package declares its own small interface.
- **Polling instead of fsnotify:** no extra library, and it works the same on every OS.
- **No version ordering rule:** a lower version that is valid is accepted. Rolling back is a valid operation here.

## How to run

```bash
scripts/setup.sh
scripts/start-all.sh
scripts/status.sh
scripts/stop-all.sh
```

Then open http://localhost:8097/config and edit `.run/config.json`.

## Tests

```bash
scripts/test-all.sh
```

It runs `bash -n` on every script, `gofmt`, `go vet` and `go test -race`. The watcher tests run inside `synctest.Test`, so polls happen in fake time. The tests check that:

- 8 readers under `-race` never see a torn config (version, greeting, rate limit and features always agree) and never see the version go back while 20000 swaps happen;
- a truncated, invalid or empty file keeps the old pointer, and a later valid file still loads;
- the watcher returns on context cancel and does not swap after that (synctest also fails the test if the goroutine leaks);
- a valid change is swapped in after one poll;
- the parser rejects broken JSON, version 0, an empty greeting, rate limit 0 and unknown fields;
- `GET /config` returns the new version without a restart, and `POST` gets 405;
- the correlation id from the header (or a new one) reaches the log line.

```
--- PASS: TestParseRejectsConfigThatWouldBreakTheService (0.00s)
    --- PASS: TestParseRejectsConfigThatWouldBreakTheService/broken_json_from_a_half_saved_file (0.00s)
    --- PASS: TestParseRejectsConfigThatWouldBreakTheService/version_zero_means_nobody_bumped_it (0.00s)
    --- PASS: TestParseRejectsConfigThatWouldBreakTheService/empty_greeting_would_serve_blank_answers (0.00s)
    --- PASS: TestParseRejectsConfigThatWouldBreakTheService/rate_limit_zero_would_block_all_traffic (0.00s)
    --- PASS: TestParseRejectsConfigThatWouldBreakTheService/unknown_field_is_usually_a_typo (0.00s)
--- PASS: TestEnsureFileWritesAValidDefaultOnlyOnce (0.00s)
--- PASS: TestConcurrentReadersNeverSeeAPartialConfig (0.10s)
ok  	github.com/diegopacheco/golang-playground/pocs/atomic-config-reload-fun/internal/config
--- PASS: TestGetConfigServesWhateverIsCurrentNow (0.00s)
--- PASS: TestOnlyGetIsAllowed (0.00s)
ok  	github.com/diegopacheco/golang-playground/pocs/atomic-config-reload-fun/internal/httpapi
--- PASS: TestMiddlewareCorrelationIDReachesEveryLogLine (0.00s)
    --- PASS: TestMiddlewareCorrelationIDReachesEveryLogLine/incoming_id_is_kept_so_logs_join_across_services (0.00s)
    --- PASS: TestMiddlewareCorrelationIDReachesEveryLogLine/missing_id_is_generated_so_every_request_is_traceable (0.00s)
ok  	github.com/diegopacheco/golang-playground/pocs/atomic-config-reload-fun/internal/logx
--- PASS: TestValidChangeIsSwappedIn (0.00s)
--- PASS: TestInvalidFileKeepsTheOldConfig (0.00s)
    --- PASS: TestInvalidFileKeepsTheOldConfig/truncated_json (0.00s)
    --- PASS: TestInvalidFileKeepsTheOldConfig/fails_validation (0.00s)
    --- PASS: TestInvalidFileKeepsTheOldConfig/empty_file (0.00s)
--- PASS: TestWatcherStopsOnCancel (0.00s)
ok  	github.com/diegopacheco/golang-playground/pocs/atomic-config-reload-fun/internal/watcher
```

## Results

`scripts/start-all.sh`:

```
building bin/atomic-config-reload-fun
api started pid 61190
SERVICE  PORT   STATE  PID
api      8097   UP     61190
links
api    http://localhost:8097/config
edit .run/config.json to hot reload it
```

`GET /config` at start, after writing a valid version 2, and after writing version 3 with an empty greeting:

```
{"version":1,"greeting":"hello","rate_limit":100,"features":["search"]}
{"version":2,"greeting":"hola","rate_limit":250,"features":["search","checkout"]}
{"version":2,"greeting":"hola","rate_limit":250,"features":["search","checkout"]}
```

`.run/logs/api.log` (timestamps removed):

```
{"level":"INFO","msg":"listening","port":8097,"config":".run/config.json","version":1,"correlation_id":"","path":"","user_id":"","service":"atomic-config-reload-fun"}
{"level":"INFO","msg":"config reloaded","from":1,"to":2,"correlation_id":"","path":"","user_id":"","service":"atomic-config-reload-fun"}
{"level":"WARN","msg":"config rejected, keeping current","version":2,"err":"parse .run/config.json: greeting is empty: invalid config","correlation_id":"","path":"","user_id":"","service":"atomic-config-reload-fun"}
```

`scripts/stop-all.sh` then `scripts/status.sh`:

```
stopping
api stopped
stopped
SERVICE  PORT   STATE  PID
api      8097   DOWN   -
```

What this shows: the valid file was swapped in on the next poll with no restart. The invalid file was rejected with the reason, and `/config` kept serving version 2.

## Scripts

All scripts live in `scripts/` and run from any directory of the repository.

| Script | What it does |
|---|---|
| `./scripts/setup.sh` | Installs dependencies and prepares the app |
| `./scripts/build-all.sh` | Builds every part of the app |
| `./scripts/start-all.sh` | Starts every service and prints the full link of each one |
| `./scripts/status.sh` | Shows every service port as UP or DOWN |
| `./scripts/test-all.sh` | Runs every test suite |
| `./scripts/unit-test.sh` | Runs the unit tests |
| `./scripts/stop-all.sh` | Stops every service |

Ports are declared in `scripts/ports.env`.

```bash
./scripts/setup.sh
./scripts/build-all.sh
./scripts/start-all.sh
./scripts/status.sh
./scripts/stop-all.sh
```

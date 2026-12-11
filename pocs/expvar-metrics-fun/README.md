<p align="center"><img src="assets/logo.png" width="620" alt="expvar-metrics-fun"></p>

`expvar-metrics-fun` is a small orders HTTP service on port 8091 that exposes its metrics with the standard library `expvar` package, with no Prometheus client. Request and error counters, a per route map, the goroutine count and the uptime are all served as JSON at `/debug/vars`. Routes use Go 1.22 `ServeMux` method patterns, every response carries an `X-Correlation-Id`, and all logs go through one `logx` slog logger.

## How it Works?

- `internal/metrics.Metrics` holds an `expvar.Int` for requests, one for errors, and an `expvar.Map` keyed by route. `Publish()` registers them plus two `expvar.Func` values: `runtime.NumGoroutine()` and the uptime.
- `main.go` calls `Publish()` once. `expvar` names are global, and publishing the same name twice panics.
- `internal/httpapi.Router` builds the chain: `logx.Middleware` then `metrics.Middleware` then the `ServeMux` with `POST /orders`, `GET /orders/{id}` and `GET /debug/vars` (`expvar.Handler()`).
- `metrics.Middleware` wraps the `ResponseWriter` to see the status, calls the mux, then reads `r.Pattern`, which the mux sets on the same request. So `/orders/ord-1` and `/orders/ord-2` both count under `GET /orders/{id}`.
- `logx.Middleware` keeps an incoming `X-Correlation-Id` or makes one with `crypto/rand.Text()`, sets it on the response, and puts it in the context. The `logx` handler adds `correlation_id`, `path` and `service` to every `...Context` log line.
- `internal/order.Store` is an in-memory map with a mutex. `httpapi` depends on a two-method interface it defines itself, and maps `ErrInvalid` to 400, `ErrNotFound` to 404 and anything else to 500 in one function.

## Architecture

![expvar-metrics-fun architecture](assets/architecture.png)

The [SVG source](assets/architecture.svg) uses the Caveat font, a wobble filter, pastel boxes and solid arrows. The dashed arrow is the counter update.

## Features

- **expvar only:** counters, a map and computed values with no metrics library and no extra port.
- **Per route counts by pattern:** keys stay bounded no matter how many ids are requested; paths with no route share `unmatched`.
- **Errors counter:** every 4xx and 5xx response, read from the real status code.
- **Correlation id:** kept or created, echoed in the response header, and present in every log line of the request.
- **Graceful shutdown:** `SIGTERM` from `stop-all.sh` drains requests through `http.Server.Shutdown`.

## Stack

- **Go 1.26:** `ServeMux` method patterns and `r.Pattern`, `crypto/rand.Text`, `testing/synctest`, `sync.WaitGroup.Go`.
- **Go standard library only:** `expvar`, `net/http`, `log/slog`, `encoding/json`.

## Contracts

Base URL: `http://localhost:8091`.

| Method | Path | Body | Responses |
|---|---|---|---|
| `POST` | `/orders` | `{"item":"book","quantity":2}` | `201` order JSON and `Location`, `400` when item is empty, quantity is not 1 to 100, or the body is not JSON |
| `GET` | `/orders/{id}` | none | `200` order JSON, `404` when missing |
| `GET` | `/debug/vars` | none | `200` expvar JSON |

Every response has an `X-Correlation-Id` header. Send one to have it kept.

`/debug/vars` keys added by this service (`cmdline` and `memstats` come from `expvar` itself):

| Key | expvar type | Meaning |
|---|---|---|
| `requests_total` | `Int` | every request served |
| `errors_total` | `Int` | responses with status 400 or more |
| `requests_by_route` | `Map` | count per `ServeMux` pattern, or `unmatched` |
| `goroutines` | `Func` | `runtime.NumGoroutine()` |
| `uptime_seconds` | `Func` | seconds since start |

Flag: `-port` (default `8091`). `start-all.sh` passes the port from `scripts/ports.env`.

## Key data structures and design decisions

- **`Metrics` embeds `expvar.Int` and `expvar.Map` values, not package level `expvar.NewInt` globals:** tests can build as many unpublished `Metrics` as they want; only `Publish()` touches the global registry.
- **The metrics middleware sits inside `logx.Middleware`:** `logx` calls `r.WithContext`, which copies the request. The mux sets `r.Pattern` on the copy it gets, so the counting middleware must hold that same copy.
- **Counted after the handler returns:** a `/debug/vars` response does not include its own request.
- **`recorder` has `Unwrap()`:** `http.ResponseController` can still reach the real writer.
- **Uptime uses an injected `func() time.Time`:** `main` passes `time.Now`; the test runs inside a `synctest` bubble, where `time.Sleep(90s)` returns at once and the clock reads exactly 90s later.
- **405 counts as `unmatched`:** `DELETE /orders/ord-1` matches no method pattern, so `r.Pattern` is empty.

## How to run

```bash
scripts/setup.sh
scripts/start-all.sh
curl -s -X POST localhost:8091/orders -H 'X-Correlation-Id: cid-123' -d '{"item":"book","quantity":2}'
curl -s localhost:8091/orders/ord-1
curl -s localhost:8091/debug/vars
scripts/status.sh
scripts/stop-all.sh
```

## Tests

```bash
scripts/test-all.sh
```

It runs `bash -n` on every script, `gofmt`, `go vet` and `unit-test.sh` (`go test -race`). The tests check that:

- after a known set of calls through a real `httptest` server, `/debug/vars` shows `requests_total` up by 7, `errors_total` up by 4, and the right deltas per route key;
- every `/orders/{id}` call lands under one key, and a 405 lands under `unmatched`;
- a store failure becomes a 500 and moves `errors_total`;
- `goroutines` and `uptime_seconds` are exposed, and uptime follows the clock (`synctest`);
- an incoming correlation id is kept, a missing one is created, and the log line carries it with `path` and `service`;
- the store validates input, round trips orders, and gives 50 concurrent creates 50 unique ids.

## Results

`scripts/start-all.sh`:

```
api started pid <pid>
api up on http://localhost:8091
SERVICE        PORT     STATE  PID
api            8091     UP     <pid>
links
orders         http://localhost:8091/orders
metrics        http://localhost:8091/debug/vars
```

Four calls (POST valid, GET found, GET missing, POST invalid), then `/debug/vars` (only the keys of this service):

```
POST /orders 201 Location: /orders/ord-1 X-Correlation-Id: cid-123 {"id":"ord-1","item":"book","quantity":2}
GET /orders/ord-1 200 {"id":"ord-1","item":"book","quantity":2}
GET /orders/ord-9 404
POST /orders bad 400
{
  "requests_total": 4,
  "errors_total": 2,
  "requests_by_route": {
    "GET /orders/{id}": 2,
    "POST /orders": 2
  },
  "goroutines": 6,
  "uptime_seconds": 1.235232125
}
```

Log lines from `.run/logs/api.log` (timestamps removed):

```
{"level":"INFO","msg":"order created","order_id":"ord-1","correlation_id":"cid-123","path":"/orders","service":"expvar-metrics-fun"}
{"level":"INFO","msg":"invalid request","err":"item is required and quantity must be 1 to 100: invalid order","correlation_id":"QZIN4AK44PAMKGYMSKXWRPOETW","path":"/orders","service":"expvar-metrics-fun"}
{"level":"INFO","msg":"stopped","correlation_id":"","path":"","service":"expvar-metrics-fun"}
```

`scripts/stop-all.sh` then `scripts/status.sh`:

```
stopping
api stopped
stopped
SERVICE        PORT     STATE  PID
api            8091     DOWN   -
```

What this shows: the counters move with real traffic, the route map groups ids by pattern, and the request carrying `cid-123` logs with that id.

## Scripts

All scripts live in `scripts/` and run from any directory of the repository.

| Script | What it does |
|---|---|
| `./scripts/setup.sh` | Downloads modules and builds the binary |
| `./scripts/build-all.sh` | Builds `bin/expvar-metrics-fun` |
| `./scripts/start-all.sh` | Starts the service and prints the full link of each endpoint |
| `./scripts/status.sh` | Shows the service port as UP or DOWN |
| `./scripts/test-all.sh` | Runs every check and test suite |
| `./scripts/unit-test.sh` | Runs the unit tests with `-race` |
| `./scripts/stop-all.sh` | Stops the service |

Ports are declared in `scripts/ports.env`.

```bash
./scripts/setup.sh
./scripts/build-all.sh
./scripts/start-all.sh
./scripts/status.sh
./scripts/stop-all.sh
```

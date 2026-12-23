<p align="center"><img src="assets/logo.png" width="620" alt="sse-fun"></p>

`sse-fun` is a Server-Sent Events server in Go on port 8095. Clients open `GET /events` and get a `text/event-stream` that never ends. A hub fans out a tick every 2 seconds and every message sent to `POST /publish` to all connected clients. When a client goes away, `r.Context().Done()` fires and the client is removed from the hub. An embedded `index.html` shows the live stream. Standard library only.

## How it Works?

- `internal/hub.Hub` keeps a map of buffered channels, one per client, behind a mutex. `Subscribe` adds a channel and returns an unsubscribe function. `Publish` gives the event the next id and sends it to every channel without blocking.
- `Hub.Tick` runs a `time.Ticker` and publishes a `tick` event with the time until its context is cancelled.
- `GET /events` subscribes, sets `Content-Type: text/event-stream`, writes `: connected` and then waits in a `select` on `r.Context().Done()` and the client channel.
- Each event is written as `id:`, `event:` and one `data:` line per line of text, followed by a blank line. `http.ResponseController` moves the write deadline forward and calls `Flush` so the bytes leave right away.
- When the browser tab closes or the connection drops, the request context is done, the handler returns and the deferred unsubscribe removes the client.
- On SIGTERM, `RegisterOnShutdown` cancels the base context of every request, so open streams end and `Shutdown` does not wait for its timeout.

## Architecture

![sse-fun architecture](assets/architecture.png)

The [SVG source](assets/architecture.svg) uses the Caveat font, a wobble filter, pastel boxes and solid arrows.

## Features

- **Live stream with `EventSource`:** the browser reconnects by itself, the server only writes text.
- **Broadcast hub:** one publish reaches every connected client.
- **Slow clients do not block others:** a full client buffer drops the event for that client only.
- **Disconnect detection:** the client leaves the hub as soon as its request context is done.
- **Fast shutdown:** open streams are closed when the server shuts down.
- **Embedded UI:** `index.html` is in the binary with `go:embed`.

## Stack

- **Go 1.26:** `net/http` method patterns, `http.ResponseController`, `embed`, `log/slog`, `testing/synctest`.
- **Go standard library only:** no third party modules.
- **Plain HTML and JavaScript:** `EventSource` and `fetch`, no framework.

## Contracts

| Route | Request | Response |
|---|---|---|
| `GET /` | none | embedded `index.html` |
| `GET /events` | none | `200 text/event-stream`, events `tick` and `message` |
| `POST /publish` | `{"message":"text"}`, at most 1 KiB | `202 {"id":N}`, `400` for bad JSON, empty or too big |
| `GET /stats` | none | `200 {"clients":N}` |

Event format on the wire:

```
id: 26
event: message
data: hello from POST /publish

```

| Flag | Default | What it does |
|---|---|---|
| `-addr` | `:8095` | listen address |
| `-tick` | `2s` | interval between tick events |

## Key data structures and design decisions

- **`map[chan Event]struct{}` with a mutex, no hub goroutine:** subscribe, unsubscribe and publish are short critical sections, so there is no extra goroutine to start and stop.
- **Buffered channel per client (16) and `select` with `default` in `Publish`:** a stuck client loses events instead of blocking the publisher and every other client.
- **`broker` interface in `internal/web`:** the handler only needs `Subscribe`, `Publish` and `Count`, and it is defined where it is used.
- **`WriteTimeout` stays on the server:** normal routes keep a 10 second limit, and the SSE handler calls `ResponseController.SetWriteDeadline` before each write so a live stream is not cut, while a client that stops reading still times out.
- **`BaseContext` plus `RegisterOnShutdown`:** `http.Server.Shutdown` waits for active connections, and an SSE connection is always active. Cancelling the base context ends every stream.
- **Ids from the hub:** every event, tick or message, gets the next id, so a client can see if it missed events.

## How to run

```bash
./scripts/setup.sh
./scripts/start-all.sh
./scripts/ui.sh
./scripts/stop-all.sh
```

Then open `http://localhost:8095/` in more than one tab and publish a message from any of them.

## Printscreens

![sse-fun UI](printscreens/sse-ui.png)

The page right after it connected. The green `live` pill means the `EventSource` is open, and `clients: 1` comes from `GET /stats`. Two messages were sent with the form (`#21`, `#22`) between tick events from `Hub.Tick`. The newest event is on top, and the ids grow by one across ticks and messages because they come from the same hub.

## Tests

```bash
./scripts/test-all.sh
```

It runs `bash -n` on every script, `gofmt`, `go vet` and `go test -race`. The tests check that:

- a subscriber gets a published message flushed in SSE format (`id`, `event`, `data`, blank line), with `Content-Type: text/event-stream`;
- cancelling the request context ends the handler and the hub count goes back to 0. This test runs in `testing/synctest`, which fails if any goroutine is still blocked when the test ends, so no goroutine is left;
- a real HTTP client over `httptest.NewServer` gets the event without buffering, and closing the body removes the client;
- multi-line data becomes several `data:` lines;
- bad JSON, empty and oversized messages get 400 and nothing is broadcast;
- a slow subscriber never blocks `Publish`;
- `Hub.Tick` sends exactly 5 ticks in 5 seconds of fake time and stops when its context is cancelled.

## Results

`go test -v ./internal/...`:

```
--- PASS: TestEverySubscriberGetsEachPublishedEventInOrder
--- PASS: TestUnsubscribeStopsDeliveryAndDropsTheClient
--- PASS: TestSlowSubscriberDoesNotBlockPublish
--- PASS: TestTickPublishesOnScheduleAndStopsWithContext
ok  	github.com/diegopacheco/golang-playground/pocs/sse-fun/internal/hub
--- PASS: TestMiddlewareKeepsOrCreatesTheCorrelationID
    --- PASS: TestMiddlewareKeepsOrCreatesTheCorrelationID/an_upstream_id_is_kept_so_logs_join_across_services
    --- PASS: TestMiddlewareKeepsOrCreatesTheCorrelationID/a_missing_id_is_created_so_every_request_is_traceable
ok  	github.com/diegopacheco/golang-playground/pocs/sse-fun/internal/logx
--- PASS: TestSubscriberGetsPublishedMessageFlushedAndDisconnectUnregistersIt
--- PASS: TestPublishRejectsBadInputWithoutBroadcasting
    --- PASS: TestPublishRejectsBadInputWithoutBroadcasting/not_json
    --- PASS: TestPublishRejectsBadInputWithoutBroadcasting/empty_message
    --- PASS: TestPublishRejectsBadInputWithoutBroadcasting/over_the_size_limit
--- PASS: TestFormatSplitsMultilineDataSoTheBrowserKeepsTheNewlines
--- PASS: TestEventsReachARealHTTPClientWithoutBuffering
ok  	github.com/diegopacheco/golang-playground/pocs/sse-fun/internal/web
```

A Go client reading `GET /events` for 4.5 seconds while it sends one `POST /publish` against the running server:

```
HTTP 200 text/event-stream
: connected

id: 25
event: tick
data: 13:11:18

id: 26
event: message
data: hello from POST /publish

POST /publish -> 202 {"id":26}
id: 27
event: tick
data: 13:11:20

id: 28
event: tick
data: 13:11:22
```

What this shows: the published message (`id: 26`) sits between two tick events in the same stream, and each event arrives as soon as it is published. After the client left, `GET /stats` returned `{"clients":0}` and the log said `client disconnected`, so the disconnect was detected.

## Scripts

All scripts live in `scripts/` and run from any directory of the repository.

| Script | What it does |
|---|---|
| `./scripts/setup.sh` | Downloads modules and builds the binary |
| `./scripts/build-all.sh` | Builds `bin/sse-fun` |
| `./scripts/start-all.sh` | Starts the server and prints the UI and stream links |
| `./scripts/status.sh` | Shows the server port as UP or DOWN |
| `./scripts/ui.sh` | Opens the UI in the browser |
| `./scripts/test-all.sh` | Runs bash -n, gofmt, go vet and the unit tests |
| `./scripts/unit-test.sh` | Runs the unit tests with the race detector |
| `./scripts/stop-all.sh` | Stops the server |

Ports are declared in `scripts/ports.env`.

```bash
./scripts/setup.sh
./scripts/build-all.sh
./scripts/start-all.sh
./scripts/status.sh
./scripts/ui.sh
./scripts/stop-all.sh
```

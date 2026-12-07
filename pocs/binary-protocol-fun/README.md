<p align="center"><img src="assets/logo.png" width="620" alt="binary-protocol-fun"></p>

`binary-protocol-fun` is a TCP key value server on port 9096 and a client that speak a custom framed binary protocol. Every message is a frame: an 8 byte header with magic, version, type and a `uint32` length in big endian, then the payload. The commands are `SET`, `GET` and `DEL` on an in-memory map. Standard library only.

## How it Works?

- `internal/codec.Encode` writes the header with `encoding/binary.BigEndian` and the payload in one `Write`. It refuses payloads over 1 MiB.
- `internal/codec.Decode` reads the header with `io.ReadFull`, checks magic and version, checks the length against the 1 MiB limit before allocating, then reads exactly that many payload bytes.
- `internal/message` puts a request in a frame: `GET` and `DEL` carry the key, `SET` carries a `uint16` key length, the key and the value.
- `internal/server.Serve` accepts connections and starts one goroutine per connection. Each goroutine loops on `Decode`, applies the request to `internal/store` and writes an `OK`, `NOT_FOUND` or `ERROR` frame.
- A bad payload inside a good frame gets an `ERROR` reply and the connection stays open. A bad header (wrong magic, wrong version, too large) gets an `ERROR` reply and the connection is closed, because the byte stream cannot be trusted after that.
- Shutdown is driven by the context: `context.AfterFunc(ctx, ...)` closes the listener and every open connection, and `Serve` waits for all connection goroutines before it returns.

## Architecture

![binary-protocol-fun architecture](assets/architecture.png)

The [SVG source](assets/architecture.svg) uses the Caveat font, a wobble filter, pastel boxes and solid arrows.

## Features

- **Framed binary protocol:** fixed 8 byte header, so the reader always knows how much to read next.
- **Size limit before allocation:** a header that claims 4 GiB is refused without allocating it.
- **Typed errors:** `ErrBadMagic`, `ErrBadVersion`, `ErrTooLarge`, `ErrShortRead`, checked with `errors.Is`.
- **Shared in-memory KV:** every connection sees the same map.
- **Context shutdown:** SIGTERM cancels the context and every connection is closed.
- **Hex view in the client:** `-hex` prints the exact request bytes.
- **Fuzzed decoder:** `FuzzDecode` checks that random bytes never panic and that a decoded frame encodes back to the same bytes.

## Stack

- **Go 1.26:** `net`, `encoding/binary`, `io`, `context.AfterFunc`, `sync.WaitGroup.Go`, `log/slog`, native fuzzing.
- **Go standard library only:** no third party modules.

## Contracts

Frame layout (all numbers big endian):

| Offset | Size | Field | Value |
|---|---|---|---|
| 0 | 2 | magic | `0xB17E` |
| 2 | 1 | version | `1` |
| 3 | 1 | type | see below |
| 4 | 4 | length | payload size, at most 1 MiB |
| 8 | length | payload | depends on type |

| Type | Code | Payload |
|---|---|---|
| `SET` | `0x01` | `uint16` key length, key, value |
| `GET` | `0x02` | key |
| `DEL` | `0x03` | key |
| `OK` | `0x81` | value for `GET`, empty otherwise |
| `NOT_FOUND` | `0x82` | empty |
| `ERROR` | `0x83` | error text |

Binaries:

| Binary | Usage |
|---|---|
| `cmd/server` | `server [-addr :9096]` |
| `cmd/client` | `client [-addr localhost:9096] [-hex] set KEY VALUE \| get KEY \| del KEY` |

## Key data structures and design decisions

- **`codec.Frame{Type, Payload}`** is the only thing the codec knows. Commands live in `internal/message`, so the framing can be tested and fuzzed alone.
- **`codec.Type` is a typed `uint8`** with a `String` method, so logs say `SET` and not `1`.
- **`ErrShortRead` wraps the io error with two `%w`:** callers can check both `ErrShortRead` and `io.ErrUnexpectedEOF`. A clean `io.EOF` at a frame boundary stays `io.EOF`, so the server can tell a normal disconnect from a cut frame.
- **`kv` interface in `internal/server`:** the server only needs `Set`, `Get` and `Del`; it is defined where it is used.
- **`store.Store` copies values in and out:** the server reuses no buffers today, but a caller that does cannot change stored data by mistake.
- **`client.Client` holds a mutex around write then read:** one request and one reply at a time on a connection, so replies cannot be mixed when a client is shared by goroutines.
- **Per connection correlation id:** `logx.Conn` gives each TCP connection its own id and uses the remote address as the log `path`.

## How to run

```bash
./scripts/setup.sh
./scripts/start-all.sh
./scripts/cli.sh -hex set greeting hello
./scripts/cli.sh get greeting
./scripts/cli.sh del greeting
./scripts/stop-all.sh
```

## Tests

```bash
./scripts/test-all.sh
```

It runs `bash -n` on every script, `gofmt`, `go vet`, `go test -race` and 10 seconds of `FuzzDecode` (`FUZZTIME=1m ./scripts/fuzz-test.sh` for longer). The tests check that:

- frames round-trip for empty, small, binary and exactly 1 MiB payloads, and several frames on one stream decode in order, ending with `io.EOF`;
- the header bytes are exactly `b1 7e 01 02 00 00 00 02` for a 2 byte `GET`, so the layout is big endian;
- `Encode` refuses a payload over the limit and writes nothing; `Decode` refuses bad magic, bad version, a 4 GiB length, a cut header and a cut payload with the right error;
- requests round-trip through frames, and broken `SET` payloads are `ErrMalformed`;
- over `127.0.0.1:0`: set, get and del work and are shared across connections; a malformed request gets `ERROR` and the connection still works; a corrupt header gets `ERROR` and the connection is closed; 8 clients doing 50 set and get each never see another client's value; cancelling the context makes `Serve` return and closes open connections.

## Results

`go test -v ./internal/...`:

```
--- PASS: TestEncodeDecodeRoundTrip
--- PASS: TestHeaderLayoutIsBigEndian
--- PASS: TestFramesBackToBackOnOneStream
--- PASS: TestEncodeRejectsOversizedPayload
--- PASS: TestDecodeRejectsCorruptFrames
--- PASS: FuzzDecode
ok  	github.com/diegopacheco/golang-playground/pocs/binary-protocol-fun/internal/codec
--- PASS: TestEveryConnectionLogsItsOwnCorrelationID
ok  	github.com/diegopacheco/golang-playground/pocs/binary-protocol-fun/internal/logx
--- PASS: TestRequestsSurviveFraming
--- PASS: TestParseRejectsBrokenPayloads
--- PASS: TestSetRefusesKeysThatDoNotFitTheLengthField
ok  	github.com/diegopacheco/golang-playground/pocs/binary-protocol-fun/internal/message
--- PASS: TestSetGetDelOverTCP
--- PASS: TestMalformedRequestGetsAnErrorAndTheConnectionStaysUsable
--- PASS: TestCorruptFramesCloseTheConnection
--- PASS: TestConcurrentClientsDoNotMixReplies
--- PASS: TestCancelStopsServeAndClosesOpenConnections
ok  	github.com/diegopacheco/golang-playground/pocs/binary-protocol-fun/internal/server
--- PASS: TestStoreKeepsItsOwnCopyOfValues
--- PASS: TestDelReportsWhetherTheKeyExisted
ok  	github.com/diegopacheco/golang-playground/pocs/binary-protocol-fun/internal/store
```

Fuzzing (`./scripts/fuzz-test.sh`):

```
fuzz codec.Decode for 10s
fuzz: elapsed: 0s, gathering baseline coverage: 0/3 completed
fuzz: elapsed: 0s, gathering baseline coverage: 3/3 completed, now fuzzing with 16 workers
fuzz: elapsed: 3s, execs: 3381883 (1127259/sec), new interesting: 10 (total: 13)
fuzz: elapsed: 6s, execs: 6599889 (1072521/sec), new interesting: 10 (total: 13)
fuzz: elapsed: 9s, execs: 10035504 (1145181/sec), new interesting: 10 (total: 13)
fuzz: elapsed: 10s, execs: 11212814 (1075544/sec), new interesting: 10 (total: 13)
PASS
```

`./scripts/cli.sh` against the running server:

```
request frame (23 bytes):
00000000  b1 7e 01 01 00 00 00 0f  00 08 67 72 65 65 74 69  |.~........greeti|
00000010  6e 67 68 65 6c 6c 6f                              |nghello|
SET greeting: OK
GET greeting: hello
request frame (16 bytes):
00000000  b1 7e 01 02 00 00 00 08  67 72 65 65 74 69 6e 67  |.~......greeting|
GET greeting: hello
DEL greeting: OK
GET greeting: NOT_FOUND
error: usage: client [-addr host:port] [-hex] set KEY VALUE | get KEY | del KEY
```

Server log for the first call:

```
{"time":"2026-12-05T13:15:11.455677-08:00","level":"INFO","msg":"connected","correlation_id":"BGIVVGLDAI2S5HC7546KZIUHAK","path":"[::1]:PORT","user_id":"","service":"binary-protocol-fun"}
{"time":"2026-12-05T13:15:11.45571-08:00","level":"INFO","msg":"request","op":"SET","key":"greeting","correlation_id":"BGIVVGLDAI2S5HC7546KZIUHAK","path":"[::1]:PORT","user_id":"","service":"binary-protocol-fun"}
{"time":"2026-12-05T13:15:11.455816-08:00","level":"INFO","msg":"disconnected","correlation_id":"BGIVVGLDAI2S5HC7546KZIUHAK","path":"[::1]:PORT","user_id":"","service":"binary-protocol-fun"}
```

What this shows: the `SET` frame is 23 bytes: 8 header bytes (`b1 7e` magic, version `01`, type `01`, length `0x0f` = 15) and 15 payload bytes (`00 08` key length, `greeting`, `hello`). After `DEL`, `GET` returns `NOT_FOUND`.

## Scripts

All scripts live in `scripts/` and run from any directory of the repository.

| Script | What it does |
|---|---|
| `./scripts/setup.sh` | Downloads modules and builds the binaries |
| `./scripts/build-all.sh` | Builds `bin/server` and `bin/client` |
| `./scripts/cli.sh` | Runs the client against the server, passing every argument through |
| `./scripts/start-all.sh` | Starts the server and prints its full address |
| `./scripts/status.sh` | Shows the server port as UP or DOWN |
| `./scripts/test-all.sh` | Runs bash -n, gofmt, go vet, the unit tests and the fuzz test |
| `./scripts/unit-test.sh` | Runs the unit tests with the race detector |
| `./scripts/fuzz-test.sh` | Fuzzes `codec.Decode` for `FUZZTIME` (default 10s) |
| `./scripts/stop-all.sh` | Stops the server |

Ports are declared in `scripts/ports.env`.

```bash
./scripts/setup.sh
./scripts/build-all.sh
./scripts/start-all.sh
./scripts/status.sh
./scripts/stop-all.sh
```

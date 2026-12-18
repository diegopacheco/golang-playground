<p align="center"><img src="assets/logo.png" width="620" alt="mtls-fun"></p>

`mtls-fun` is a mutual TLS server and client in Go. A Go program makes a CA, a server cert and client certs with `crypto/x509` and `crypto/ecdsa`. The server on port 8443 only talks to clients that show a cert signed by its CA, over TLS 1.3, and it answers with the client's name taken from the cert. Standard library only.

## How it Works?

- `cmd/certs` creates two CAs (`mtls-fun CA` and `rogue CA`) with ECDSA P-256 keys, then issues `localhost` (server), `alice` (client, trusted CA) and `mallory` (client, rogue CA) into `.run/certs`.
- `internal/pki` sets the role of each cert with the extended key usage: `ServerAuth` for the server, `ClientAuth` for clients. A client cert cannot pose as a server and the reverse.
- `internal/tlsconf.Server` sets `ClientAuth: tls.RequireAndVerifyClientCert`, `ClientCAs` to the `mtls-fun CA` pool and `MinVersion: tls.VersionTLS13`. The same function is used by `cmd/server` and by the tests.
- During the handshake the server checks the client chain. No cert or an unknown CA ends the connection with a TLS alert, so the HTTP handler never runs.
- `internal/api` reads the CN from `r.TLS.PeerCertificates[0]`, logs it as `user_id` and returns it as JSON.
- `cmd/client` builds one `http.Client` (`internal/client`) with the CA pool and the chosen identity, and forwards `X-Correlation-Id`.

## Architecture

![mtls-fun architecture](assets/architecture.png)

The [SVG source](assets/architecture.svg) uses the Caveat font, a wobble filter, pastel boxes and solid arrows.

## Features

- **Cert generation in Go:** no openssl, one run makes every file the POC needs.
- **Required client certs:** the server refuses the connection before HTTP when the client has no cert or a cert from another CA.
- **TLS 1.3 only:** a TLS 1.2 client is refused even with a valid cert.
- **Identity from the cert:** the CN is the user, no password or token.
- **Structured logs:** handshake failures and requests go to slog JSON with correlation id and `user_id`.

## Stack

- **Go 1.26:** `crypto/tls`, `crypto/x509`, `crypto/ecdsa`, `net/http` with method patterns, `log/slog`.
- **Go standard library only:** no third party modules.

## Contracts

HTTP over mutual TLS on `https://localhost:8443`.

| Route | Auth | Response |
|---|---|---|
| `GET /hello` | client cert signed by `mtls-fun CA` | `200 {"cn","message","tls_version","correlation_id"}` |

Binaries:

| Binary | Flag | Default | What it does |
|---|---|---|---|
| `cmd/certs` | `-dir` | `.run/certs` | output directory for the PEM files |
| `cmd/server` | `-addr` | `:8443` | listen address |
| `cmd/server` | `-certs` | `.run/certs` | directory with `ca.pem`, `server.pem`, `server-key.pem` |
| `cmd/client` | `-url` | `https://localhost:8443` | server base URL |
| `cmd/client` | `-identity` | `client` | cert to present: `client`, `intruder` or `none` |

## Key data structures and design decisions

- **`pki.Authority`** holds the CA cert and key and signs leaf certs. The CA key is never written to disk; only the leaf certs and keys are.
- **`pki.Usage` (`Server`, `Client`)** is a typed constant that picks the extended key usage and, for the server, the `localhost`, `127.0.0.1` and `::1` SANs.
- **One TLS policy:** `tlsconf.Server` and `tlsconf.Client` are the only places that build a `tls.Config`, so the tests check the same policy the server runs.
- **`GetClientCertificate` in the client:** the Go client does not send a cert whose issuer is not in the server's list of accepted CAs. The rogue cert would never be sent and the test would only check "no cert". Returning the cert from `GetClientCertificate` makes the client send it, so the server has to reject it.
- **The handler still checks `r.TLS`:** if someone mounts the routes without TLS, the handler answers 401 instead of panicking.
- **Handshake errors go to slog:** `http.Server.ErrorLog` is a `slog.NewLogLogger`, so rejected clients show up in the JSON log.

## How to run

```bash
./scripts/setup.sh
./scripts/start-all.sh
./scripts/cli.sh -identity client
./scripts/cli.sh -identity intruder
./scripts/cli.sh -identity none
./scripts/stop-all.sh
```

## Tests

```bash
./scripts/test-all.sh
```

It runs `bash -n` on every script, `gofmt`, `go vet` and `go test -race`. The API tests start the real routes with `httptest.NewUnstartedServer` and `tlsconf.Server`, all in process. They check that:

- a client with a cert from the trusted CA gets 200, its CN is echoed and the correlation id is forwarded;
- a client without a cert and a client with a cert from another CA both fail, and a counter proves the handler never ran;
- a TLS 1.2 client with a valid cert is refused;
- certs chain only to their own CA and only for their own role (server or client);
- PEM files written to disk load back as a key pair, and a CA file with no cert is an error.

## Results

`go test -v ./internal/...`:

```
--- PASS: TestTrustedClientCertIsAcceptedAndItsCNReachesTheHandler
--- PASS: TestUntrustedClientsNeverReachTheHandler
--- PASS: TestTLS12ClientIsRefusedEvenWithAValidCert
--- PASS: TestHandlerRefusesRequestsWithoutPeerCertificates
ok  	github.com/diegopacheco/golang-playground/pocs/mtls-fun/internal/api
--- PASS: TestMiddlewareKeepsOrCreatesTheCorrelationID
ok  	github.com/diegopacheco/golang-playground/pocs/mtls-fun/internal/logx
--- PASS: TestIssuedCertsChainOnlyToTheirOwnCAForTheirOwnRole
--- PASS: TestPairSurvivesTheTripThroughFiles
--- PASS: TestReadPoolRejectsFilesWithoutCertificates
ok  	github.com/diegopacheco/golang-playground/pocs/mtls-fun/internal/pki
```

`./scripts/start-all.sh` then the three identities with `./scripts/cli.sh`:

```
server started pid 33578
SERVICE    PORT     STATE  PID
server     8443     UP     33578
server up on https://localhost:8443/hello
identity: client
accepted: hello alice (cn=alice, TLS 1.3, correlation_id=UPABHEVURH4G3EAF464BEJS6SW)
identity: intruder
rejected: get /hello: Get "https://localhost:8443/hello": remote error: tls: unknown certificate authority
identity: none
rejected: get /hello: Get "https://localhost:8443/hello": remote error: tls: certificate required
```

Server log for the same three calls (`.run/logs/server.log`):

```
{"time":"2026-12-05T13:05:01.21348-08:00","level":"INFO","msg":"hello","cn":"alice","tls":"TLS 1.3","correlation_id":"UPABHEVURH4G3EAF464BEJS6SW","path":"/hello","user_id":"alice","service":"mtls-fun"}
{"time":"2026-12-05T13:05:01.253294-08:00","level":"WARN","msg":"http: TLS handshake error from [::1]:PORT: tls: failed to verify certificate: x509: certificate signed by unknown authority","correlation_id":"","path":"","user_id":"","service":"mtls-fun"}
{"time":"2026-12-05T13:05:01.281711-08:00","level":"WARN","msg":"http: TLS handshake error from [::1]:PORT: tls: client didn't provide a certificate","correlation_id":"","path":"","user_id":"","service":"mtls-fun"}
```

What this shows: only `alice` reaches the handler. `mallory` is stopped with `unknown certificate authority` and the client without a cert with `certificate required`. Both are handshake errors, so no HTTP request is ever logged for them.

## Scripts

All scripts live in `scripts/` and run from any directory of the repository.

| Script | What it does |
|---|---|
| `./scripts/setup.sh` | Downloads modules, builds the binaries and generates the certs |
| `./scripts/build-all.sh` | Builds `bin/certs`, `bin/server` and `bin/client` |
| `./scripts/cli.sh` | Runs the mTLS client against the server, passing every argument through |
| `./scripts/start-all.sh` | Starts the server and prints its full link |
| `./scripts/status.sh` | Shows the server port as UP or DOWN |
| `./scripts/test-all.sh` | Runs bash -n, gofmt, go vet and the unit tests |
| `./scripts/unit-test.sh` | Runs the unit tests with the race detector |
| `./scripts/stop-all.sh` | Stops the server |

Ports are declared in `scripts/ports.env`.

```bash
./scripts/setup.sh
./scripts/build-all.sh
./scripts/start-all.sh
./scripts/status.sh
./scripts/stop-all.sh
```

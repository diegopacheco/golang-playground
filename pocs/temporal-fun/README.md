<p align="center"><img src="assets/logo.png" width="620" alt="temporal-fun"></p>

A durable trip booking saga on Temporal with the Go SDK. The `BookTrip` workflow reserves a hotel, reserves a flight
and charges the payment. When the payment is declined (amount above the card limit) the workflow runs the
compensations in reverse order: cancel the flight, then cancel the hotel. A worker runs the workflow and the
activities, a starter launches trips, and the Temporal dev server keeps the full event history visible in its Web UI.

## How it Works?

1. `scripts/start-all.sh` runs `temporal server start-dev` (gRPC `:7233`, UI `:8233`, history in `.run/temporal.db`) and `bin/worker`.
2. The worker polls task queue `trip-saga` and registers `BookTrip` and the `Activities` struct.
3. `bin/starter` calls `ExecuteWorkflow` with the trip id as the workflow id and waits for the result.
4. `BookTrip` runs `ReserveHotel`, pushes `CancelHotel` on the saga stack, runs `ReserveFlight`, pushes `CancelFlight`, then runs `ChargePayment`.
5. `ChargePayment` returns a non retryable `PaymentDeclined` error when the amount is above the card limit (default 200000 cents).
6. On any step failure `rollback` takes a disconnected context and pops the stack last in first out: `CancelFlight`, then `CancelHotel`.
7. The workflow fails with a `TripCompensated` application error that wraps the original cause, so the UI shows the run as Failed with the reason.
8. If an undo fails the remaining undos still run, and the error type becomes `CompensationFailed` so an operator knows manual work is needed.
9. Every activity call, retry and result is an event in the history, so a crashed worker resumes from the last recorded step.

## Architecture

![temporal-fun architecture](assets/architecture.png)

## Features

* Saga with compensations registered only after the step they undo succeeded.
* Compensations run in reverse order on a disconnected context, so they also run when the workflow is cancelled.
* Non retryable business failure (`PaymentDeclined`) versus retryable infrastructure failures (3 attempts with backoff).
* Reservation and payment ids derived from the trip id, so an activity retry does not create a second booking.
* Workflow test suite with `go.temporal.io/sdk/testsuite` that asserts the exact activity order.
* `scripts/saga.sh` runs one trip that books and one that is compensated, then reads the history with `temporal workflow show` and checks the activity order.
* Graceful shutdown: the worker stops on SIGINT and SIGTERM through `worker.InterruptCh()`.

## Stack

| Piece | Version |
|---|---|
| Go | 1.26 |
| go.temporal.io/sdk | v1.51.0 |
| github.com/stretchr/testify (mock matchers in tests) | v1.10.0 |
| Temporal CLI dev server | CLI 1.7.3, Server 1.31.2, UI 2.49.1 |

## Contracts

There is no REST API. The contracts are the workflow and its activities on task queue `trip-saga`.

### Workflow `BookTrip(Request) (Result, error)`

```json
{"trip_id":"trip-booked-1","customer":"ana","hotel":"Copacabana Palace","flight":"LA8084","amount_cents":120000}
```

Success result:

```json
{"trip_id":"trip-booked-1","status":"BOOKED","hotel_confirmation":"HTL-trip-booked-1","flight_confirmation":"FLT-trip-booked-1","payment_id":"PAY-trip-booked-1"}
```

Failure: an `ApplicationError` of type `TripCompensated` (all undos ran) or `CompensationFailed` (some undo failed),
whose cause chain keeps the original error such as `PaymentDeclined`.

### Activities

| Activity | Input | Output | Compensated by |
|---|---|---|---|
| `ReserveHotel` | `Request` | `HotelReservation` | `CancelHotel` |
| `ReserveFlight` | `Request` | `FlightReservation` | `CancelFlight` |
| `ChargePayment` | `Request` | `Payment` or `PaymentDeclined` | last step, nothing to undo |

### Starter CLI

```bash
bin/starter -trip trip-42 -customer ana -amount 120000
```

Prints `trip=... status=BOOKED ...` or `trip=... status=COMPENSATED reason="..."` and exits 0; any other failure exits 1.

### Config (env)

| Env | Default |
|---|---|
| `TEMPORAL_ADDRESS` | `localhost:7233` |
| `TEMPORAL_NAMESPACE` | `default` |
| `CARD_LIMIT_CENTS` | `200000` |

## Key design decisions

* The saga is a tiny stack inside the workflow (`saga.go`), not a library. Temporal already makes the stack durable because it is rebuilt by replaying history.
* The undo is pushed after the step succeeds, so a failed `ReserveFlight` only cancels the hotel.
* `rollback` uses `workflow.NewDisconnectedContext` so a cancel request on the workflow does not cancel its own cleanup.
* `PaymentDeclined` is non retryable: retrying a declined card is wasted work. Timeouts and transient errors still retry 3 times.
* The workflow returns an error instead of a "compensated" result, so the Temporal UI and visibility queries show the truth: the trip failed.
* Activity ids are derived from the trip id to keep retries idempotent.
* Worker and starter set an explicit client identity, so the history does not carry the host name.

## Temporal vs DBOS Transact

Compared with the sibling POC [`../dbos-transact-fun`](../dbos-transact-fun), which runs an order workflow with DBOS Transact on PostgreSQL:

| Topic | temporal-fun (Temporal) | dbos-transact-fun (DBOS Transact) |
|---|---|---|
| Runtime | Separate Temporal server (here `temporal server start-dev`) plus your worker processes | A library inside your app process, no extra server |
| Durable state | Event history kept by the Temporal server | Workflow and step checkpoints in your PostgreSQL |
| Recovery model | Deterministic replay of workflow code against history | Re-run the workflow and skip steps already checkpointed |
| Workflow code rules | Must be deterministic: use `workflow.Context`, `workflow.Now`, no goroutines or direct IO | Plain Go functions; steps wrapped with `dbos.RunAsStep` |
| Communication | Starter and worker talk to the server over gRPC through a task queue | App calls `dbos.RunWorkflow` directly; HTTP is your own |
| Saga and compensation | Hand written stack in the workflow, durable thanks to history replay; shown here in reverse order | Same idea would be hand written; that POC has no compensation, it only runs payment, inventory, notification in order |
| Retries | Per activity retry policy, non retryable error types | Configured per step in DBOS; that POC uses the defaults |
| Testing | `testsuite` runs workflows in memory with time skipping and activity mocks, no server | That POC tests against a running PostgreSQL through its HTTP endpoints |
| UI and operations | Built in Web UI with timeline, event history, reset, signals, queries | Workflow state lives in Postgres tables you can query; no UI ships with the library |
| Operational cost | One more distributed system to run (server, persistence, visibility) | Only Postgres, which most apps already have |

Rule of thumb: pick Temporal when many services and languages share long running workflows and you want the server,
UI and replay model; pick DBOS when a single Go service with Postgres needs durable steps without new infrastructure.

## How to run

```bash
./scripts/setup.sh
./scripts/start-all.sh
./scripts/saga.sh
./scripts/ui.sh
./scripts/stop-all.sh
```

## How to test

```bash
./scripts/test-all.sh
```

It runs `gofmt -l`, `go vet ./...` and `go test -race -count=1 ./...`. The workflow tests use
`testsuite.TestWorkflowEnvironment` and record every started activity, then assert:

* approved payment: `ReserveHotel ReserveFlight ChargePayment`, no compensation, status `BOOKED`.
* declined payment: `... ChargePayment CancelFlight CancelHotel`, error `TripCompensated` caused by `PaymentDeclined`.
* flight failure: `ReserveHotel ReserveFlight CancelHotel`, the flight is never cancelled because it never existed.
* failing undo: `CancelFlight` fails and `CancelHotel` still runs, error `CompensationFailed`.

Activity tests check the card limit is inclusive, a decline is non retryable, and reservation ids are stable across retries.

## Printscreens

### Workflow list

![Workflow list](printscreens/01-temporal-workflows.png)

After `scripts/saga.sh`: one `BookTrip` run Completed (booked) and one Failed (compensated), both on task queue `trip-saga`.

### Booked trip

![Booked trip](printscreens/02-temporal-booked.png)

The completed run with its input and `BOOKED` result. The timeline shows only the three forward steps, no compensation ran.

### Compensated trip timeline

![Compensated trip timeline](printscreens/03-temporal-compensated.png)

The failed run. The result panel shows `TripCompensated` wrapping the `PaymentDeclined` cause. The timeline shows
`ChargePayment` in red, then `CancelFlight`, then `CancelHotel`: the reverse of the booking order.

### Compensated trip history

![Compensated trip history](printscreens/04-temporal-compensated-history.png)

The compact event history, newest first: `CancelHotel`, `CancelFlight`, the failed `ChargePayment` with the decline
message, then the reservations, each executed by `trip-worker`.

## Scripts

All scripts live in `scripts/` and run from any directory of the repository.

| Script | What it does |
|---|---|
| `./scripts/setup.sh` | Checks the temporal CLI, downloads Go modules and builds `bin/worker` and `bin/starter` |
| `./scripts/start-all.sh` | Starts the Temporal dev server and the worker and prints the full link of each one |
| `./scripts/status.sh` | Shows every service port and the worker as UP or DOWN |
| `./scripts/saga.sh` | Runs one booked and one compensated trip and checks their history order |
| `./scripts/test-all.sh` | Runs gofmt, go vet and the race enabled test suite |
| `./scripts/ui.sh` | Opens the Temporal Web UI workflow list |
| `./scripts/stop-all.sh` | Stops every service |

Ports are declared in `scripts/ports.env`: temporal `7233`, temporalui `8233`.

```bash
./scripts/setup.sh
./scripts/start-all.sh
./scripts/status.sh
./scripts/ui.sh
./scripts/stop-all.sh
```

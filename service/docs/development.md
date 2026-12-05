# Development

Paths in this guide start at the service module. In the template checkout, that's `service/`. In a repo created by `scripts/new-service.sh`, it's the repo root. Run `make` from the repo root in either layout. Run it without arguments to list the targets.

- [Run](#run)
- [Where code lives](#where-code-lives)
- [How dependencies fit](#how-dependencies-fit)
- [Recipes](#recipes)
  - [HTTP endpoint](#add-an-http-endpoint)
  - [CLI command](#add-a-cli-command)
  - [Periodic worker job](#add-a-periodic-worker-job)
  - [Outbox event](#publish-and-consume-an-outbox-event)
  - [Migration](#add-a-migration)
  - [Feature package](#add-a-feature-package)

## Run

`scripts/dev.sh` implements the run targets in both layouts. Targets that need service settings load `.env` from the repo root. Exported variables take precedence, even when empty.

| Target | What it does |
|---|---|
| `make env` | Create `.env` from `.env.example` with random secrets and mode `600`. Use `demo-key`, `demo-owner`, and `demo-webhook` as the API key ID, API key owner, and webhook key ID. Keep any existing `.env` and write secrets only to the file. |
| `make db-up` | Run `docker compose up -d mysql` and wait for MySQL to accept `SELECT 1`. |
| `make db-down` | Run `docker compose down`. |
| `make migrate` | Run `go run ./cmd/migrate`. It loads settings and calls `migrate.Apply`. |
| `make run` | Run `go run ./cmd/api` in the foreground. |
| `make run-worker` | Run `go run ./cmd/worker` in the foreground. |
| `make token` | Print a demo JWT from `cmd/minttoken`. |
| `make rates` | Run `go run ./examples/publicrates`. It needs no database. |
| `make call` | Mint a token and run `examples/callapi` against a running API. A non-empty `IDEMPOTENCY_KEY` is reused. Otherwise the script generates one. The target fails if the client exits nonzero or any expected status is missing or different. |
| `make cmd CMD=./cmd/hello` | Run the given Go package from the service module. |
| `make demo` | Run the API, worker, and example client together. |
| `make fmt-check vet test-race lint build` | Run the local equivalents of these CI checks. `make test-integration` needs `MYSQL_TEST_DSN`. |

The default `make demo` setup needs `python3`, `curl`, and Docker with Compose. To use an existing MySQL server, export a non-empty `MYSQL_DSN` before running it. A DSN in `.env` alone won't skip Docker. In this mode, use a TCP DSN of the form `user[:password]@tcp(host:port)/database` and install the `mysql` client or point `MYSQL_CLIENT` to it.

Include `parseTime=true` in the DSN. Leave `multiStatements` and `clientFoundRows` disabled.

1. The demo creates `.env` if needed, starts Compose MySQL unless you supplied a DSN in the environment, and applies migrations.
2. It checks the API port before building and starting `cmd/api` and `cmd/worker` in the background. If the port is already in use, it exits before starting either process or sending a request to that port. It waits for `GET /readyz` to return 200.
3. It runs `examples/callapi` with a fresh key (`demo-` plus random hex). The example on its own defaults to `example-key-1`. The client must exit 0. The expected statuses are create 201, replay 201, get 200, cancel 200, board 200, and webhook 202.
4. It polls `order_projections` for that order's `order.created` and `order.cancelled` rows. It prints the rows it finds and stops the API and worker. It also stops them on failure or Ctrl-C.

## Where code lives

| What | Where |
|---|---|
| HTTP API | `cmd/api` calls `bootstrap.RunAPI` and logs with `SERVICE_NAME`. `internal/bootstrap/http.go` registers routes. Handlers live in `internal/<feature>/httpapi`. |
| CLI command | `cmd/<name>/main.go`. `cmd/minttoken` prints one HS256 token to stdout. It accepts `-subject` (default `demo-user`), `-email`, `-roles`, and `-scopes`. |
| Worker | `cmd/worker` starts `bootstrap.RunWorker` and logs with `SERVICE_NAME` plus `-worker`. `internal/bootstrap/worker.go` connects the relay to `internal/order/consumer` and sets up the cleanup loop. |
| Event consumer | `internal/<feature>/consumer`. The order consumer writes `order_projections`. |
| Store | `internal/<feature>/mysqlstore`. |
| Migrations | `internal/migrate`. SQL files live in `internal/migrate/sql/*.sql`. |
| Configuration and wiring | `internal/config` and `internal/bootstrap`. |
| Use cases and ports | Use cases live directly in `internal/<feature>/`. Their interfaces live in `ports.go`. |
| Domain types and constants | `internal/<feature>/domain` and `internal/<feature>/constants`. |
| Examples | `examples/callapi` uses a running API. `examples/publicrates` calls Coinbase, ER-API, and Frankfurter directly. `examples/gormtx` shows a GORM transaction that also writes to the outbox. |

## How dependencies fit

### Wiring

`internal/bootstrap` wires dependencies by hand. `RunAPI` opens MySQL, sets up tracing, and serves HTTP until shutdown. The lifecycle handles `SIGINT` and `SIGTERM`. `wire.go` builds the MySQL repository, authenticators, and rate providers, then passes the dependencies to the order use cases.

```go
	create := order.CreateOrder{
		DB: db, Orders: repo, Outbox: store, Rates: rates, TTL: settings.IdempotencyTTL,
	}
```

Use cases define the interfaces they need in `ports.go`, such as `RateSource`, `OrderReader`, `OrderWriter`, and `OutboxWriter`. Adapters define their own interfaces for the use cases they call, such as `httpapi.Creator`, `Reader`, and `Canceller`. `bootstrap/rates.go` adapts `marketrate.Quotes` to `order.RateSource`.

`config.Load` reads the process environment into `Settings` and checks the required settings. `Validate` checks secret lengths and other constraints. The API and worker pass `Settings` to bootstrap, which copies the fields each use case needs, such as `CreateOrder.TTL`.

### Import rules

`architecture_test.go` checks imports in non-test Go files under the service module and the local `kit` when it finds one. It skips `vendor` and `.git`.

| Package | Allowed imports from `internal/` |
|---|---|
| `internal/<feature>/domain` | Its own `constants`. It also cannot import `net/http`, `database/sql`, Gin, or GORM. |
| `internal/<feature>/` | Its own `domain` and `constants`. It can use `database/sql`. Gin and GORM are disallowed. |
| `internal/marketrate/remote` | Its own `domain` and `constants`. This is the only declared helper. |
| Adapters | Their own feature root, `domain`, `constants`, and any declared helper. Other service packages are off limits. A new feature subdirectory counts as an adapter unless the test treats it as a core package or helper. |

Keep imports within a feature. `bootstrap`, `config`, and `migrate` are infrastructure packages. Use `bootstrap` to connect features and adapters. `kit` cannot import the service module.

### Runtime dependencies

**MySQL.** The API, worker, and migration command all use `database.Open`. It validates the DSN and pings MySQL. If the ping fails at startup, the command exits before doing its work. Once the API is serving, `/readyz` returns 503 if MySQL stops responding. `/livez` returns 200 without querying MySQL. Both probes bypass the rate limiter.

**Public rates.** The API can start without reaching the providers. A new order needs a quote. A completed replay uses the stored response. When no provider can quote a pair, `POST /v1/orders` returns 503 with `rate_unavailable`. `GET /v1/rates/board` still returns 200 and marks that pair `unavailable`.

`RATE_PROVIDER_ORDER` defaults to `erapi`, `frankfurter`, `coinbase`. The chain skips unsupported pairs and collects other errors as it tries the next provider. Each provider has a circuit breaker that opens for 30 seconds after 3 consecutive failures. The cache wraps the breaker and serves existing quotes until `RATE_CACHE_TTL` expires (30 seconds by default), even during an outage.

**Tracing.** With an empty `OTEL_EXPORTER_OTLP_ENDPOINT`, `telemetry.Setup` installs a tracer without an exporter. Set the endpoint to export spans over OTLP/HTTP. Exports run in the background, so the API can start and keep serving if the collector is down. The API exits if `Setup` fails to construct the exporter.

### Go modules

| File | Role |
|---|---|
| `kit/go.mod` | Declares `github.com/thanh-tan-mit/hi-golang-template/kit`. |
| `service/go.mod` | Declares `github.com/thanh-tan-mit/hi-golang-template/service`. It requires `github.com/thanh-tan-mit/hi-golang-template/kit v0.0.0` and uses `replace github.com/thanh-tan-mit/hi-golang-template/kit => ../kit`. |
| `go.work` | Lists `./kit` and `./service` as workspace modules. |

All three files set `go 1.26.0` and `toolchain go1.27.4`.

In the template checkout:

- With the workspace on, `go env GOWORK` shows the path to `go.work`. The workspace selects the local `kit` module. From `service/`, `go list -m github.com/thanh-tan-mit/hi-golang-template/kit` shows the module without a version or replacement. `make test` and `make test-race` run from the repo root with the workspace on by default. CI's `go test` also uses the workspace.
- With `GOWORK=off`, the replacement in `service/go.mod` selects the same directory. From `service/`, `go list -m github.com/thanh-tan-mit/hi-golang-template/kit` then prints `github.com/thanh-tan-mit/hi-golang-template/kit v0.0.0 => ../kit`. `make vet`, `make lint`, `make vuln`, and `make build` use `GOWORK=off` in both modules, as does CI.
- Both modes use the same `kit/` tree. Change that tree to update the kit in this checkout.

A generated service has its own `go.mod`. The generator leaves out `go.work`. The generated Makefile sets `GOWORK=off` for `fmt`, `vet`, `test`, `test-race`, `test-integration`, `test-live`, `lint`, `vuln`, and `build`, so those targets ignore a parent workspace.

- Without `KIT_VERSION`, the generator keeps `v0.0.0` and writes a relative `replace` to `kit/` in the template checkout. The build needs that directory.
- With `KIT_VERSION` (for example, `v0.1.0`), it requires that version without a `replace` and runs `go mod tidy` to write the checksums to `go.sum`. If tidy fails, the generator removes the new directory and exits. To upgrade a generated service that uses a versioned kit, run `GOWORK=off go get github.com/thanh-tan-mit/hi-golang-template/kit@<version>`.

Add a library from the module that imports it. Run this in `service/` for a service dependency or in `kit/` for a kit dependency.

```bash
go get example.com/library@v1.2.3
```

`go get` updates that module's `go.mod` and `go.sum` as needed. To upgrade, use the new version or run `go get -u example.com/library` from the same directory. Go updates `service/go.mod` when you run `go get` from `service/` with the workspace on. With `GOWORK=off`, the command works from `service/go.mod` and uses its local kit replacement.

## Recipes

Run `go test` from the service module to check the import rules after making changes.

### Add an HTTP endpoint

Add a method to the order `Handler`. Register it on the `authed` group in `newHandler`, which requires `orders:read`. The demo JWT from `make token` has `orders:read` and `orders:write`. The unauthenticated routes in this router are the `/livez` and `/readyz` probes.

Create the file `internal/order/httpapi/ping.go` with:

```go
package httpapi

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/thanh-tan-mit/hi-golang-template/kit/httpjson"
)

// Ping handles GET /v1/ping.
func (h Handler) Ping(c *gin.Context) {
	httpjson.WriteJSON(c.Writer, http.StatusOK, map[string]string{"status": "ok"})
}
```

In `internal/bootstrap/http.go`, replace:

```go
	authed.GET("/orders/:id", orders.GetOrder)
```

with:

```go
	authed.GET("/orders/:id", orders.GetOrder)
	authed.GET("/ping", orders.Ping)
```

`GET /v1/ping` returns 200 with `{"status":"ok"}` when you send the demo token as `Authorization: Bearer <token>`. The handler makes no database queries. A request without credentials returns 401.

### Add a CLI command

Put a `main` package under `cmd/`. This command calls `config.Load` like `cmd/minttoken`, so it needs the same required settings as the API at runtime. You can build it without those settings.

Create the file `cmd/hello/main.go` with:

```go
// Command hello prints the configured service name. It does not open the database.
package main

import (
	"fmt"
	"log"
	"os"

	"github.com/thanh-tan-mit/hi-golang-template/service/internal/config"
)

func main() {
	settings, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}
	if _, err := fmt.Fprintln(os.Stdout, settings.ServiceName); err != nil {
		log.Fatal(err)
	}
}
```

Run `make env` first. In the template checkout, source `.env` from the repo root and run the package from `service/`.

```bash
set -a && source .env && set +a && (cd service && go run ./cmd/hello)
```

In a generated service, run both steps from the repo root.

```bash
set -a && source .env && set +a && go run ./cmd/hello
```

Or use `make cmd` from the repo root in either layout. It loads `.env` and gives exported settings precedence.

```bash
make cmd CMD=./cmd/hello
```

The command prints `SERVICE_NAME`, which defaults to `orders`.

### Add a periodic worker job

`RunWorker` starts two `lifecycle.Component` values, `outbox-relay` and `idempotency-cleanup`. Every minute (`cleanupInterval`), the cleanup loop removes expired idempotency rows. It also removes sent outbox rows and inbox receipts older than 24 hours. Each delete removes up to 500 rows.

Pass another component to `lifecycle.Run`. Its `Start` function must return when `ctx` is cancelled. Returning `ctx.Err()` follows the cleanup loop. `lifecycle.Run` treats `context.Canceled` as a clean stop.

In `internal/bootstrap/worker.go`, replace:

```go
	return lifecycle.Run(ctx, log, settings.ShutdownTimeout, relayComponent, cleaner)
```

with:

```go
	heartbeat := lifecycle.Component{Name: "heartbeat", Start: func(ctx context.Context) error {
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-ticker.C:
				log.InfoContext(ctx, "heartbeat")
			}
		}
	}}
	return lifecycle.Run(ctx, log, settings.ShutdownTimeout, relayComponent, cleaner, heartbeat)
```

Before opening MySQL, the worker calls `outbox.ValidateShutdown`. `SHUTDOWN_TIMEOUT` must exceed the budget for one publish, one mark, and one release. The timeout defaults to 25s and the budget to 20s.

### Publish and consume an outbox event

`CancelOrder` updates the order and writes `order.cancelled` through `OutboxWriter.Insert` on the same `*sql.Tx`. Add a type, write the new event on that transaction, and teach the consumer to handle it. If `apply` rejects a type, the relay reschedules the event or marks it dead when it reaches the attempt limit.

In `internal/order/constants/constants.go`, replace:

```go
	EventOrderCancelled = "order.cancelled"
```

with:

```go
	EventOrderCancelled = "order.cancelled"
	EventOrderNoted     = "order.noted"
```

Create the file `internal/order/note_event.go` with:

```go
package order

import (
	"context"
	"database/sql"
	"time"

	"github.com/thanh-tan-mit/hi-golang-template/kit/outbox"

	"github.com/thanh-tan-mit/hi-golang-template/service/internal/order/constants"
)

// PublishNoted writes an order.noted event on tx, the same transaction as the
// order change that caused it.
func PublishNoted(ctx context.Context, tx *sql.Tx, out OutboxWriter, id, orderID string, payload []byte, now time.Time) error {
	return out.Insert(ctx, tx, outbox.Event{
		ID:            id,
		AggregateType: constants.AggregateOrder,
		AggregateID:   orderID,
		Type:          constants.EventOrderNoted,
		Payload:       payload,
		CreatedAt:     now,
	})
}
```

In `internal/order/cancel_order.go`, replace:

```go
		if err := c.Outbox.Insert(ctx, tx, outbox.Event{
			ID:            c.id(),
			AggregateType: constants.AggregateOrder,
			AggregateID:   order.ID,
			Type:          constants.EventOrderCancelled,
			Payload:       payload,
			CreatedAt:     now,
		}); err != nil {
			return err
		}
```

with:

```go
		if err := c.Outbox.Insert(ctx, tx, outbox.Event{
			ID:            c.id(),
			AggregateType: constants.AggregateOrder,
			AggregateID:   order.ID,
			Type:          constants.EventOrderCancelled,
			Payload:       payload,
			CreatedAt:     now,
		}); err != nil {
			return err
		}
		if err := PublishNoted(ctx, tx, c.Outbox, c.id(), order.ID, payload, now); err != nil {
			return err
		}
```

`PublishNoted` uses the same transaction and JSON payload as the cancellation event. `encodeOrder` includes the `id` that `apply` reads. The second `c.id()` gives the new event its own ID for inbox deduplication.

After you update the consumer below, use the demo token to cancel an order with `POST /v1/orders/:id/cancel`, as `examples/callapi` does. `make demo` waits for `order.created` and `order.cancelled`, so it can stop the worker before `order.noted` is processed. With the worker running, use this query to find rows for the new event type.

```sql
SELECT event_type FROM order_projections WHERE event_type = 'order.noted'
```

In `internal/order/consumer/consumer.go`, replace:

```go
	if event.Type != constants.EventOrderCreated && event.Type != constants.EventOrderCancelled {
```

with:

```go
	if event.Type != constants.EventOrderCreated && event.Type != constants.EventOrderCancelled && event.Type != constants.EventOrderNoted {
```

`Handle` records the event ID in the inbox and writes the projection in one transaction. It skips a redelivery of that ID. The projection key is `(order_id, event_type)`, so `order.noted` gets its own row.

### Add a migration

`migrate.Apply` creates `schema_migrations` and applies the kit schemas as `001_outbox` and `002_idempotency`. It then runs files in `internal/migrate/sql` in filename order. It records each filename without `.sql` as the version and skips versions it already recorded.

The runner splits SQL at every semicolon and skips empty statements. Keep semicolons out of statement bodies. `001_orders.sql` is a single statement with no trailing delimiter.

Create the file `internal/migrate/sql/003_notes.sql` with:

```sql
CREATE TABLE IF NOT EXISTS notes (
    id CHAR(36) NOT NULL,
    body VARCHAR(255) NOT NULL,
    PRIMARY KEY (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin
```

Run `make migrate` or `go run ./cmd/migrate` with the service settings loaded. The existing `sql/*.sql` embed picks up the new file. The API and worker leave migrations to `cmd/migrate`.

### Add a feature package

Start with `domain` and `constants`, then add the use case and `ports.go`. Add the adapters and connect them in `bootstrap`. The note example accepts requests and discards the notes.

Create the file `internal/note/domain/note.go` with:

```go
// Package domain is the note rules. It does not know about HTTP or SQL.
package domain

import "errors"

// ErrEmpty means the id or the body is blank.
var ErrEmpty = errors.New("note is empty")

// Note is one piece of text.
type Note struct {
	ID   string
	Body string
}

// New rejects an empty id or body.
func New(id, body string) (Note, error) {
	if id == "" || body == "" {
		return Note{}, ErrEmpty
	}
	return Note{ID: id, Body: body}, nil
}
```

Create the file `internal/note/constants/constants.go` with:

```go
// Package constants holds note values that are not part of the state.
package constants

// Codes and the maximum JSON body for a note request.
const (
	CodeInvalidNote  = "invalid_note"
	CodeInvalidBody  = "invalid_body"
	CodeBodyTooLarge = "body_too_large"
	MaxRequestBytes  = 1 << 16
)
```

Create the file `internal/note/ports.go` with:

```go
package note

import "context"

// NoteWriter persists a note. An adapter implements it.
type NoteWriter interface {
	Save(ctx context.Context, id, body string) error
}
```

Create the file `internal/note/create_note.go` with:

```go
package note

import (
	"context"

	"github.com/thanh-tan-mit/hi-golang-template/kit/apperr"

	"github.com/thanh-tan-mit/hi-golang-template/service/internal/note/constants"
	"github.com/thanh-tan-mit/hi-golang-template/service/internal/note/domain"
)

// CreateNote stores one note through NoteWriter.
type CreateNote struct {
	Notes NoteWriter
}

// CreateResult is the stored note.
type CreateResult struct {
	ID   string
	Body string
}

// Execute checks the note and saves it.
func (c CreateNote) Execute(ctx context.Context, id, body string) (CreateResult, error) {
	created, err := domain.New(id, body)
	if err != nil {
		return CreateResult{}, apperr.NewError(apperr.KindInvalid, constants.CodeInvalidNote, "note is empty").WithCause(err)
	}
	if err := c.Notes.Save(ctx, created.ID, created.Body); err != nil {
		return CreateResult{}, err
	}
	return CreateResult{ID: created.ID, Body: created.Body}, nil
}
```

Create the file `internal/note/memstore/store.go` with:

```go
// Package memstore is an in-memory NoteWriter used to show the wiring.
package memstore

import "context"

// Store accepts every note and keeps nothing.
type Store struct{}

// Save implements the note port.
func (Store) Save(context.Context, string, string) error { return nil }
```

Create the file `internal/note/httpapi/handler.go` with:

```go
// Package httpapi is the Gin adapter for notes.
package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/thanh-tan-mit/hi-golang-template/kit/apperr"
	"github.com/thanh-tan-mit/hi-golang-template/kit/ginx"

	"github.com/thanh-tan-mit/hi-golang-template/service/internal/note"
	"github.com/thanh-tan-mit/hi-golang-template/service/internal/note/constants"
)

// Creator is the use case this adapter calls.
type Creator interface {
	Execute(ctx context.Context, id, body string) (note.CreateResult, error)
}

// Handler serves the note routes.
type Handler struct {
	Log    *slog.Logger
	Create Creator
}

type createNoteRequest struct {
	Body string `json:"body"`
}

// CreateNote handles POST /v1/notes/:id. The JSON body is {"body":"..."}.
func (h Handler) CreateNote(c *gin.Context) {
	body, err := io.ReadAll(io.LimitReader(c.Request.Body, constants.MaxRequestBytes+1))
	if err != nil {
		ginx.WriteError(c, h.Log, apperr.NewError(apperr.KindInvalid, constants.CodeInvalidBody, "request body is not valid").WithCause(err))
		return
	}
	if len(body) > constants.MaxRequestBytes {
		ginx.WriteError(c, h.Log, apperr.NewError(apperr.KindInvalid, constants.CodeBodyTooLarge, "request body is too large"))
		return
	}
	request, err := decodeCreate(body)
	if err != nil {
		ginx.WriteError(c, h.Log, err)
		return
	}
	result, err := h.Create.Execute(c.Request.Context(), c.Param("id"), request.Body)
	if err != nil {
		ginx.WriteError(c, h.Log, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"id": result.ID, "body": result.Body})
}

func decodeCreate(body []byte) (createNoteRequest, error) {
	if len(body) == 0 {
		return createNoteRequest{}, invalidBody()
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	var request createNoteRequest
	if err := decoder.Decode(&request); err != nil {
		return createNoteRequest{}, invalidBody()
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return createNoteRequest{}, invalidBody()
	}
	return request, nil
}

func invalidBody() error {
	return apperr.NewError(apperr.KindInvalid, constants.CodeInvalidBody, "request body is not valid")
}
```

`memstore.Store` implements `NoteWriter` through its `Save` method without importing the feature root. The HTTP adapter uses the feature's result type and constants. Like the order handler, it limits the request body and uses a JSON decoder that rejects unknown fields.

Register the handler in `newHandler`.

In `internal/bootstrap/http.go`, replace:

```go
	marketratehttp "github.com/thanh-tan-mit/hi-golang-template/service/internal/marketrate/httpapi"
	"github.com/thanh-tan-mit/hi-golang-template/service/internal/order"
```

with:

```go
	marketratehttp "github.com/thanh-tan-mit/hi-golang-template/service/internal/marketrate/httpapi"
	"github.com/thanh-tan-mit/hi-golang-template/service/internal/note"
	notehttp "github.com/thanh-tan-mit/hi-golang-template/service/internal/note/httpapi"
	"github.com/thanh-tan-mit/hi-golang-template/service/internal/note/memstore"
	"github.com/thanh-tan-mit/hi-golang-template/service/internal/order"
```

In `internal/bootstrap/http.go`, replace:

```go
	proxies, err := parseProxies(settings.TrustedProxyCIDRs)
```

with:

```go
	notes := notehttp.Handler{
		Log:    log,
		Create: note.CreateNote{Notes: memstore.Store{}},
	}
	authed.POST("/notes/:id", ginx.RequirePolicy(log, auth.RequireScopes(constants.ScopeOrdersWrite)), notes.CreateNote)

	proxies, err := parseProxies(settings.TrustedProxyCIDRs)
```

Send `{"body":"hello"}` to `POST /v1/notes/:id`. Like `POST /v1/orders`, the route needs `orders:read` from the group and `orders:write` from `ginx.RequirePolicy`. The demo token has both. A request without credentials returns 401.

`make test` catches forbidden imports such as `create_note.go` importing `memstore`, `domain` importing `net/http`, or the note feature importing `internal/order`.

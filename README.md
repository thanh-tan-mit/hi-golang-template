# hi-golang-template

[![ci](https://github.com/thanh-tan-mit/hi-golang-template/actions/workflows/ci.yml/badge.svg)](https://github.com/thanh-tan-mit/hi-golang-template/actions/workflows/ci.yml)
![Go](https://img.shields.io/badge/Go-1.26%2B-00ADD8?logo=go&logoColor=white)
[![License: MIT](https://img.shields.io/badge/License-MIT-green.svg)](LICENSE)

A Go backend template for problems that come up in production. Requests get retried, events go missing, pods shut down in the middle of work, caller identities get mixed up, and package boundaries get harder to maintain over time.

The repo has two modules.

- `kit/` is a shared library you install with `go get`. It has no ORM dependency. `kit/go.mod` requires Gin, which only `kit/ginx` imports within the kit.
- `service/` is a sample HTTP API and worker built with Gin, GORM, and MySQL. Copy it to start a new service.

## Table of contents

- [Problems this repo addresses](#problems-this-repo-addresses)
- [What you get](#what-you-get)
- [When to use this template](#when-to-use-this-template)
- [Comparison with other Go repos](#comparison-with-other-go-repos)
- [Quick start](#quick-start)
- [Development guide](service/docs/development.md)
- [Create a new service](#create-a-new-service)
- [Architecture](#architecture)
- [Authentication and security](#authentication-and-security)
- [Design patterns](#design-patterns)
- [Go principles](#go-principles)
- [Use the kit in an existing service](#use-the-kit-in-an-existing-service)
- [Operations](#operations)
- [Current limitations](#current-limitations)
- [References](#references)
- [Contributing and license](#contributing-and-license)

## Problems this repo addresses

### 1. Copies of the logger and HTTP client drift apart

Copying the `logger` and `http client` from `pkg/` into a new service is quick. Fixing a bug means remembering to patch every copy, and after a few months each one looks different. Shared code lives in the separately versioned `kit` module. Services upgrade with `go get`, and the generator leaves `kit` in the original repo.

### 2. A feature change touches too many directories

Top-level layers (`controllers/`, `services/`, `repositories/`) scatter a feature across the repo, and `service.go` keeps growing. Here, everything for `order` lives under `internal/order`, with separate packages for the `domain`, use cases, and adapters.

### 3. Package rules live only in the docs

A direct import of another feature's repository can slip through review. Once that happens, the boundaries start to erode. `service/architecture_test.go` checks imports in every `.go` file except `_test.go` files and fails on disallowed dependencies. New directories count as adapters by default, so a different directory name won't bypass the check.

### 4. A client retry creates a second order

When the network drops, a client may retry a request the backend already handled. The service stores the `Idempotency-Key` per caller in the same transaction as the business data. A retry gets the original response. Reusing the key with different content is rejected. `TestFiftyConcurrentDuplicatesRunOnce` sends 50 requests concurrently and checks that the mutation runs once.

### 5. An event goes missing after a database write

If the process dies after writing to the database and before publishing, the event is lost. Publishing first can send an event for data that later rolls back. The transactional outbox writes the event in the same transaction as the data. The relay publishes it later, and the consumer uses an inbox table to avoid applying a redelivered event twice (`TestRedeliveryAfterCrashAppliesOnce`).

### 6. A deploy stalls events or uses up attempts

If a pod gets `SIGTERM` mid-batch, unpublished events can stay claimed until the lease expires and lose an attempt. The relay stops starting publishes on shutdown and releases unpublished events without counting an attempt (`TestCancelMidBatchReleasesTheRest`, `TestRepeatedShutdownDoesNotDeadLetter`). The worker refuses to start if `SHUTDOWN_TIMEOUT` is too short.

### 7. Different auth methods can mix up callers

An API key named `alice` and a JWT with subject `alice` represent different identities. Comparing the `subject` alone can let one caller read the other's data. Every auth method returns a `Principal`, and `CallerID()` uses both issuer and subject (`TestAPIKeyDoesNotShareJWTOrder`).

### 8. A slow external API can take down the service

Outbound requests can hang without a timeout. Retrying writes can repeat a mutation, and SSRF can turn an outbound client into a way to reach the internal network. `kit/httpclient` sets a timeout, caps retries, and blocks internal addresses. It retries writes only with an `Idempotency-Key`. The sample service adds a circuit breaker, a cache, and fallback across multiple exchange rate providers.

### 9. Setting up a new service takes days

Run `scripts/new-service.sh` to get a repo with CI, linting, a Makefile, a Dockerfile, docker-compose, an `.env.example`, and a test for package boundaries.

### 10. Bad configuration only surfaces at runtime

The service reads configuration once at startup and validates it immediately. A missing secret or one shorter than 32 bytes stops the process from starting. The code has no default secrets, and logs automatically redact sensitive fields.

## What you get

- The sample handles failures beyond basic CRUD. Integration tests run against a real MySQL instance and cover idempotency, outbox, inbox, and graceful shutdown.
- Tests enforce package boundaries so new contributors don't have to memorize the rules.
- Dependencies are wired by hand in `internal/bootstrap`. You can follow the wiring from `main` without a DI framework.
- `kit` has no ORM dependency. Only `kit/ginx` imports Gin within the kit. The sample service also uses Gin. The rest uses `net/http` and `database/sql`.
- Files are short enough to review easily, and each package has one job.
- The examples call real public APIs (Coinbase, ER-API, Frankfurter) without requiring a signup.
- CI runs linting, race tests, govulncheck, and gitleaks.

## When to use this template

| Use it when | Consider something else when |
|---|---|
| The service writes important data such as orders, payments, or balances | It's a CLI or a small tool and a flat layout is enough |
| The service publishes events and can't afford to lose them | It's a short-lived CRUD service that doesn't need an outbox |
| Several people work on the code and need to keep the structure consistent | You want a framework that generates the full service from an API spec |
| You already use Gin, GORM, and MySQL | You need PostgreSQL now. The SQL is written for MySQL 8.4 |

## Comparison with other Go repos

Star counts are from December 5, 2026. These repos solve different problems, so pick the one that fits what you're building.

| Repo | Stars | Focus | Choose it when |
|---|---|---|---|
| [golang-standards/project-layout](https://github.com/golang-standards/project-layout) | ~56.8k | An unofficial catalog of Go directory conventions | You want a reference for directory names |
| [zeromicro/go-zero](https://github.com/zeromicro/go-zero) | ~33.5k | Web and RPC framework with `goctl` code generation and several mechanisms for handling load | You want a full framework |
| [go-kit/kit](https://github.com/go-kit/kit) | ~27.4k | Toolkit for building microservices | You need a clear separation between transports and endpoints |
| [go-kratos/kratos](https://github.com/go-kratos/kratos) | ~26.0k | API-first microservice framework using Protobuf | Your system is mostly gRPC |
| [bxcodec/go-clean-arch](https://github.com/bxcodec/go-clean-arch) | ~10.2k | Clean Architecture example | You want to learn Clean Architecture from a small example |
| [Melkeydev/go-blueprint](https://github.com/Melkeydev/go-blueprint) | ~9.0k | CLI that scaffolds a project with your choice of framework and database | You want a quick start with a stack you choose |
| [evrone/go-clean-template](https://github.com/evrone/go-clean-template) | ~7.7k | Clean Architecture template with several types of servers (REST, gRPC, AMQP, NATS) | You need multiple transports in one template |
| [ThreeDotsLabs/wild-workouts](https://github.com/ThreeDotsLabs/wild-workouts-go-ddd-example) | ~6.5k | DDD and CQRS example with a series of articles | You have complex business logic and want to learn DDD |
| [amitshekhariitbhu/go-backend-clean-architecture](https://github.com/amitshekhariitbhu/go-backend-clean-architecture) | ~6.2k | Clean Architecture with Gin, MongoDB, and JWT | Your stack uses MongoDB |
| [ardanlabs/service](https://github.com/ardanlabs/service) | ~4.1k | Kubernetes starter kit with an accompanying course | You want to learn service design on Kubernetes |

`hi-golang-template` focuses on safe data writes and event publishing, a shared identity model across auth methods, and package boundaries enforced by tests. This repo is new, has no community yet, and lacks the large-scale track record of the repos above.

## Quick start

You'll need Go 1.26 or later and MySQL 8.4. The Makefile defaults to Go 1.27.4, which CI also uses. Run `make` to list the targets.

```bash
git clone https://github.com/thanh-tan-mit/hi-golang-template.git
cd hi-golang-template
make demo
```

For the default setup, install `python3`, `curl`, and Docker with Compose. `make demo` creates `.env` if needed and starts MySQL through Compose. It applies migrations, starts the API and worker, and runs the example client with a fresh idempotency key. It stops the API and worker when it finishes. The example creates an order, retries the request, reads and cancels the order, fetches the rate board, and sends a signed webhook.

To run the processes yourself with Compose MySQL:

```bash
make env
make db-up
make migrate
make run
```

Run `make run-worker` in a second terminal. Run `make call` in a third to try the API. `make token` runs `cmd/minttoken` to print a demo JWT. See the [sample requests](service/examples/requests.http).

To use your own MySQL server, export a non-empty `MYSQL_DSN` before running the commands and skip `make db-up`. A DSN that's only in `.env` won't make `make demo` skip Docker. With an external server, the demo needs a TCP DSN and a local `mysql` client. You can set `MYSQL_CLIENT` to its path. In either setup, include `parseTime=true` in the DSN and keep `multiStatements` and `clientFoundRows` disabled.

`make env` writes random secrets to `.env` without printing them. `make rates` calls the public rate APIs without a database. See the [development guide](service/docs/development.md) for the service layout and recipes.

## Create a new service

```bash
KIT_VERSION=v0.1.0 scripts/new-service.sh ../my-service github.com/you/my-service
cd ../my-service
make fmt-check vet test-race lint vuln build
```

The script needs `bash` and `python3`. With `KIT_VERSION` set, `go.mod` requires that released version of `kit`, so the new service's CI and `docker build` can run independently.

Leave `KIT_VERSION` unset to work on `kit` and the service together. The script adds a `replace` in `go.mod` pointing to your local `kit/` directory. That setup only builds on a machine with that directory.

## Architecture

```text
go.work                      # CI tests use it; vet, lint, vuln, build do not
kit/                         # module .../hi-golang-template/kit
  apperr config logging lifecycle
  httpjson httpsec httpserver httpclient ginx telemetry
  auth/                      # jwtauth oidcauth apikey signature session
                             # password totp mtls grpcauth
  database idempotency outbox resilience
service/                     # module .../hi-golang-template/service
  cmd/                       # api worker migrate minttoken
  docs/
  examples/                  # callapi publicrates gormtx requests.http
  internal/
    bootstrap/               # the only place that wires dependencies
    config/                  # reads the service's environment variables
    migrate/
    order/                   # one feature
      domain/ constants/ httpapi/ mysqlstore/ consumer/
    marketrate/              # feature that calls external APIs
    webhook/
  architecture_test.go
scripts/new-service.sh
scripts/dev.sh
```

### Dependency direction

```mermaid
flowchart LR
  bootstrap --> adapter["adapter<br/>httpapi, mysqlstore, consumer"]
  bootstrap --> usecase["feature root<br/>use case + ports.go"]
  adapter --> usecase
  adapter --> domain
  usecase --> domain
  service["service/"] --> kit["kit/"]
```

- `domain` doesn't import adapters, `net/http`, `database/sql`, Gin, or GORM.
- A feature root imports only its own `domain` and `constants` from the internal tree. It can't import adapters, `config`, or `bootstrap`.
- Adapters can't import other adapters or other features.
- Features can't import each other. `kit` can't import `service`.

### Order creation flow

```mermaid
sequenceDiagram
  participant C as Client
  participant H as httpapi
  participant U as use case
  participant R as rate provider
  participant DB as MySQL
  participant W as worker
  C->>H: POST /v1/orders + Idempotency-Key
  H->>U: CreateCommand
  U->>DB: Look up key (return the original response if complete)
  U->>R: Fetch exchange rate
  U->>DB: Write key, order, and outbox in one transaction
  H-->>C: 201
  W->>DB: claim event
  W->>W: Publish, consumer writes to inbox
  W->>DB: Mark as sent
```

### Where code goes

| Code | Location |
|---|---|
| Business rules, state, and money (`decimal`) | `internal/<feature>/domain` |
| Use cases | `internal/<feature>/*.go` |
| Interfaces the feature needs | `internal/<feature>/ports.go` |
| HTTP, JSON requests and responses | `internal/<feature>/httpapi` |
| MySQL, GORM | `internal/<feature>/mysqlstore` |
| Event consumers | `internal/<feature>/consumer` |
| Constants | `internal/<feature>/constants` |
| Dependency wiring | `internal/bootstrap` |
| Environment variables | `internal/config` |
| Code shared across services | `kit/` |

To add a feature, create `internal/<feature>/`. Start with `domain`, then add the use cases and `ports.go`. Write the adapters and wire everything in `bootstrap`. `make test` will flag imports that go in the wrong direction.

## Authentication and security

| Method | Package | In the sample service |
|---|---|---|
| JWT (following RFC 8725) | `kit/auth/jwtauth` | Yes |
| OIDC (Google and other IdPs) | `kit/auth/oidcauth` | Yes. Setting `OIDC_ISSUER` also requires `OIDC_AUDIENCE` and `OIDC_GRANTS`. |
| API key | `kit/auth/apikey` | Yes |
| HMAC request signing with replay protection | `kit/auth/signature` | Yes, for webhooks |
| Session cookie | `kit/auth/session` | Package only |
| Basic auth + argon2id | `kit/auth/password` | Package only |
| TOTP (2FA) | `kit/auth/totp` | Package only |
| mTLS | `kit/auth/mtls` | Package only |
| gRPC interceptor | `kit/auth/grpcauth` | Package only |

The methods marked "Package only" have unit tests and aren't wired into the sample service.

### Other protections

- Security headers, request IDs, body size limits, and rate limiting.
- CORS and CSRF protection in `kit/httpsec` for apps that use cookies.
- Scope- and role-based authorization. The use case checks ownership and returns "not found" for an ID that belongs to another caller.
- OIDC ignores `scope` and `roles` in the IdP token. Permissions come from `OIDC_GRANTS`.
- SSRF protection for outbound requests.
- The container runs as a non-root user on a distroless image.

See [SECURITY.md](SECURITY.md) for details.

## Design patterns

| Pattern | Where | What it does |
|---|---|---|
| Ports and adapters | `ports.go` and the adapters | Lets you test use cases without HTTP or a database |
| Repository | `order/mysqlstore` | Keeps the SQL in one place |
| Strategy | Each exchange rate provider | Lets you add a provider without changing the use case |
| Decorator | `marketrate/decorate.go` | Wraps a source with a cache, circuit breaker, and logging |
| Chain of responsibility | `auth.NewChain`, exchange rate fallback | Tries each handler in turn until one can handle the request |
| Middleware | `httpsec.Chain` | Applies HTTP protections once for the whole router |
| Transactional outbox and inbox | `kit/outbox` | Keeps events from getting lost or being applied twice |
| Idempotency key | `kit/idempotency` | Makes retries safe |
| Circuit breaker | `kit/resilience` | Stops calls to a failing dependency |

## Go principles

These follow [Effective Go](https://go.dev/doc/effective_go) and [Go Proverbs](https://go-proverbs.github.io/).

| Principle | How it's used |
|---|---|
| The bigger the interface, the weaker the abstraction | Keep interfaces small and declare them where they're used |
| Make the zero value useful | `outbox.Store{}` and `idempotency.Store{}` are usable as they are |
| Errors are values | `kit/apperr` classifies errors and preserves the original cause |
| Clear is better than clever | Wire dependencies by hand without a DI framework |
| Pass `context` through the call chain | Timeouts and cancellation carry through from HTTP to SQL |
| Give every goroutine an owner | `kit/lifecycle` starts and stops components |

## Use the kit in an existing service

You can install the kit and use individual packages without copying the template.

```bash
go get github.com/thanh-tan-mit/hi-golang-template/kit@v0.1.0
```

1. Define a config struct with `env` tags and call `kit/config.Load` at startup.
2. Create a `*slog.Logger` with `logging.New`. Use `InfoContext` to include the `trace_id`.
3. Keep your router and wrap it in `httpsec.Chain`. Add `/livez` and `/readyz` to `RateLimitConfig.SkipPaths`.
4. Set up auth with `auth.NewChain` followed by `ginx.RequireAuth`. Compare ownership with `principal.CallerID()`. `Subject` alone is insufficient.
5. Open the database with `database.Open`.
6. To write to the outbox in a GORM transaction, use the pattern in `service/examples/gormtx`.

   ```go
   err := gormDB.Transaction(func(tx *gorm.DB) error {
       if err := tx.Exec(`INSERT INTO notes (id, body) VALUES (?, ?)`, id, body).Error; err != nil {
           return err
       }
       dbtx, err := database.AsDBTX(tx.Statement.ConnPool)
       if err != nil {
           return err
       }
       return outbox.Store{}.Insert(ctx, dbtx, outbox.Event{
           ID: id, AggregateType: "note", AggregateID: id,
           Type: "note.created", Payload: []byte(`{"ok":true}`),
       })
   })
   ```

   `idempotency.Store.Execute` opens its own transaction. Leave it outside any outer GORM transaction. In the callback, open GORM on the supplied `*sql.Tx`.

   ```go
   gormTx, err := gorm.Open(mysql.New(mysql.Config{
       Conn: tx, SkipInitializeWithVersion: true,
   }), &gorm.Config{})
   ```

7. Call `telemetry.Setup` at startup, then use `telemetry.InstrumentHandler` and `telemetry.InstrumentClient` for tracing.
8. Create the worker with `outbox.NewRelay` and add a cleanup loop that calls `idempotency.Store.DeleteExpired`, `outbox.Store.DeleteSent`, and `outbox.Inbox.DeleteOlder`.

The table definitions are in `kit/idempotency/schema.sql` and `kit/outbox/schema.sql`.

## Operations

`SHUTDOWN_TIMEOUT` defaults to 25s. The worker requires enough time for one publish and two writes. The default budget for those operations is 20s, and the timeout must exceed it.

The outbox relay claims events with `SELECT ... FOR UPDATE SKIP LOCKED`, ordered by the MySQL-assigned `seq`. Each claim has a token and a lease based on the database clock. Delivery is at least once. Events stay in order within each aggregate. A newer event waits until the older event for the same aggregate has been sent.

Events are marked `dead` when their attempts reach `MaxAttempts`. A `dead` event still blocks later events for the same aggregate to preserve their order. Alert on that status and use `Redrive` to put the event back on the queue.

The worker deletes expired keys, sent outbox entries, and inbox entries older than 24 hours. Each of the three deletes can remove up to 500 rows per cleanup pass.

Rate limits apply per process. `RATE_LIMIT_RPS` defaults to 20 and `RATE_LIMIT_BURST` defaults to 40. Set `TRUSTED_PROXY_CIDRS` if you're behind a load balancer. Otherwise, all clients share one bucket.

Run migrations separately with `cmd/migrate`. The API and worker don't run them automatically.

### Checks

```bash
make fmt-check vet test-race lint vuln build
docker compose exec mysql mysql -uroot -e 'CREATE DATABASE IF NOT EXISTS app_test'
MYSQL_TEST_DSN='root:@tcp(127.0.0.1:3306)/app_test?parseTime=true&charset=utf8mb4&loc=UTC' make test-integration
make test-live   # calls real public APIs
```

## Current limitations

- `kit/idempotency` and `kit/outbox` are experimental. Their APIs and schemas may change before v1.
- The SQL is written for MySQL 8.4. Other databases aren't supported yet.
- There are no load tests or production metrics yet.
- Rate limits aren't shared across instances.
- Outbox delivery isn't exactly once. Consumers need an inbox or their own deduplication.
- A validly formatted currency code that none of the providers supports returns 503.
- `docker-compose.yml` allows root access without a password. Use it only on a development machine.

## References

- [Organizing a Go module](https://go.dev/doc/modules/layout)
- [Package names](https://go.dev/blog/package-names)
- [Go Code Review Comments](https://go.dev/wiki/CodeReviewComments)
- [Google Go Style Guide](https://google.github.io/styleguide/go/)
- [Security best practices for Go](https://go.dev/doc/security/best-practices)
- [OWASP Cheat Sheet Series](https://cheatsheetseries.owasp.org/)
- [RFC 8725: JWT Best Current Practices](https://www.rfc-editor.org/rfc/rfc8725)

## Contributing and license

Open an issue or pull request with feedback. Report security issues privately by following [SECURITY.md](SECURITY.md).

Released under the [MIT License](LICENSE).

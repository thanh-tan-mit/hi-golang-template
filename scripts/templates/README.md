# github.com/thanh-tan-mit/hi-golang-template/service

`scripts/new-service.sh` generated this service. Its module path is `github.com/thanh-tan-mit/hi-golang-template/service`.

The generator leaves the kit in the original repo. You can use it from a local checkout or from a tagged version.

- With a local checkout, `go.mod` has a `replace` pointing to `kit/` in the original repo. `make fmt-check vet test-race lint vuln build` works on a machine with that checkout. CI and `docker build` fail because the `replace` points outside the build directory.
- For a tagged version, regenerate with `KIT_VERSION=v0.1.0`. `go.mod` requires that version and has no `replace`. `go.sum` gets the checksums after `go mod tidy`. The Dockerfile and `.github/workflows/ci.yml` download the kit as a module. Use this setup for `docker build -t orders .`.

## Quick start

Use Go 1.27.4 (the Makefile defaults to `GOTOOLCHAIN=go1.27.4`) and MySQL 8.4. Run `make` to list the targets.

```bash
make demo
```

For the default setup, install `python3`, `curl`, and Docker with Compose. `make demo` creates `.env` if needed and starts MySQL through Compose. It applies migrations, starts the API and worker, and runs the example client. It stops the API and worker when it finishes. `make env` writes random secrets to `.env` without printing them. `make rates` calls the public rate APIs without a database.

To run the processes yourself with Compose MySQL:

```bash
make env
make db-up
make migrate
make run
```

Run `make run-worker` in a second terminal. Run `make call` in a third to try the API.

Compose binds MySQL to `127.0.0.1:3306`. To use your own server, export a non-empty `MYSQL_DSN` before running the commands and skip `make db-up`. A DSN that's only in `.env` won't make `make demo` skip Docker. With an external server, the demo needs a TCP DSN and a local `mysql` client. You can set `MYSQL_CLIENT` to its path. In either setup, include `parseTime=true` in the DSN and keep `multiStatements` and `clientFoundRows` disabled.

`SHUTDOWN_TIMEOUT` defaults to 25s. The worker requires a timeout longer than the budget for one outbox publish and two writes (mark and release). The budget defaults to 20s.

See the [development guide](docs/development.md) for the service layout and recipes.

## Checks

```bash
make fmt-check vet test-race lint vuln build
docker compose exec mysql mysql -uroot -e 'CREATE DATABASE IF NOT EXISTS app_test'
MYSQL_TEST_DSN='root:@tcp(127.0.0.1:3306)/app_test?parseTime=true&charset=utf8mb4&loc=UTC' make test-integration
```

`make fmt` writes changes to files. CI runs `make fmt-check`.

The pinned versions are `govulncheck` `v1.10.0` and `golangci-lint` v2.15.0.

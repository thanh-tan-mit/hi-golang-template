# github.com/thanh-tan-mit/hi-golang-template/service

`scripts/new-service.sh` generated this service. Its module path is `github.com/thanh-tan-mit/hi-golang-template/service`.

The generator leaves the kit in the original repo. You can use it from a local checkout or from a tagged version.

- With a local checkout, `go.mod` has a `replace` pointing to `kit/` in the original repo. `make fmt-check vet test-race lint vuln build` works on a machine with that checkout. CI and `docker build` fail because the `replace` points outside the build directory.
- For a tagged version, regenerate with `KIT_VERSION=v0.1.0`. `go.mod` requires that version and has no `replace`. `go.sum` gets the checksums after `go mod tidy`. The Dockerfile and `.github/workflows/ci.yml` download the kit as a module. Use this setup for `docker build -t orders .`.

## Quick start

You'll need Go 1.27.4 (`GOTOOLCHAIN=go1.27.4`) and MySQL 8.4.

```bash
docker compose up -d mysql
cp .env.example .env
# Set JWT_HMAC_SECRET, API_KEY_SECRET, and WEBHOOK_SECRET (at least 32 bytes each),
# plus API_KEY_ID, API_KEY_OWNER, and WEBHOOK_KEY_ID. There are no default secrets in the code.

set -a && source .env && set +a
go run ./cmd/migrate
go run ./cmd/api
```

In a second terminal, load the same env file and start the worker.

```bash
set -a && source .env && set +a
go run ./cmd/worker
```

In a third terminal, load the same env file and run the example client.

```bash
set -a && source .env && set +a
TOKEN=$(go run ./cmd/minttoken)
API_URL=http://127.0.0.1:8080 TOKEN="$TOKEN" \
  API_KEY="$API_KEY_ID.$API_KEY_SECRET" \
  go run ./examples/callapi
```

`SHUTDOWN_TIMEOUT` defaults to 25s. The worker refuses to start unless the timeout exceeds the time budget for one outbox publish and two writes (mark and release). That budget is 20s by default.

`docker compose` binds MySQL to `127.0.0.1:3306`. If you don't have Docker, point `MYSQL_DSN` at an existing MySQL 8.4 server. Keep `parseTime=true` and leave `multiStatements` and `clientFoundRows` disabled.

## Checks

```bash
make fmt-check vet test-race lint vuln build
docker compose exec mysql mysql -uroot -e 'CREATE DATABASE IF NOT EXISTS app_test'
MYSQL_TEST_DSN='root:@tcp(127.0.0.1:3306)/app_test?parseTime=true&charset=utf8mb4&loc=UTC' make test-integration
```

`make fmt` writes changes to files. CI runs `make fmt-check`.

The pinned versions are `govulncheck` `v1.10.0` and `golangci-lint` v2.15.0.

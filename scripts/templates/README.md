# github.com/thanh-tan-mit/hi-golang-template/service

Service tạo bởi `scripts/new-service.sh`. Module là `github.com/thanh-tan-mit/hi-golang-template/service`.

Kit chưa được copy vào repo này. Hai cách gắn kit:

- **Checkout local.** `go.mod` có `replace` tới thư mục `kit/` của repo gốc. `make fmt vet test-race lint vuln build` chạy được trên máy có checkout đó. CI và `docker build` của repo này không chạy được, vì replace trỏ ra ngoài thư mục build.
- **Đã tag.** Tạo lại bằng `KIT_VERSION=v0.1.0`. `go.mod` require version đó, `go.sum` có checksum sau `go mod tidy`, và không có `replace`. Dockerfile và `.github/workflows/ci.yml` tải kit như một module. Lệnh `docker build -t orders .` dùng cách này.

## Quick start

Cần Go 1.27.4 (`GOTOOLCHAIN=go1.27.4`) và MySQL 8.4.

```bash
docker compose up -d mysql
cp .env.example .env
# điền JWT_HMAC_SECRET, API_KEY_SECRET, WEBHOOK_SECRET (mỗi cái ít nhất 32 byte)
# và API_KEY_ID, API_KEY_OWNER. Không có secret mặc định trong code.

set -a && source .env && set +a
go run ./cmd/migrate
go run ./cmd/api
# terminal khác, cùng env:
go run ./cmd/worker
TOKEN=$(go run ./cmd/minttoken)
API_URL=http://127.0.0.1:8080 TOKEN="$TOKEN" \
  API_KEY="$API_KEY_ID.$API_KEY_SECRET" \
  go run ./examples/callapi
```

`SHUTDOWN_TIMEOUT` mặc định 25s. Worker từ chối start khi giá trị đó không dài hơn một lần publish outbox cộng hai lần ghi (mark và release), mặc định 20s.

`docker compose` bind MySQL vào `127.0.0.1:3306`. Không có Docker thì trỏ `MYSQL_DSN` tới MySQL 8.4 sẵn có, vẫn `parseTime=true`, không `multiStatements`, không `clientFoundRows`.

## Kiểm tra

```bash
make fmt-check vet test-race lint vuln build
MYSQL_TEST_DSN='root:@tcp(127.0.0.1:3306)/app_test?parseTime=true&charset=utf8mb4&loc=UTC' make test-integration
```

`make fmt` ghi lại file. CI chạy `make fmt-check`.

`govulncheck` pin `v1.10.0`. Lint là `golangci-lint` v2.15.0.

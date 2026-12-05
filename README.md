# hi-golang-template

[![ci](https://github.com/thanh-tan-mit/hi-golang-template/actions/workflows/ci.yml/badge.svg)](https://github.com/thanh-tan-mit/hi-golang-template/actions/workflows/ci.yml)
![Go](https://img.shields.io/badge/Go-1.26%2B-00ADD8?logo=go&logoColor=white)
[![License: MIT](https://img.shields.io/badge/License-MIT-green.svg)](LICENSE)

Template cho backend service bằng Go, tập trung vào những chỗ hay hỏng khi chạy thật: request bị gửi lại, event bị mất, tắt pod giữa chừng, lẫn danh tính người gọi, và cấu trúc code rối dần theo thời gian.

*A Go backend template focused on the failure modes that show up in production: duplicate requests, lost events, unsafe shutdown, mixed-up caller identity and eroding package boundaries.*

Repo gồm hai module:

- `kit/` là thư viện dùng chung, cài bằng `go get`, không phụ thuộc Gin hay GORM.
- `service/` là service mẫu (HTTP API và worker) dùng Gin, GORM và MySQL, để copy ra thành service mới.

## Mục lục

- [Vấn đề repo này giải quyết](#vấn-đề-repo-này-giải-quyết)
- [Lợi thế](#lợi-thế)
- [Khi nào nên dùng, khi nào không](#khi-nào-nên-dùng-khi-nào-không)
- [So sánh với các repo cùng chủ đề](#so-sánh-với-các-repo-cùng-chủ-đề)
- [Quick start](#quick-start)
- [Tạo service mới](#tạo-service-mới)
- [Kiến trúc](#kiến-trúc)
- [Xác thực và bảo mật](#xác-thực-và-bảo-mật)
- [Design pattern được dùng](#design-pattern-được-dùng)
- [Nguyên lý Go được áp dụng](#nguyên-lý-go-được-áp-dụng)
- [Dùng kit trong service đang có](#dùng-kit-trong-service-đang-có)
- [Vận hành](#vận-hành)
- [Giới hạn hiện tại](#giới-hạn-hiện-tại)

## Vấn đề repo này giải quyết

### 1. Mỗi service copy một bản `logger`, `http client`, rồi lệch nhau

Copy thư mục `pkg/` sang service mới rất nhanh, nhưng sửa một lỗi thì phải nhớ sửa ở mọi bản copy, và sau vài tháng không còn bản nào giống bản nào.

**Cách xử lý:** phần dùng chung nằm trong module `kit` có version riêng. Service nâng cấp bằng `go get`, script tạo service không copy `kit`.

### 2. Sửa một tính năng phải mở rất nhiều thư mục

Chia tầng toàn cục (`controllers/`, `services/`, `repositories/`) làm một tính năng bị rải khắp repo, còn file `service.go` thì phình dần.

**Cách xử lý:** chia theo tính năng. Mọi thứ của `order` nằm dưới `internal/order`, bên trong tách `domain`, use case và adapter.

### 3. Quy tắc kiến trúc chỉ nằm trong tài liệu

Ai đó import thẳng repository của tính năng khác, review sót, và ranh giới mất dần.

**Cách xử lý:** `service/architecture_test.go` đọc import của mọi file và làm test fail khi sai chiều. Thư mục mới mặc định bị coi là adapter, nên không thể lách bằng cách đặt tên khác.

### 4. Client gửi lại request và tạo hai đơn hàng

Mạng chập chờn, client retry, backend không biết đó là cùng một yêu cầu.

**Cách xử lý:** `Idempotency-Key` được lưu cùng transaction với dữ liệu nghiệp vụ, theo từng người gọi. Gửi lại thì nhận response cũ, cùng key nhưng khác nội dung thì bị từ chối. Test `TestFiftyConcurrentDuplicatesRunOnce` gửi 50 request đồng thời và mutation chỉ chạy một lần.

### 5. Ghi database xong thì mất event

Ghi DB rồi mới publish message: process chết ở giữa là event biến mất. Publish trước thì ngược lại, event đi mà dữ liệu bị rollback.

**Cách xử lý:** transactional outbox. Event được ghi cùng transaction, relay publish sau. Consumer dùng bảng inbox để khi nhận lại thì không áp dụng hai lần (`TestRedeliveryAfterCrashAppliesOnce`).

### 6. Deploy làm event bị treo hoặc bị tính là thất bại

Pod nhận `SIGTERM` khi đang xử lý một batch, các event chưa gửi bị giữ lại đến hết lease và mất một lượt thử.

**Cách xử lý:** relay không bắt đầu publish thêm sau khi nhận tín hiệu tắt, trả lại event chưa gửi mà không tính lượt thử (`TestCancelMidBatchReleasesTheRest`, `TestRepeatedShutdownDoesNotDeadLetter`). Worker không khởi động nếu `SHUTDOWN_TIMEOUT` quá ngắn.

### 7. Nhiều kiểu đăng nhập, lẫn người này với người khác

API key tên `alice` và JWT subject `alice` là hai danh tính khác nhau. Nếu chỉ so `subject`, người này đọc được dữ liệu người kia.

**Cách xử lý:** mọi phương thức xác thực trả về cùng một `Principal`, và `CallerID()` được tính từ cặp issuer và subject (`TestAPIKeyDoesNotShareJWTOrder`).

### 8. API bên ngoài chậm kéo sập cả service

Gọi API ngoài không timeout, retry cả request ghi, hoặc bị lợi dụng để gọi vào mạng nội bộ (SSRF).

**Cách xử lý:** `kit/httpclient` có timeout, retry có giới hạn (request ghi chỉ retry khi có `Idempotency-Key`) và chặn địa chỉ nội bộ. Service mẫu thêm circuit breaker, cache và fallback qua nhiều nhà cung cấp tỷ giá.

### 9. Dựng service mới mất nhiều ngày

**Cách xử lý:** một lệnh `scripts/new-service.sh` cho ra repo có sẵn CI, lint, Makefile, Dockerfile, docker-compose, `.env.example` và test ranh giới.

### 10. Cấu hình sai chỉ lộ ra khi đã chạy

**Cách xử lý:** cấu hình được đọc một lần lúc start và kiểm tra ngay. Thiếu secret hoặc secret dưới 32 byte thì process không khởi động. Không có secret mặc định trong code. Log tự che các trường nhạy cảm.

## Lợi thế

- **Có xử lý lỗi thực tế, không chỉ CRUD.** Idempotency, outbox, inbox, shutdown an toàn đều có integration test chạy trên MySQL thật.
- **Ranh giới được máy kiểm.** Người mới vào dự án không cần thuộc lòng quy tắc.
- **Ít "phép thuật".** Dependency được nối bằng tay trong `internal/bootstrap`, không có DI framework, đọc từ `main` là lần ra được.
- **Không khoá framework.** `kit` không phụ thuộc ORM. Gin chỉ xuất hiện ở `kit/ginx` và service mẫu, phần còn lại làm việc với `net/http` và `database/sql`.
- **File ngắn, dễ review.** Mỗi package một việc.
- **Ví dụ gọi API public thật** (Coinbase, ER-API, Frankfurter), chạy được ngay không cần đăng ký.
- **Lint, race test, govulncheck và gitleaks** có sẵn trong CI.

## Khi nào nên dùng, khi nào không

| Nên dùng khi | Nên chọn thứ khác khi |
|---|---|
| Service có ghi dữ liệu quan trọng: đơn hàng, thanh toán, số dư | Chỉ là CLI hoặc một tool nhỏ, layout phẳng là đủ |
| Có publish event và không được phép mất | Service CRUD ngắn hạn, không cần outbox |
| Nhiều người cùng sửa, cần giữ cấu trúc | Bạn muốn framework sinh code đầy đủ từ file mô tả API |
| Đang chạy Gin, GORM, MySQL | Bạn cần PostgreSQL ngay: phần SQL hiện viết cho MySQL 8.4 |

## So sánh với các repo cùng chủ đề

Số star lấy ngày 05/12/2026. Mỗi repo giải một bài toán khác nhau, bảng này giúp bạn chọn đúng.

| Repo | Star | Họ tập trung vào | Nên chọn khi |
|---|---|---|---|
| [golang-standards/project-layout](https://github.com/golang-standards/project-layout) | ~56.8k | Danh mục cách đặt thư mục (không phải chuẩn chính thức của Go) | Muốn tham khảo tên thư mục |
| [zeromicro/go-zero](https://github.com/zeromicro/go-zero) | ~33.5k | Framework web và RPC, có `goctl` sinh code, nhiều cơ chế chịu tải | Muốn một framework trọn gói |
| [go-kit/kit](https://github.com/go-kit/kit) | ~27.4k | Bộ toolkit viết microservice | Cần tách transport và endpoint rất rõ |
| [go-kratos/kratos](https://github.com/go-kratos/kratos) | ~26.0k | Framework microservice theo hướng API-first với Protobuf | Hệ thống chủ yếu là gRPC |
| [bxcodec/go-clean-arch](https://github.com/bxcodec/go-clean-arch) | ~10.2k | Ví dụ Clean Architecture | Muốn học Clean Architecture qua một ví dụ gọn |
| [Melkeydev/go-blueprint](https://github.com/Melkeydev/go-blueprint) | ~9.0k | CLI dựng khung dự án, chọn framework và database | Muốn bắt đầu thật nhanh với stack tự chọn |
| [evrone/go-clean-template](https://github.com/evrone/go-clean-template) | ~7.7k | Template Clean Architecture, nhiều loại server (REST, gRPC, AMQP, NATS) | Cần nhiều transport trong một template |
| [ThreeDotsLabs/wild-workouts](https://github.com/ThreeDotsLabs/wild-workouts-go-ddd-example) | ~6.5k | Ví dụ DDD và CQRS kèm loạt bài viết | Nghiệp vụ phức tạp, muốn học DDD |
| [amitshekhariitbhu/go-backend-clean-architecture](https://github.com/amitshekhariitbhu/go-backend-clean-architecture) | ~6.2k | Clean Architecture với Gin, MongoDB, JWT | Stack dùng MongoDB |
| [ardanlabs/service](https://github.com/ardanlabs/service) | ~4.1k | Starter kit chạy trên Kubernetes, đi kèm khoá học | Muốn học thiết kế service trên Kubernetes |

**`hi-golang-template` đặt trọng tâm khác:** độ an toàn khi ghi dữ liệu và publish event, nhiều kiểu xác thực dùng chung một mô hình danh tính, và ranh giới package được ép bằng test. Đổi lại, đây là repo mới, chưa có cộng đồng và chưa được kiểm chứng ở quy mô lớn như các repo trên.

## Quick start

Cần Go 1.26 trở lên (CI dùng 1.27.4) và MySQL 8.4.

```bash
git clone https://github.com/thanh-tan-mit/hi-golang-template.git
cd hi-golang-template

docker compose up -d mysql
cp .env.example .env
# Điền JWT_HMAC_SECRET, API_KEY_SECRET, WEBHOOK_SECRET (mỗi cái ít nhất 32 byte,
# ví dụ `openssl rand -hex 32`), cùng API_KEY_ID, API_KEY_OWNER, WEBHOOK_KEY_ID.

set -a && source .env && set +a
go run ./service/cmd/migrate
go run ./service/cmd/api
```

Mở terminal khác, nạp cùng file env:

```bash
set -a && source .env && set +a
go run ./service/cmd/worker
```

Terminal thứ ba, gọi thử toàn bộ luồng (tạo đơn, gửi lại, đọc, huỷ, bảng tỷ giá, webhook có chữ ký):

```bash
set -a && source .env && set +a
TOKEN=$(go run ./service/cmd/minttoken)
API_URL=http://127.0.0.1:8080 TOKEN="$TOKEN" \
  API_KEY="$API_KEY_ID.$API_KEY_SECRET" \
  go run ./service/examples/callapi
```

Chỉ muốn xem cách gọi API public, không cần database:

```bash
go run ./service/examples/publicrates
```

Không có Docker thì trỏ `MYSQL_DSN` tới một MySQL 8.4 sẵn có. DSN phải có `parseTime=true`, không được bật `multiStatements` hay `clientFoundRows`. Request mẫu nằm trong [service/examples/requests.http](service/examples/requests.http). `cmd/minttoken` chỉ in JWT demo, API không có endpoint phát token.

## Tạo service mới

```bash
KIT_VERSION=v0.1.0 scripts/new-service.sh ../my-service github.com/you/my-service
cd ../my-service
make fmt-check vet test-race lint vuln build
```

Script cần `bash` và `python3`. Có `KIT_VERSION` thì `go.mod` require bản `kit` đã phát hành, nên CI và `docker build` của service mới chạy độc lập.

Bỏ `KIT_VERSION` khi bạn muốn sửa `kit` và service cùng lúc: `go.mod` sẽ có `replace` trỏ tới thư mục `kit/` trên máy bạn. Chế độ này chỉ build được trên máy có thư mục đó.

## Kiến trúc

```text
go.work                      # dev local, CI đặt GOWORK=off
kit/                         # module .../hi-golang-template/kit
  apperr config logging lifecycle
  httpjson httpsec httpserver httpclient ginx telemetry
  auth/                      # jwtauth oidcauth apikey signature session
                             # password totp mtls grpcauth
  database idempotency outbox resilience
service/                     # module .../hi-golang-template/service
  cmd/                       # api worker migrate minttoken
  examples/                  # callapi publicrates gormtx requests.http
  internal/
    bootstrap/               # nơi duy nhất nối các phần
    config/                  # nơi đọc biến môi trường của service
    migrate/
    order/                   # một tính năng
      domain/ constants/ httpapi/ mysqlstore/ consumer/
    marketrate/              # tính năng gọi API ngoài
    webhook/
  architecture_test.go
scripts/new-service.sh
```

### Chiều phụ thuộc

```mermaid
flowchart LR
  bootstrap --> adapter["adapter<br/>httpapi, mysqlstore, consumer"]
  bootstrap --> usecase["feature root<br/>use case + ports.go"]
  adapter --> usecase
  adapter --> domain
  usecase --> domain
  service["service/"] --> kit["kit/"]
```

- `domain` không import adapter, `net/http`, `database/sql`, Gin hay GORM.
- Feature root chỉ import `domain` và `constants` của chính nó, không import adapter, `config` hay `bootstrap`.
- Adapter không import adapter khác và không import tính năng khác.
- Tính năng không import lẫn nhau. `kit` không import `service`.

### Luồng tạo đơn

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
  U->>DB: Lookup key (đã xong thì trả response cũ)
  U->>R: lấy tỷ giá
  U->>DB: một transaction: key, order, outbox
  H-->>C: 201
  W->>DB: claim event
  W->>W: publish, consumer ghi inbox
  W->>DB: đánh dấu sent
```

### Code để ở đâu

| Việc | Chỗ |
|---|---|
| Rule nghiệp vụ, trạng thái, tiền (`decimal`) | `internal/<feature>/domain` |
| Use case | `internal/<feature>/*.go` |
| Interface mà tính năng cần | `internal/<feature>/ports.go` |
| HTTP, JSON request và response | `internal/<feature>/httpapi` |
| MySQL, GORM | `internal/<feature>/mysqlstore` |
| Nhận event | `internal/<feature>/consumer` |
| Hằng số | `internal/<feature>/constants` |
| Nối dependency | `internal/bootstrap` |
| Biến môi trường | `internal/config` |
| Dùng lại giữa nhiều service | `kit/` |

Thêm một tính năng: tạo `internal/<tên>/`, viết `domain` trước, rồi use case và `ports.go`, sau đó adapter, cuối cùng nối trong `bootstrap`. `make test` sẽ báo ngay nếu import sai chiều.

## Xác thực và bảo mật

| Phương thức | Package | Trong service mẫu |
|---|---|---|
| JWT (theo hướng dẫn RFC 8725) | `kit/auth/jwtauth` | Có |
| OIDC (Google và các IdP khác) | `kit/auth/oidcauth` | Có, bật khi đặt `OIDC_ISSUER` |
| API key | `kit/auth/apikey` | Có |
| HMAC request signature, chống replay | `kit/auth/signature` | Có, cho webhook |
| Session cookie | `kit/auth/session` | Chỉ có package |
| Basic auth + argon2id | `kit/auth/password` | Chỉ có package |
| TOTP (2FA) | `kit/auth/totp` | Chỉ có package |
| mTLS | `kit/auth/mtls` | Chỉ có package |
| gRPC interceptor | `kit/auth/grpcauth` | Chỉ có package |

Các package "chỉ có package" đã có unit test nhưng chưa được nối vào service mẫu.

Bảo vệ khác:

- Security header, request id, giới hạn kích thước body, rate limit.
- CORS và chống CSRF có trong `kit/httpsec` cho ứng dụng dùng cookie.
- Phân quyền theo scope và role. Chủ sở hữu được kiểm trong use case, id của người khác trả về "not found".
- OIDC không tin `scope` hay `roles` trong token của IdP, quyền được cấp qua `OIDC_GRANTS`.
- Chống SSRF khi gọi ra ngoài.
- Container chạy user không phải root trên image distroless.

Chi tiết ở [SECURITY.md](SECURITY.md).

## Design pattern được dùng

| Pattern | Ở đâu | Để làm gì |
|---|---|---|
| Ports and adapters | `ports.go` và các adapter | Use case test được mà không cần HTTP hay database |
| Repository | `order/mysqlstore` | Gom SQL vào một chỗ |
| Strategy | mỗi nhà cung cấp tỷ giá | Thêm nhà cung cấp không sửa use case |
| Decorator | `marketrate/decorate.go` | Thêm cache, circuit breaker, log quanh một nguồn |
| Chain of responsibility | `auth.NewChain`, fallback tỷ giá | Thử lần lượt đến khi có nơi xử lý được |
| Middleware | `httpsec.Chain` | Bảo vệ HTTP một lần cho cả router |
| Transactional outbox và inbox | `kit/outbox` | Không mất event, không áp dụng hai lần |
| Idempotency key | `kit/idempotency` | Retry an toàn |
| Circuit breaker | `kit/resilience` | Ngừng gọi dependency đang lỗi |

## Nguyên lý Go được áp dụng

Theo [Effective Go](https://go.dev/doc/effective_go) và [Go Proverbs](https://go-proverbs.github.io/).

| Nguyên lý | Cách áp dụng |
|---|---|
| The bigger the interface, the weaker the abstraction | Interface nhỏ, khai báo ở nơi dùng |
| Make the zero value useful | `outbox.Store{}`, `idempotency.Store{}` dùng được ngay |
| Errors are values | `kit/apperr` phân loại lỗi và giữ nguyên nhân gốc |
| Clear is better than clever | Nối dependency bằng tay, không DI framework |
| Truyền `context` xuyên suốt | Timeout và huỷ được tôn trọng từ HTTP tới SQL |
| Goroutine nào cũng có người quản lý | `kit/lifecycle` start và stop các thành phần |

## Dùng kit trong service đang có

Không cần copy cả template. Lấy từng package:

```bash
go get github.com/thanh-tan-mit/hi-golang-template/kit@v0.1.0
```

1. **Config:** một struct với tag `env`, gọi `kit/config.Load` lúc start.
2. **Log:** `logging.New` trả `*slog.Logger`, dùng `InfoContext` để có `trace_id`.
3. **HTTP:** giữ router hiện tại, bọc bằng `httpsec.Chain`. Đưa `/livez` và `/readyz` vào `RateLimitConfig.SkipPaths`.
4. **Auth:** `auth.NewChain` rồi `ginx.RequireAuth`. So chủ sở hữu bằng `principal.CallerID()`, không so `Subject`.
5. **Database:** `database.Open`.
6. **Outbox trong transaction GORM** (xem `service/examples/gormtx`):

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

   `idempotency.Store.Execute` tự mở transaction, đừng bọc thêm một transaction GORM bên ngoài. Trong callback, mở GORM trên `*sql.Tx` được truyền vào:

   ```go
   gormTx, err := gorm.Open(mysql.New(mysql.Config{
       Conn: tx, SkipInitializeWithVersion: true,
   }), &gorm.Config{})
   ```

7. **Trace:** `telemetry.Setup` lúc start, `telemetry.InstrumentHandler` và `telemetry.InstrumentClient`.
8. **Worker:** `outbox.NewRelay`, kèm vòng dọn `idempotency.Store.DeleteExpired`, `outbox.Store.DeleteSent`, `outbox.Inbox.DeleteOlder`.

Bảng cần tạo nằm ở `kit/idempotency/schema.sql` và `kit/outbox/schema.sql`.

## Vận hành

**Shutdown.** `SHUTDOWN_TIMEOUT` mặc định 25s. Worker yêu cầu giá trị này dài hơn một lần publish cộng hai lần ghi (mặc định 20s).

**Outbox.** Relay claim event bằng `SELECT ... FOR UPDATE SKIP LOCKED`, theo thứ tự `seq` do MySQL cấp, kèm claim token và lease tính bằng giờ database. Giao nhận là at-least-once. Thứ tự được giữ theo từng aggregate: event cũ chưa gửi xong thì event mới của cùng aggregate phải chờ.

Event vượt `MaxAttempts` được đánh `dead`. Một event `dead` vẫn chặn các event sau của cùng aggregate để không áp dụng sai thứ tự, nên hãy cảnh báo theo trạng thái này và đưa lại hàng đợi bằng `Redrive`.

**Dọn dữ liệu.** Worker xoá key hết hạn, outbox đã gửi và inbox cũ hơn 24 giờ, mỗi vòng tối đa 500 dòng.

**Rate limit.** `RATE_LIMIT_RPS` (mặc định 20) và `RATE_LIMIT_BURST` (mặc định 40), tính riêng từng process. Chạy sau load balancer thì đặt `TRUSTED_PROXY_CIDRS`, nếu không mọi client dùng chung một bucket.

**Migration.** Chạy bằng lệnh riêng `cmd/migrate`. API và worker không tự migrate.

**Kiểm tra.**

```bash
make fmt-check vet test-race lint vuln build
MYSQL_TEST_DSN='root:@tcp(127.0.0.1:3306)/app_test?parseTime=true&charset=utf8mb4&loc=UTC' make test-integration
make test-live   # gọi API public thật
```

## Giới hạn hiện tại

- `kit/idempotency` và `kit/outbox` ở mức **experimental**: API và schema có thể đổi trước v1.
- Phần SQL viết cho MySQL 8.4, chưa hỗ trợ database khác.
- Chưa có load test và chưa có số liệu production.
- Rate limit không chia sẻ giữa các instance.
- Outbox không phải exactly-once, consumer cần inbox hoặc tự chống trùng.
- Mã tiền đúng định dạng nhưng không nhà cung cấp nào hỗ trợ sẽ trả 503.
- `docker-compose.yml` cho root không mật khẩu, chỉ dùng cho máy dev.

## Tài liệu tham khảo

- [Organizing a Go module](https://go.dev/doc/modules/layout)
- [Package names](https://go.dev/blog/package-names)
- [Go Code Review Comments](https://go.dev/wiki/CodeReviewComments)
- [Google Go Style Guide](https://google.github.io/styleguide/go/)
- [Security best practices for Go](https://go.dev/doc/security/best-practices)
- [OWASP Cheat Sheet Series](https://cheatsheetseries.owasp.org/)
- [RFC 8725: JWT Best Current Practices](https://www.rfc-editor.org/rfc/rfc8725)

## Đóng góp và license

Góp ý qua issue hoặc pull request. Lỗi bảo mật xin báo riêng theo [SECURITY.md](SECURITY.md).

Phát hành theo [MIT License](LICENSE).

GO ?= go
export GOTOOLCHAIN ?= go1.27.4

LINT := github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0
VULN := golang.org/x/vuln/cmd/govulncheck@v1.10.0

# scripts/dev.sh implements the run targets. It detects this layout and the
# layout written by scripts/new-service.sh (service module at the repo root).
.DEFAULT_GOAL := help

.PHONY: help env db-up db-down migrate run run-worker token rates call cmd demo
.PHONY: fmt fmt-check vet test test-race test-integration test-live lint vuln build

help env db-up db-down migrate run run-worker token rates call demo:
	@bash scripts/dev.sh $@

cmd:
	@bash scripts/dev.sh cmd $(CMD)

# This checkout has kit/ and service/. A repo from scripts/new-service.sh is
# the service module itself and has no kit/go.mod.
ifeq ($(wildcard kit/go.mod),)

fmt:
	GOWORK=off $(GO) fmt ./...

fmt-check:
	@set -eu; \
	gofmt="$$($(GO) env GOROOT)/bin/gofmt"; \
	files="$$("$$gofmt" -l .)"; \
	if [ -n "$$files" ]; then printf '%s\n' "$$files"; exit 1; fi

vet:
	GOWORK=off $(GO) vet ./...

test:
	GOWORK=off $(GO) test -count=1 ./...

test-race:
	GOWORK=off $(GO) test -race -count=1 ./...

test-integration:
	MYSQL_TEST_DSN="$${MYSQL_TEST_DSN:?set MYSQL_TEST_DSN}" GOWORK=off $(GO) test -tags=integration -race -count=1 -p 1 -timeout 180s ./...

test-live:
	GOWORK=off $(GO) test -tags=live -count=1 -timeout 60s ./internal/marketrate

lint:
	GOWORK=off $(GO) run $(LINT) run ./...

vuln:
	GOWORK=off $(GO) run $(VULN) ./...

build:
	GOWORK=off $(GO) build ./...

else

fmt:
	$(GO) fmt ./kit/... ./service/...

fmt-check:
	@set -eu; \
	gofmt="$$($(GO) env GOROOT)/bin/gofmt"; \
	files="$$("$$gofmt" -l kit service)"; \
	if [ -n "$$files" ]; then printf '%s\n' "$$files"; exit 1; fi

vet:
	cd kit && GOWORK=off $(GO) vet ./...
	cd service && GOWORK=off $(GO) vet ./...

test:
	$(GO) test -count=1 ./kit/... ./service/...

test-race:
	$(GO) test -race -count=1 ./kit/... ./service/...

test-integration:
	MYSQL_TEST_DSN="$${MYSQL_TEST_DSN:?set MYSQL_TEST_DSN}" $(GO) test -tags=integration -race -count=1 -p 1 -timeout 180s ./kit/... ./service/...

test-live:
	cd service && $(GO) test -tags=live -count=1 -timeout 60s ./internal/marketrate

lint:
	cd kit && GOWORK=off $(GO) run $(LINT) run ./...
	cd service && GOWORK=off $(GO) run $(LINT) run ./...

vuln:
	cd kit && GOWORK=off $(GO) run $(VULN) ./...
	cd service && GOWORK=off $(GO) run $(VULN) ./...

build:
	cd kit && GOWORK=off $(GO) build ./...
	cd service && GOWORK=off $(GO) build ./...

endif

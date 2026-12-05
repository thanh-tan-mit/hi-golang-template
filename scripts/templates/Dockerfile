# Builds this module on its own. go mod download needs a released kit
# (scripts/new-service.sh KIT_VERSION=v0.1.0). A replace that points outside
# this directory is not in the build context, so docker build fails until
# that replace is removed.
#
# The runtime stage matches the repository Dockerfile. Keep them together.

FROM golang:1.27.4 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ENV CGO_ENABLED=0
RUN go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api \
    && go build -trimpath -ldflags="-s -w" -o /out/worker ./cmd/worker \
    && go build -trimpath -ldflags="-s -w" -o /out/migrate ./cmd/migrate

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/api /api
COPY --from=build /out/worker /worker
COPY --from=build /out/migrate /migrate
USER nonroot:nonroot
ENTRYPOINT ["/api"]

# Build from the repository root:
#   docker build -t orders .
# The image contains binaries only. Configuration and secrets come from the
# environment at run time and are not copied in.
# A service from scripts/new-service.sh uses scripts/templates/Dockerfile.
# Keep the runtime stage of the two files the same.

FROM golang:1.27.4 AS build
WORKDIR /src
COPY go.work go.work
COPY kit kit
COPY service service
WORKDIR /src/service
ENV CGO_ENABLED=0
ENV GOWORK=off
RUN go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api \
    && go build -trimpath -ldflags="-s -w" -o /out/worker ./cmd/worker \
    && go build -trimpath -ldflags="-s -w" -o /out/migrate ./cmd/migrate

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/api /api
COPY --from=build /out/worker /worker
COPY --from=build /out/migrate /migrate
USER nonroot:nonroot
ENTRYPOINT ["/api"]

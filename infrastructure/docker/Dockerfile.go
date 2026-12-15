# Multi-stage Go 1.23 build for GEO Sentinel services.
# Usage:
#   docker build -f infrastructure/docker/Dockerfile.go \
#     --build-arg SERVICE=core-api -t geo-sentinel/core-api .

ARG GO_VERSION=1.23.4

FROM golang:${GO_VERSION}-bookworm AS builder

WORKDIR /src

COPY go.mod go.sum* ./
RUN --mount=type=cache,target=/go/pkg/mod \
    go mod download || true

COPY . .

ARG SERVICE=core-api
ENV CGO_ENABLED=0 GOOS=linux
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    go build -trimpath -ldflags="-s -w" -o /out/service ./services/${SERVICE}

FROM gcr.io/distroless/static-debian12:nonroot

ARG SERVICE=core-api
LABEL org.opencontainers.image.title="geo-sentinel-${SERVICE}" \
      org.opencontainers.image.source="https://github.com/abdullahbabuofficial/GEO"

COPY --from=builder /out/service /service

USER nonroot:nonroot
EXPOSE 8080
ENTRYPOINT ["/service"]

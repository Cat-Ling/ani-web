# syntax=docker/dockerfile:1

FROM --platform=$BUILDPLATFORM golang:1.25-alpine AS builder
ARG TARGETOS=linux
ARG TARGETARCH
ARG TARGETVARIANT=""
ARG VERSION=0.4.1

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
COPY web ./web

RUN set -eu; \
    export CGO_ENABLED=0 GOOS="${TARGETOS:-linux}" GOARCH="${TARGETARCH:-amd64}"; \
    variant="${TARGETVARIANT:-}"; \
    if [ "${GOARCH}" = "arm" ] && [ -n "${variant}" ]; then \
      export GOARM="${variant#v}"; \
    fi; \
    go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" -o /out/ani-web ./cmd/ani-web && \
    mkdir -p /data/state /data/cache /data/config /data/data

FROM alpine:3.21
LABEL org.opencontainers.image.title="ani-web" \
      org.opencontainers.image.description="Single-binary Go anime streaming web app" \
      org.opencontainers.image.source="https://github.com/Cat-Ling/ani-web" \
      org.opencontainers.image.licenses="GPL-3.0-or-later"

RUN apk add --no-cache ca-certificates tzdata
WORKDIR /data
COPY --from=builder /out/ani-web /ani-web
COPY --from=builder --chown=65532:65532 /data /data

ENV HOME=/data \
    XDG_STATE_HOME=/data/state \
    XDG_CACHE_HOME=/data/cache \
    XDG_CONFIG_HOME=/data/config \
    XDG_DATA_HOME=/data/data \
    ANI_WEB_LISTEN=0.0.0.0:8089

EXPOSE 8089
USER 65532:65532
ENTRYPOINT ["/ani-web"]

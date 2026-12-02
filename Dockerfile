# syntax=docker/dockerfile:1.7
# ---------- 1. build the web UI ----------
FROM --platform=$BUILDPLATFORM node:22-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json* ./
RUN npm ci --no-audit --no-fund
COPY web/ ./
RUN npm run build

# ---------- 2. build the Go binary ----------
FROM --platform=$BUILDPLATFORM golang:1.26.11-alpine AS build
ARG TARGETOS TARGETARCH VERSION=dev
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY . .
COPY --from=web /src/web/dist ./web/dist
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /out/pocket-core ./cmd/pocket-core

# ---------- 3. installer agent (target "installer") ----------
# The host-side helper behind Install/Update/Remove, as its own image for
# setups without a host binary: docker CLI + compose, the Docker socket
# mounted in (see deploy/install.sh).
FROM alpine:3.21 AS installer
RUN apk upgrade --no-cache && apk add --no-cache ca-certificates tzdata docker-cli docker-cli-compose
COPY --from=build /out/pocket-core /usr/local/bin/pocket-core
ENV HOME=/tmp
LABEL org.opencontainers.image.title="Pocket Core installer" \
      org.opencontainers.image.description="Installs, updates and removes Pocket apps for Pocket Core." \
      org.opencontainers.image.source="https://github.com/abjelosevic88/pocket-homelab-core" \
      org.opencontainers.image.licenses="MIT"
ENTRYPOINT ["pocket-core", "installer"]

# ---------- 4. runtime (default) ----------
FROM alpine:3.21
RUN apk upgrade --no-cache && apk add --no-cache ca-certificates tzdata curl \
 && addgroup -g 1000 app && adduser -u 1000 -G app -D -h /data app
COPY --from=build /out/pocket-core /usr/local/bin/pocket-core
ENV DATA_DIR=/data PORT=8080 HOST=0.0.0.0
VOLUME ["/data"]
EXPOSE 8080
USER app
WORKDIR /data
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 CMD curl -fsS http://localhost:8080/healthz || exit 1
LABEL org.opencontainers.image.title="Pocket Core" \
      org.opencontainers.image.description="The hub of a Pocket Box: app registry, event bus, OpenID Connect provider and one-QR device pairing for the Pocket Homelab client." \
      org.opencontainers.image.source="https://github.com/abjelosevic88/pocket-homelab-core" \
      org.opencontainers.image.licenses="MIT"
ENTRYPOINT ["pocket-core"]

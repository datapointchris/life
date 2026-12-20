# Build stage
FROM node:24-alpine AS builder

WORKDIR /app

# Install dependencies first (layer caching)
COPY frontend/package*.json ./
RUN npm ci

# Copy frontend source
COPY frontend/ .

# Only production builds this image, and its API sits under the page's own origin.
ARG VITE_API_URL=/api/v1

# Where the SPA sends its traces and log records, and the token it sends with them. Left unset,
# nothing leaves the browser. The token ships in the bundle, so it gates the endpoint without
# being secret, and an ARG keeps a new token from being masked by a cached build layer.
ARG VITE_OTEL_ENDPOINT
ARG VITE_OTEL_INGEST_TOKEN

RUN npm run build

# Caddy compiled from its release's source. A released Caddy binary keeps the
# Go and the modules it was built with until upstream's next release, so an
# advisory against either stays in the image for as long as upstream waits.
# This stage builds that release with the Go toolchain the CLI uses, and raises
# the modules named in go get to their patched versions.
FROM golang:1.26.12-alpine AS caddy-builder
WORKDIR /caddy
RUN printf '%s\n' \
      'package main' \
      'import (' \
      '    caddycmd "github.com/caddyserver/caddy/v2/cmd"' \
      '    _ "github.com/caddyserver/caddy/v2/modules/standard"' \
      ')' \
      'func main() { caddycmd.Main() }' > main.go \
 && go mod init caddy \
 && go get github.com/caddyserver/caddy/v2@v2.11.9 \
      golang.org/x/net@v0.64.0 \
      github.com/klauspost/compress@v1.20.2 \
 && go mod tidy \
 && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /caddy/caddy .

# Production stage — Caddy serves static files with SPA routing
FROM caddy:2.11-alpine

COPY --from=caddy-builder /caddy/caddy /usr/bin/caddy

# The upgrade moves every Alpine package the base image carries to the branch's
# current security release, because the base tag is rebuilt less often than
# Alpine ships fixes.
#
# An account of its own, apart from the API's, so it runs neither as root nor as
# a person. A copied binary carries no file capability, so setcap gives it
# cap_net_bind_service, as the caddy image does its own. The server then binds
# :80 unprivileged.
RUN apk upgrade --no-cache \
 && setcap cap_net_bind_service=+ep /usr/bin/caddy \
 && addgroup -S -g 10028 life-frontend \
 && adduser -S -D -H -u 10028 -G life-frontend -s /sbin/nologin life-frontend \
 && chown -R life-frontend:life-frontend /data /config

COPY --from=builder /app/dist /srv
COPY frontend/Caddyfile /etc/caddy/Caddyfile

USER 10028:10028
EXPOSE 80

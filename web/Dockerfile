# syntax=docker/dockerfile:1

# The web image: Caddy serving the built SPA and proxying the API's paths to the
# API. The build context is this directory.

# The same Node major as development, because npm lockfile formats change between majors.
FROM node:24-alpine AS builder

WORKDIR /web

# Dependencies first, in a layer of their own, so a source change reuses it.
COPY package.json package-lock.json .npmrc ./
RUN npm ci --no-audit --no-fund

COPY . .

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


# The base names the Caddy minor the binary above is built from.
FROM caddy:2.11-alpine

LABEL org.opencontainers.image.source="https://github.com/datapointchris/life" \
      org.opencontainers.image.description="The life web app: the SPA, served by Caddy beside a proxy to the life API" \
      org.opencontainers.image.licenses="MIT"

# The copied binary carries no file capability, and needs none to bind 8080.
COPY --from=caddy-builder /caddy/caddy /usr/bin/caddy
COPY --from=builder /web/dist /srv
COPY Caddyfile.docker /etc/caddy/Caddyfile

# The base tag's own packages trail the fixes its Alpine branch has published
# since, so the image upgrades them at build.
#
# Caddy writes its instance id under /data and reads /config. A cluster mounts
# both writable over a read-only root, and anywhere else the image's own copies
# have to be writable by the process.
RUN apk upgrade --no-cache \
 && chown 10028:10028 /data /config

# A numeric uid, so a cluster's runAsNonRoot can check it. 10028 is the uid
# homelab's host-deploys/system-users.json gives the life pages' account, and a
# namespace admits only its own.
USER 10028:10028
EXPOSE 8080

# The Caddyfile proxies the API's paths to LIFE_API_UPSTREAM, as host:port. Caddy
# reads an unset one as no upstream and answers each API request with an error,
# so the container refuses to start without it.
CMD ["sh", "-c", ": \"${LIFE_API_UPSTREAM:?names the API this proxies to, as host:port}\"; exec caddy run --config /etc/caddy/Caddyfile --adapter caddyfile"]

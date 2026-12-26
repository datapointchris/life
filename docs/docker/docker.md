# Docker Architecture and Build Process

Two Dockerfiles build the application. `Dockerfile` at the repository root
builds the Python services, and `web/Dockerfile` builds the web image for
production: the Vue bundle, served by Caddy beside a proxy to the API.

## The Python image is one multi-stage build

A build always passes `--target`, because there is no sensible default among
the stages.

| Stage                | From                          | Dependencies installed           |
| -------------------- | ----------------------------- | -------------------------------- |
| `base`               | `uv:python3.14-trixie-slim`   | System packages only             |
| `development`        | `base`                        | Everything, including dev        |
| `testing`            | `base`                        | Production plus the `test` group |
| `production-builder` | `base`                        | Production only                  |
| `production`         | `python:3.14-slim-trixie`     | Copied from `production-builder` |

`base` installs the system packages every stage needs, including the
PostgreSQL 16 client. The client comes from the PostgreSQL project's own apt
repository rather than Debian's, as the `Dockerfile` sets up.

Dependencies are installed with `uv sync --locked`, against `uv.lock`. Each
stage mounts `uv.lock` and `pyproject.toml` rather than copying them, then
copies the source afterwards, so editing application code does not invalidate
the dependency layer.

`production` starts from a plain Python image rather than the `uv` one and
copies `/app` out of `production-builder`. That leaves `uv` itself, the build
caches and the dev dependencies behind. It creates the `ichrisbirch` user at
uid 10300 and runs as it.

`development` and `testing` run as root. Compose bind-mounts the source tree
into both, and root can write into it whichever host user owns it.

## One image runs the one Python service

The image sets no command. Each environment names its own
`uvicorn life.wsgi_api:api`: `deploy/app/api.yaml` sets production's worker
count, and `docker-compose.dev.yml` runs one with `--reload`. The daily
tasks run in each API process's job queue worker, so no second Python service
runs.

Production disables uvicorn's access log. Request logging is middleware's job.
Two loggers writing the same requests is two formats to parse.

## The web image is built for production and not for dev

`web/Dockerfile` builds from `web/` as its context. `node:24-alpine` runs
`npm ci` and `npm run build`, a Go stage compiles Caddy, and a Caddy base image
takes the bundle and `web/Caddyfile.docker`. It serves on port 8080, as the
numeric uid that `web/Dockerfile` names. Caddy sends the API's paths to the API
that `LIFE_API_UPSTREAM` names, as `host:port`, and the container refuses to
start without it. Every other path is a file from the bundle, or else `index.html`,
so a deep link renders rather than 404ing.

Every path that answers with `index.html` is sent with `Cache-Control:
no-store`. A browser holding an old copy would keep loading the old bundle after
a deploy. The hashed files under `/assets/` are cached for a year, and a name
no release holds answers 404.

The SPA calls the API at `/api/v1` on its own origin in every environment, and
Caddy proxies it to FastAPI unchanged.

Dev and test never build this image. Their `web` service runs
`npm install && npm run dev`, dev on `node:24-alpine` and test on Playwright's
image, so Vite's dev server answers on port 5173 with hot module replacement.
It proxies the same paths Caddy does (`web/vite.config.ts`).

Caddy serves the frontend you deploy and Vite serves the one you develop
against. So a fault in the SPA fallback, or anywhere else in
`web/Caddyfile.docker`, cannot show up in dev or in the e2e suite.
`tests/web/test_caddyfile_routes.py` runs the Caddyfile beside a stand-in API
and checks its routes instead. The pytest hook runs only on a Python change, so
for a commit that changes the Caddyfile alone, CI's Python job checks it.

## Dev and test build locally; production pulls

| Environment | Python target | Image                         | Source |
| ----------- | ------------- | ----------------------------- | ------ |
| Development | `development` | `life:development`            | Built  |
| Testing, CI | `testing`     | `life:<test stack's project>` | Built  |
| Production  | `production`  | `ghcr.io/datapointchris/life` | Pulled |

Production never builds where it runs. `.github/workflows/release.yml` builds
each image in its own call to reusable-workflows' `image-build.yml`: the root
`Dockerfile` at `--target production`, and `web/Dockerfile`, with production's
`VITE_OTEL_ENDPOINT`. It pushes them to
GHCR tagged `sha-<7>` and `sha-<12>`, the commit's first seven and twelve
characters. A release that cuts a version publishes the Kubernetes manifests
under `deploy/` with each image pinned by digest, and the cluster pulls those.
[Production on k3s](../production-on-k3s.md) covers the rollout.

Dev and test mount `.:/app` over the image's own copy, so the code that runs is
the code on disk. Both also mount `/app/.venv` as an anonymous volume, which
shadows the bind mount at that one path and keeps the image's virtualenv rather
than the host's. Docker seeds a new anonymous volume from the image layer.
Compose would hand a recreated container the volume of the one it replaces, so
every `lifeops` `up` passes `--renew-anon-volumes`, and a rebuild picks up
dependency changes.

Do not replace that anonymous volume with a named one. A named volume survives
rebuilds, so a stale virtualenv outlives the image that was supposed to fix it.
Nothing resyncs it at startup, so the API runs without the rebuilt dependencies.

## Building

`lifeops` builds through Compose, which is what selects the target and applies
the overrides:

```bash
./ops/lifeops dev rebuild
./ops/lifeops testing rebuild
```

`lifeops --help` lists the flags each one takes.

Production is the only target that runs the source copied into its image. Dev
and test copy it too, then mount the checkout over it. So a `.dockerignore`
mistake or an uncommitted file passes dev and test and then fails in CI. CI builds that target through `image-build.yml`, as `release.yml`
does. Its `production-build` job then initializes a database from it, and starts the API on the pod's command.

## Related

- [Docker Compose Architecture](docker-compose.md)
- [Quick Reference](docker-quick-reference.md)
- [Production on k3s](../production-on-k3s.md)

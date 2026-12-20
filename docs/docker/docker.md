# Docker Architecture and Build Process

Two Dockerfiles build the application. `Dockerfile` at the repository root
builds the Python services, and `web/Dockerfile` builds the web image for
production: the Vue bundle, served by Caddy beside a proxy to the API.

## The Python image is one multi-stage build

A build always passes `--target`, because there is no sensible default among
the stages.

| Stage                | From                          | Dependencies installed           |
| -------------------- | ----------------------------- | -------------------------------- |
| `base`               | `uv:python3.14-bookworm-slim` | System packages only             |
| `development`        | `base`                        | Everything, including dev        |
| `testing`            | `base`                        | Production plus the `test` group |
| `production-builder` | `base`                        | Production only                  |
| `production`         | `python:3.14-slim-bookworm`   | Copied from `production-builder` |

`base` installs the system packages every stage needs, including the
PostgreSQL 16 client. Debian 12 ships version 15, so the client comes from the
PostgreSQL project's own apt repository rather than Debian's.

Dependencies are installed with `uv sync --locked`, against `uv.lock`. Each
stage mounts `uv.lock` and `pyproject.toml` rather than copying them, then
copies the source afterwards, so editing application code does not invalidate
the dependency layer.

`production` starts from a plain Python image rather than the `uv` one and
copies `/app` out of `production-builder`. That leaves `uv` itself, the build
caches and the dev dependencies behind. It creates an `app` user and runs as
it.

`development` and `testing` run as root. Both bind-mount the source tree from
the host and run `uv` against it at runtime. Only a root process can write into
a host-owned mount.

## One image runs both Python services

`docker-compose.yml` declares an `x-app-build` anchor and both `api` and
`scheduler` merge it. They differ only in their `command`:

- `api` — `uvicorn life.wsgi_api:api`, four workers in production,
  `--reload` in dev.
- `scheduler` — `python -m life.wsgi_scheduler`.

The two services share a dependency set and a runtime. A second image would
duplicate every layer and change nothing, so they share one.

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

`VITE_API_URL` is a build argument, not a runtime variable. Vite substitutes it
into the bundle at build time, so changing it means rebuilding the image.
Production passes `/api/v1`, on the same origin, which Caddy proxies to FastAPI unchanged.

Dev and test never build this image. Their `web` service runs
`npm install && npm run dev`, dev on `node:24-alpine` and test on Playwright's
image, so Vite's dev server answers on port 5173 with hot module replacement.

Caddy serves the frontend you deploy and Vite serves the one you develop
against. So a fault in the SPA fallback, or anywhere else in
`web/Caddyfile.docker`, cannot show up in dev or in the e2e suite.
`tests/web-caddyfile-routes.bats` runs the Caddyfile beside a stand-in API and
checks its routes instead.

## Dev and test build locally; production pulls

| Environment | Python target | Image                         | Source |
| ----------- | ------------- | ----------------------------- | ------ |
| Development | `development` | `life:development`            | Built  |
| Testing     | `testing`     | `life:life-test-<checkout>`   | Built  |
| CI          | `testing`     | `life:life-test-<repository>` | Built  |
| Production  | `production`  | `ghcr.io/datapointchris/life` | Pulled |

Production never builds on the server. `.github/workflows/release.yml` builds
both images on a matrix: the root `Dockerfile` at `--target production`, and
`web/Dockerfile`, whose `VITE_API_URL` defaults to `/api/v1`. It pushes
them to GHCR tagged `latest`, `sha-<7>` and `sha-<12>`, the commit's first seven
and twelve characters. `docker-compose.app.yml` names those images and has no
`build` section at all. So the deploy pulls a tested artifact rather than
compiling one next to a live database.

A release's version is `sha-<12>`. Under it the release also pushes its deploy
directory with ORAS, as `ghcr.io/datapointchris/life/deploy`. That directory
holds every file `scripts/deploy-homelab.sh` reads, at its path in the repo,
and its `docker-compose.app.yml` names each image by digest rather than
`latest`. `release/push-deploy-directory` renders and pushes it. A version
already published is never replaced, and a re-run of a release builds and
pushes nothing new. The package is public, so
`oras pull ghcr.io/datapointchris/life/deploy:sha-<12>` needs no login.

Dev and test mount `.:/app` over the image's own copy, so the code that runs is
the code on disk. Both also mount `/app/.venv` as an anonymous volume, which
shadows the bind mount at that one path and keeps the image's virtualenv rather
than the host's. Docker seeds a new anonymous volume from the image layer.
Compose would hand a recreated container the volume of the one it replaces, so
every `lifeops` `up` passes `--renew-anon-volumes`, and a rebuild picks up
dependency changes.

Do not replace that anonymous volume with a named one. A named volume survives
rebuilds, so a stale virtualenv outlives the image that was supposed to fix it,
and the API sits in `health: starting` while `uv` resyncs at runtime.

## Building

`lifeops` builds through Compose, which is what selects the target and applies
the overrides:

```bash
./ops/lifeops dev rebuild
./ops/lifeops testing rebuild
./ops/lifeops prod build-test
```

`lifeops --help` lists the flags each one takes.

Production is the only target that copies source into the image, so a
`.dockerignore` mistake or an uncommitted file passes dev and test and then
fails in CI. `prod build-test` builds that target locally, which is the build
`release.yml` runs.

## Related

- [Docker Compose Architecture](docker-compose.md)
- [Quick Reference](docker-quick-reference.md)
- [Blue/green deployment](../blue-green-deployment.md)

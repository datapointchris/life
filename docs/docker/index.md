# Docker

Life's dev and test stacks run as containers, orchestrated with Docker
Compose. Production runs the same images on Kubernetes, described in
[Production on k3s](../production-on-k3s.md).

`./ops/lifeops --help` is the command surface for dev and testing. These pages
point at it rather than reproduce it. A `docker compose` line copied into prose
goes stale the first time a flag or a file name changes, and nothing fails when
it does.

## Services

| Service    | What it is                        |
| ---------- | --------------------------------- |
| `api`      | FastAPI backend                   |
| `web`      | Vue 3 SPA, and the proxy to `api` |
| `postgres` | Application database              |

## Compose files

Each file stands alone.

| File                      | Environment                                                 |
| ------------------------- | ----------------------------------------------------------- |
| `docker-compose.dev.yml`  | Local development, on fixed 127.0.0.1 ports                 |
| `docker-compose.test.yml` | Each checkout's test stack, on 127.0.0.1 ports Docker picks |

`lifeops {dev,testing} docker [service]` prints the resolved result for an
environment.

## Environments

Development serves the page and the API on one origin,
`http://127.0.0.1:5173/`, with the API under `/api/v1`. Dev adds an
`otel-collector` service, which takes the browser's traces at
`http://127.0.0.1:14318`.
[Logging](../logging-configuration.md#the-dev-stacks-collector) says where it
sends them. pytest runs against its own Postgres.
The e2e suite runs inside the checkout's test stack, whose origin is
`http://127.0.0.1:<port>` on a port Docker picks.

Production pulls the images a release publishes and rolls them out on k3s.
Nothing deploys by hand.

## Configuration

Dev loads the checkout's `.env` and sets `LIFE_ENVIRONMENT=development`.
`.env.example` lists the keys. The test stack reads the committed
`tests/testing.env`. Production's pods take every key from the cluster. See
[Configuration](../configuration.md).

## The images

Two Dockerfiles, because the Python services and the frontend are built
differently.

`Dockerfile` at the root builds `api`. It is multi-stage —
`base`, `development`, `testing`, `production-builder`, `production` — so a
build always passes `--target`. Dependencies are installed with `uv`. The
`production` stage runs as a non-root user. `development` and `testing` run as
root, because Compose bind-mounts the source tree, which a host user owns.

`web/Dockerfile` builds `life-web` for production only. Node builds the bundle,
and Caddy serves it on port 8080 beside a proxy that passes the API's paths to
the API. In dev and test there is no build: the `web` service runs
`npm install && npm run dev`, so the Vite dev server is what answers.

Dev and test read Python code from a bind mount rather than from the image, so
a Dockerfile fault can pass both and fail the production build. CI builds both
production images, then its `production-build` job starts the API from its
image with the pod's command, and fails unless it reports ready.

## These pages

- [Docker Architecture and Build Process](docker.md) — the Dockerfile, its
  stages and how an image reaches each environment.
- [Docker Compose Architecture](docker-compose.md) — the file each environment
  runs, its services, and the mounts that are not obvious.
- [Quick Reference](docker-quick-reference.md) — the `lifeops` verb for each
  common task, and the raw `docker` commands that have no `lifeops` equivalent.

## Related

- [Configuration](../configuration.md)
- [Testing](../testing/overview.md)
- [DevOps](../devops/index.md)
- [Troubleshooting](../troubleshooting.md)

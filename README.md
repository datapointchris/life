# Life

[![pre-commit](https://img.shields.io/badge/pre--commit-enabled-brightgreen?logo=pre-commit)](https://github.com/pre-commit/pre-commit)

A personal productivity web application. It tracks tasks, habits,
books, articles, events, countdowns and recipes, and exposes each of them
through a REST API, a browser UI and a command-line client.

## What runs

| Service | Framework | Purpose |
| --- | --- | --- |
| API | FastAPI | REST backend, Authelia ForwardAuth and OIDC auth, and the job queue that runs the daily autotasks and autofun |
| Web | Vue 3 + TypeScript, served by Caddy | Every page, and the proxy that passes the API's paths to the API |

Both share one PostgreSQL database, which also holds the API's job queue. In dev and
test, Docker Compose runs them on 127.0.0.1 over plain HTTP. Production runs them on Kubernetes.

`cli/` is a separate Go module building `life`, a REST client over the same API.
`ops/lifeops` is the bash tool that drives the dev and test environments.
It and the scripts it calls run on bash 3.2, the version macOS ships, so they
use no bash-4 constructs such as `mapfile` or `declare -A`.

## First run

Requires Docker, [uv](https://docs.astral.sh/uv/), Python 3.14 and Node 24.

```bash
cp -n .env.example .env       # the dev stack refuses to start without a .env
./ops/lifeops dev start       # build and start every service, then migrate and add users
./ops/lifeops dev health      # confirm the containers are up
```

That serves the app and the API on one origin, `http://127.0.0.1:5173/`, with
the API's Swagger docs at `http://127.0.0.1:5173/api/v1/docs`.

`./ops/lifeops dev db seed --scale 1` fills the database with sample data.

## Tests

```bash
task test                    # every suite but e2e: Python, the CLI and the frontend
task lint                    # every read-only check; task format rewrites
./ops/lifeops test run        # Python suite, against its own Postgres
./ops/lifeops test e2e        # Playwright, inside this checkout's test stack
cd web && npm test           # TypeScript build check plus unit tests
```

Each pytest session starts and discards its own Postgres, unless
`TEST_DATABASE_URL` names a server to use instead. The e2e
suite runs inside a compose project named after the checkout, whose web and api
ports Docker picks on 127.0.0.1. So two checkouts run either suite at once
without touching each other or the dev stack.

## Documentation

`mkdocs serve` builds the full documentation at `http://127.0.0.1:8000`. Start
with [Quick Start](docs/quick-start.md), then
[Testing](docs/testing/overview.md) and
[Production on k3s](docs/production-on-k3s.md).

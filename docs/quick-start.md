# Quick Start Guide

Get the Life application running locally. The dev stack needs Docker and nothing else: no reverse proxy, certificates or `/etc/hosts` entries.

## Prerequisites

- **Docker**, with the Compose plugin
- A `.env` in the checkout, copied from `.env.example`

## Start the dev stack

```bash
cd life
cp -n .env.example .env
./ops/lifeops dev start
```

`dev start` brings up `docker-compose.dev.yml`, which stands alone, then migrates the database and creates the person's users row. It prints the addresses, each on 127.0.0.1:

| What | Address |
| --- | --- |
| The page, and the API under `/api/v1` | <http://127.0.0.1:5173/> |
| The API alone, which takes only a bearer token | `http://127.0.0.1:8000` |
| The OpenTelemetry Collector's OTLP/HTTP port | `http://127.0.0.1:14318` |
| PostgreSQL | `127.0.0.1:5432` |
| Redis | `127.0.0.1:6379` |

The page and the API share one origin, as they do in production. The `web` service runs the Vite dev server, which serves the page and proxies `/api/*`, `/.well-known/*` and `/health` to the API. The proxy adds the `Life-Edge-Secret` that production's edge adds after its login, from the `.env`'s `EDGE_SECRET`. So every request from the page runs as the person that `PERSON_EMAIL` names, with no login.

Spans and log records print in `./ops/lifeops dev logs otel-collector`, unless `LIFE_OTEL_FORWARD_ENDPOINT` names a Collector to forward them to.

## Daily commands

```bash
./ops/lifeops dev status        # containers and addresses
./ops/lifeops dev health        # containers, then /health and the page
./ops/lifeops dev logs api      # one service's logs
./ops/lifeops dev smoke         # the API's smoke tests, through the page's origin
./ops/lifeops dev restart
./ops/lifeops dev stop
```

From a shell, the page's origin reaches the API as the person: `curl -s http://127.0.0.1:5173/api/v1/tasks`.

## When something is wrong

- **A port is already in use**: the dev stack's ports are fixed. `ss -ltnp | grep -E ':(5173|8000|5432|6379|14318) '` names what holds one.
- **A code change is not taking effect**: follow the escalation ladder in `CLAUDE.md`, `dev stop` and `dev start` first, then `dev rebuild --volumes`.
- **Every API call answers 401**: the `.env` lacks `EDGE_SECRET`, or it differs from the one the web container started with. `dev restart` passes the current one.

## Tests

```bash
# pytest starts its own Postgres and Redis
./ops/lifeops test run

# the e2e suite runs inside this checkout's test stack, on 127.0.0.1 ports Docker picks
./ops/lifeops test e2e
./ops/lifeops testing status    # the test stack's addresses
```

[Test Environment Configuration](testing/environment.md) covers both.

## Learn more

- **[Developer Setup](developer_setup.md)** - Complete development environment setup
- **[Testing Guide](testing/overview.md)** - Running tests and test environments
- **[Docker Quick Reference](docker/docker-quick-reference.md)** - the `lifeops` verb for each common task
- **[Traefik in Production](traefik-deployment.md)** - How production routes to the web container
- **[CLI Command Troubleshooting](troubleshooting/cli-commands.md)** - CLI usage and migration guide

Production runs on the homelab, not locally. See the [Homelab Deployment Guide](homelab-deployment.md).

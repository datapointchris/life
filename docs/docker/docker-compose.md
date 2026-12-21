# Docker Compose Architecture

Each environment's compose file stands alone. Production runs on k3s and reads
no compose file, so these two are the dev and test stacks alone.

## What each environment composes

| Environment | File                      | Project name                     |
| ----------- | ------------------------- | -------------------------------- |
| Development | `docker-compose.dev.yml`  | `life-dev`                       |
| Testing     | `docker-compose.test.yml` | `life-test-<checkout directory>` |
| CI          | `docker-compose.test.yml` | `life-test-<repository name>`    |

`ops/lifeops` holds these as `COMPOSE_DEV` and `COMPOSE_TEST`. Read them there
rather than assembling `-f` flags by hand. The test set interpolates from
`tests/testing.env`, and dev from the checkout's `.env`.

## Each compose set is one file

Every set `lifeops` runs is a single file.
`lifeops {dev,testing} docker [service]` prints the resolved result.

## Services

| Service    | Internal port | Notes           |
| ---------- | ------------- | --------------- |
| `postgres` | 5432          | PostgreSQL 16   |
| `api`      | 8000          | FastAPI         |
| `web`      | 5173          | Vite dev server |

`api` waits on a health check rather than start order:

```yaml
depends_on:
  postgres:
    condition: service_healthy
```

### The web container sends the API's paths to the API

In production every path on life's hosts reaches the web container, where Caddy
sends the API's paths to the API (`web/Caddyfile.docker`). In dev and test the
web container's Vite dev server takes every path and proxies the same ones
(`web/vite.config.ts`). So a new Vue route needs no routing edit in any
environment.

Every port dev and test publish binds 127.0.0.1. Dev's are fixed, and a test
stack's web and api ports are picked by Docker.

## Development

Dev mounts `.:/app`, so the API reloads on save. `uvicorn` runs with `--reload`
scoped to `life/api`, `life/models` and `life/schemas` —
an edit outside those directories needs a restart.

### The Vue mount overlaps a bind mount with a named volume

```yaml
volumes:
  - ./web:/app
  - web_node_modules:/app/node_modules
```

The bind mount alone would expose the host's `node_modules/` to the container,
which is either empty or built for the host's platform. The named volume
shadows that one subpath, so packages installed in the container land in
Docker-managed storage.

Docker needs `./web/node_modules/` to exist on the host as a mount point.
Where it does not, the daemon creates it, and the daemon runs as root. The
directory ends up owned by `root:root`:

- The host directory looks empty even after `npm install` ran in the container.
- A host-side `npm install` writes into a root-owned directory and fails with
  `EACCES`. Create it as yourself first with `mkdir web/node_modules` if
  you need host-side packages, for a pre-commit typecheck.
- No compose setting changes this. It is mount semantics, not configuration.

A partial install left in the named volume produces `ENOTEMPTY` in a restart
loop, and a loop left running long enough has taken down `dockerd` itself.
`lifeops testing rebuild --all --volumes` wipes the volume and starts clean.
[Docker troubleshooting](../troubleshooting/docker-issues.md#container-crash-loop-that-crashes-dockerd)
has the recovery for a daemon that has already crashed.

## Testing

Every checkout gets its own test stack, and the e2e suite runs inside it.
pytest uses none of it: each session starts its own Postgres.

`ops/lifeops` passes `--project-name life-test-<checkout directory>`, and
`docker-compose.test.yml` scopes everything else to that name:

- **Container names** are `${COMPOSE_PROJECT_NAME}-<service>`.
- **Volumes and networks** carry no `name:`, so compose prefixes them with the
  project.
- **Docker picks each published port.** The web and api ports publish on
  127.0.0.1 with no host port named, so any number of stacks and the dev stack
  run side by side. `lifeops testing status` prints them.
- **The page and the API share the web port's origin.** The Vite dev server
  proxies the API's paths to `http://api:8000`, which resolves on the project's
  own network, and adds the edge secret.
- **The web container runs Playwright's image**, which carries Node and Chromium,
  so the dev server and the e2e suite share one container.

Its Postgres keeps data on tmpfs and runs with `fsync`, `synchronous_commit`
and `full_page_writes` off. Tests do not need durability. Dropping it is most
of the speed difference.

The database therefore empties whenever that container stops or is recreated.
Every `lifeops` verb that brings the stack up initializes it afterwards. A bare
`docker compose up` does not, which leaves an empty database behind healthy
containers:

```bash
./ops/lifeops test e2e          # starts the stack if needed, then runs Playwright in it
./ops/lifeops testing start     # leaves it up for repeated runs
```

[Test Environment Configuration](../testing/environment.md) covers both suites.

## CI

CI runs `docker-compose.test.yml` alone, as a workstation does. The e2e job
runs `./ops/lifeops testing start` and `./ops/lifeops test e2e`, the same
commands a workstation runs, so the project is `life-test-<repository name>`,
after the runner's checkout directory.

Do not add a named volume for `.venv` or the uv cache to any of these files.
Named volumes survive rebuilds, so a stale virtualenv outlives the image meant
to replace it, and the API hangs in `health: starting` while `uv` resyncs. The
anonymous `/app/.venv` volume is what keeps dev, test and CI behaving alike.

## When a change is not taking effect

Containers hold stale state in ways that look like application bugs: a route
returning 404 after it was added, an import failing for a package that is in
`pyproject.toml`. Work the escalation ladder in
[Testing troubleshooting](../troubleshooting/testing-issues.md#a-change-is-not-taking-effect)
before reading any of this page's diagnostics.

## Related

- [Docker Architecture and Build Process](docker.md)
- [Quick Reference](docker-quick-reference.md)
- [Docker troubleshooting](../troubleshooting/docker-issues.md)

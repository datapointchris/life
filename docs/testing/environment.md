# Test Environment Configuration

This document details how the test environments are configured, set up, and managed in the life project's testing infrastructure.

## Overview

Two suites need two different environments, and neither environment is shared between checkouts.

- **pytest** needs Postgres and Redis. Every session starts its own pair with [testcontainers](https://testcontainers-python.readthedocs.io/), on ports Docker picks, through `PrivateServices` in `tests/environment.py`. The API runs in-process through FastAPI's `TestClient`.
- **Playwright** needs the whole app: the page, the API and their database. It runs inside the checkout's test stack, a Docker Compose project that `./ops/lifeops test e2e` starts when it is down.

So two worktrees run either suite at the same time, and neither truncates the other's tables or serves the other's code.

## pytest Runs Against Its Own Postgres and Redis

A pytest session makes its environment ready in two fixtures, both session-scoped and defined in `tests/conftest.py`.

### `setup_test_environment` starts the services and brings the schema to head

It enters `PrivateServices(test_settings)`:

1. It starts a Redis and a Postgres container from the images production runs, which it reads from `docker-compose.yml`. Postgres keeps its data on tmpfs with `fsync`, `synchronous_commit` and `full_page_writes` off, and Redis persists nothing.
2. It points `test_settings` at the ports Docker published for them. Nothing builds an engine or a Redis client at import time, so every later connection reaches them.
3. It runs `full_initialization()` from `life/database/initialization.py`. That migrates the database to head, creates the APScheduler jobstore table, and inserts the admin settings row and the person's users row.

testcontainers' reaper container (Ryuk) removes both when the session ends, however it ends, including a killed process. A container that fails to start ends the session through `pytest.exit`, after stopping the one that did start.

Readiness is polled every 100 ms rather than testcontainers' default of every second.

The migrations run inside the pytest process. `alembic_config()` passes `configure_logger=False`, so `alembic/env.py` skips `fileConfig`, which would otherwise disable every logger the process already created. alembic's own records reach stderr through the root handler `life/logger.py` installs.

### `truncate_tables` resets the data

It truncates every table, then re-inserts the rows the app cannot run without. The migrations seed rows the suite must not see, which is why it runs on a database that was just created. Its body in `tests/conftest.py` lists the rows. `insert_users_for_login` then adds the login users that tests authenticate as, from `get_test_login_users` in `tests/utils/database.py`.

## Playwright Runs Inside the Checkout's Test Stack

```text
checkout A                              checkout B
  lifeops test e2e                        lifeops test e2e
    │ compose exec web                      │
    ▼                                       ▼
  project life-test-A                     project life-test-B
    web (Playwright image)                  web (Playwright image)
      Chromium ──→ 127.0.0.1:5173             Chromium ──→ 127.0.0.1:5173
      Vite: the page                          Vite: the page
            /api/* /.well-known/* /health           /api/* /.well-known/* /health
              ──→ api:8000 + Life-Edge-Secret         ──→ api:8000 + Life-Edge-Secret
    postgres  redis  scheduler              postgres  redis  scheduler
  web, api on 127.0.0.1:<Docker-picked>   web, api on 127.0.0.1:<Docker-picked>
```

`ops/lifeops` names the project `life-test-<checkout directory>`, lowercased to what compose accepts, and runs `docker-compose.test.yml` alone. Compose scopes the containers (`life-test-<checkout>-api`), the network and the node_modules volume to it. The web and api ports publish on 127.0.0.1 at host ports Docker picks, so any number of stacks run side by side. `testing start`, `restart`, `rebuild` and `status` print them, read from `docker compose port`.

The page and the API share one origin, as they do in production. The web container's Vite dev server serves the page. `server.proxy` in `web/vite.config.ts` sends `/api/*`, `/.well-known/*` and `/health` to `LIFE_API_UPSTREAM`, the same paths production's Caddyfile sends. The proxy adds `Life-Edge-Secret` from the container's `EDGE_SECRET`, which compose fills from `tests/testing.env`, so each request runs as the person, as it does behind production's edge. The api port answers without the secret, so only a bearer token gets in there.

The API and the scheduler run `life:life-test-<checkout>`, which the stack builds on its first start. So each stack's venv comes from its own checkout's lockfile, and a `testing rebuild` in one checkout reaches no other.

The installed `lifeops` is a symlink into the checkout that ran `lifeops install`. Run through it inside another checkout, it hands over to that checkout's `ops/lifeops`, so a bare `lifeops test e2e` tests the code it is run beside.

The browser runs inside the stack for one reason. Chromium in the host's network namespace watches the host's interfaces, and every container that starts or stops anywhere on the machine adds or removes one. Chromium reads that as a network change and aborts its in-flight requests with `ERR_NETWORK_CHANGED`. Inside the web container it sees only that container's interfaces.

The web service runs Playwright's image, `mcr.microsoft.com/playwright:v<version>-noble`. That image carries Node and the browsers, so the dev server and the suite share one container and one node_modules. Its tag must equal `@playwright/test` in `web/package-lock.json`, because the package launches only its own browser build. `tests/playwright-image-version.bats` holds them level.

`lifeops test e2e` runs `npx playwright test` there through `docker compose exec`, as your user, so traces and screenshots in `web/test-results/` are yours. The JSON report lands in `.test-reports/playwright-report.json`, through a bind mount of the checkout's `.test-reports/`. `playwright.config.ts` takes its `baseURL` from `LIFE_WEB_STACK_URL`, which `test e2e` sets to `http://127.0.0.1:5173`, the dev server beside the browser. Without it the config refuses to run and names `./ops/lifeops test e2e`.

The SPA's `VITE_OTEL_ENDPOINT` is `http://otlp.invalid`, a name that never resolves. `e2e/telemetry.spec.ts` answers every OTLP post itself with `page.route`, and a test page opened from the host posts to no Collector.

### What the host can and cannot do

- Browse the test app at the web port `testing status` prints.
- Run Playwright headed against it: `cd web && LIFE_WEB_STACK_URL=<that URL> npx playwright test --headed`. The browser then runs in the host's network namespace, so a container starting anywhere on the machine can abort its requests.
- Not reach the stack's Postgres or Redis by port, because neither publishes one. `docker exec -it life-test-<checkout>-postgres psql -U postgres life` is the way in, and `./ops/lifeops testing start` prints it.

### Stack lifecycle

| Verb | What it does |
| --- | --- |
| `testing start` | Removes every `life-test-*` stack whose checkout is gone, with its image, brings this one up with `up --wait`, then initializes its database |
| `testing ensure` | Starts the stack unless every service with a health check reads `healthy` |
| `testing stop` | `down --volumes` on this checkout's project alone |
| `testing restart` / `rebuild` | As for dev, scoped to this project, each ending in database initialization |
| `test e2e [spec] [args]` | `testing ensure`, then Playwright in the web container |

A checkout counts as gone when its directory holds no `.git`. The directory alone proves nothing, because Docker recreates a missing bind-mount source as an empty root-owned directory whenever one of the stack's containers starts. A stack stopped before its checkout was removed leaves only its image, which names no checkout. That image goes once no worktree of this repository is named for it, so a separate clone's stopped stack rebuilds its image at its next start.

The project name comes from the directory name, so two clones sharing one would share a stack. Every verb but `testing stop` refuses a stack another checkout started, and names the `stop`/`start` pair that takes it over.

The stack's Postgres keeps its data on tmpfs, so every stop or recreate empties it. pytest never touches it, so e2e data accumulates between runs until the stack is stopped. The specs create what they assert on, and consecutive runs pass on one database.

A new checkout's first `test e2e` starts its stack from nothing, including a full `npm install` into an empty node_modules volume. A stack holds its memory until `testing stop`, which `docker stats` shows per container.

## Running Tests Locally

```bash
# Run all Python tests
./ops/lifeops test run

# Run specific tests
./ops/lifeops test run tests/life/api/endpoints/test_tasks.py

# A bare pytest does the same, without writing the reports
uv run pytest tests/life/api/endpoints/test_tasks.py::test_create -v

# Run the e2e suite, or one spec
./ops/lifeops test e2e
./ops/lifeops test e2e e2e/tasks.spec.ts --trace on
```

`test run` writes `.test-reports/pytest-output.log` and `.test-reports/pytest-report.json` in the checkout. `test e2e` writes `.test-reports/playwright-report.json`.

### Database Lifecycle

| Operation | What it does | When |
| --- | --- | --- |
| **Initialize** (`db init`) | Migrate to head, create the jobstore table, insert the admin settings row and the person's users row. Idempotent. | Every pytest session, and the end of every `testing start`, `testing restart` and `testing rebuild` |
| **Reset** (`testing db reset`) | Drop every schema, then initialize from scratch, inside the stack's api container | Manual only — a corrupt schema, or a migration edited after it was applied |
| **Seed** (`testing db seed`) | Generated data, inside the stack's api container | Manual only |
| **Truncate** (`truncate_tables` fixture) | TRUNCATE all tables, re-insert the rows the app cannot run without | Start of every pytest session |

The migrations create every schema they write into, so a database needs nothing created ahead of `alembic upgrade head`.

## CI Environment Behavior

The Python job runs pytest on the runner, which starts its own Postgres and Redis exactly as a workstation does. It needs nothing but Docker: its configuration is the committed `tests/testing.env`.

The e2e job runs `./ops/lifeops testing start` and then `./ops/lifeops test e2e`, the same commands as a workstation. Under `CI=true`, `lifeops` adds `docker-compose.ci.yml`, which drops the API's Docker socket mount, and passes `CI` into the web container, where the Playwright config turns on retries and forbids `.only`. On a runner the checkout directory is the repository's name, so the project is `life-test-<repository name>`.

## Troubleshooting

### Containers Not Starting

```bash
./ops/lifeops testing status
./ops/lifeops testing logs
```

### Database Connection Issues

```bash
./ops/lifeops testing health
./ops/lifeops testing logs postgres
```

### pytest cannot start its services

`Could not start the Postgres and Redis this session runs against` means Docker refused a container. `docker info` says whether the daemon answers.

### CI Failures

```bash
gh run view <run-id> --log-failed
./scripts/track-gh-actions-workflow.sh logs
```

[Testing Environment Troubleshooting](../troubleshooting/testing-issues.md) covers setup failures by their error message.

## Configuration Files

| File | Purpose |
| --- | --- |
| `docker-compose.yml` | life-lxc's production, and the images pytest's services use |
| `docker-compose.test.yml` | The per-checkout test stack, standing alone: project-scoped names, 127.0.0.1 ports Docker picks, Playwright's image for web |
| `docker-compose.ci.yml` | CI-specific overrides, added by `lifeops` under `CI=true` |
| `web/vite.config.ts` | The dev server's proxy of the API's paths, with the edge secret |
| `tests/environment.py` | `PrivateServices`, pytest's Postgres and Redis |
| `tests/conftest.py` | Pytest fixtures |
| `tests/utils/database.py` | Test settings |
| `web/playwright.config.ts` | The e2e suite, driving the origin `LIFE_WEB_STACK_URL` names |

## Fixtures Reference

### Session-Scoped (run once per test session)

| Fixture | Purpose |
| --- | --- |
| `setup_test_environment` | Start this session's Postgres and Redis, initialize the database |
| `truncate_tables` | Truncate every table, re-insert the rows the app cannot run without |
| `insert_users_for_login` | Create test login users |

### Module-Scoped (run once per test file)

| Fixture | Purpose |
| --- | --- |
| `test_api` | Unauthenticated API client |
| `test_api_logged_in` | Authenticated regular user |
| `test_api_logged_in_admin` | Authenticated admin user |

### Function-Scoped (run once per test)

Same fixtures with `_function` suffix for test isolation.

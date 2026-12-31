# CLAUDE.md

## Project Overview

Life is a personal productivity web application: a FastAPI backend, whose job queue runs the daily tasks, and a Vue 3 SPA, sharing PostgreSQL. Dev and test run under Docker Compose, and production on Kubernetes.

`./ops/lifeops --help` is the command surface for dev, testing and their databases. Dev serves the page and the API on one origin, `http://127.0.0.1:5173/`, with the API under `/api/v1`. pytest runs against its own throwaway Postgres, and the e2e suite inside the checkout's own test stack.

## Production Environment

**Production runs on a k3s cluster, in the namespace `life`, NOT locally.** It serves `life.ichrisbirch.com` and `ichrisbirch.com`.

- **Deployment**: a release that cuts a version publishes `deploy/` as signed manifests, and Flux on the cluster follows them by semver. It runs the `life-migrate` Job first, then rolls `life-api` and `life-web` one pod at a time.
- **Settings**: the `life-settings` ConfigMap, the `life-secrets` Secret and the Postgres logins, all declared outside this repo, in homelab's `k3s-cluster/apps/life/`. `docs/production-on-k3s.md` says what each holds.
- **Database**: the cluster's Postgres holds database `life`, owned by role `life`, with `life_app` the API's login.

Nothing changes production but a release. `kubectl` reads the namespace where the cluster grants it.

## Architecture

### CLIs — `lifeops` (ops) and `life` (data)

- **`ops/lifeops`** — the bash ops tool: `./ops/lifeops <dev|testing> <verb>`, plus the tools `test run [path]` (pytest), `test e2e [spec]` (Playwright) and `stats`. It drives nothing in production. `lifeops install` symlinks it to `~/.local/bin/lifeops`, and run through that link inside a checkout it hands over to that checkout's own `ops/lifeops`.
- **`cli/`** — the `life` Go/cobra resource CLI: a thin REST client over the FastAPI and the programmatic data surface (`life <resource> <verb>`, `--json` on reads). It is its own Go module (`github.com/datapointchris/life/cli`). `cli/README.md` covers build, install and auth, along with the guided-create form (`internal/prompt`) and the `[]prompt.Field` pattern any resource with a closed vocabulary should follow. The Authelia client ids (`life-cli-<host>`) and the keyring service name (`life-cli`) are deployed identifiers: a token is found only under the names it was issued and stored with, so renaming either means every machine logs in again.

### Vue Frontend

- Pinia stores with `ApiError`, structured logging via `createLogger()`, `error: ref<ApiError | null>`
- `useTheme` composable: OKLCH color themes, named themes, accent hue slider, font choice
- Self-hosted fonts in `web/public/fonts/` (woff2)

**A new page needs no edit outside `web/`.** Every path on life's hosts reaches the web container. In production its Caddyfile, `web/Caddyfile.docker`, sends the API's paths to the API and serves the page for every other path. Its `@api` and `@api_root` matchers list those paths. In the dev and test stacks the Vite dev server takes every path, and `server.proxy` in `web/vite.config.ts` sends the same paths to the API.

### Authentication

**One person, behind the edge.** `caller` in `life/api/caller.py` is every router's dependency, and decides who each request is. A request with no `Authorization` header is the person (`life.person.the_person`), only when it carries the `Life-Edge-Secret` that matches `LIFE_EDGE_SECRET`. Otherwise it answers 401. A `life-cli-` token is the same person, and a `life-svc-` token a `ScopedClient`. No code reads `Remote-User`, `Remote-Email` or any other header naming a user. `LIFE_PERSON_EMAIL` names the row only when initialization seeds an empty table. The API refuses to start on an empty users table, and in production without `LIFE_EDGE_SECRET` or on any database error. Outside production, a database not yet migrated starts the API, and the initialization after it seeds the row. `docs/authentication-architecture.md` has the rest.

**Authelia (Production):** ForwardAuth on the `ichrisbirch.com` and `life.ichrisbirch.com` routes passes each browser session, and the edge then adds `Life-Edge-Secret`. Each host's bearer router carries a request holding an `Authorization` header past ForwardAuth, so the `life` CLI targets `https://life.ichrisbirch.com` and only bearer requests skip the edge. That address is the `api` key of the CLI's config file.

**OIDC bearer (the `life` CLI):** the CLI logs in with the device authorization grant, so its access token is an RFC 9068 JWT rather than an edge-authorized opaque token. pyapiauth's `caller_dependency` verifies it in-process, and its `verifier.py` docstring lists the checks. The `at+jwt` header keeps an id_token out. Authelia leaves `aud` empty through the device grant, so the `life-cli-` prefix is what keeps another product's token out. Every rejection returns one opaque 401, and a request carrying `Authorization` never falls through to the edge secret.

**API paths:** every resource route is under `/api/v1` (`API_PREFIX` in `life/api/__init__.py`), and nothing between the edge and FastAPI rewrites the path. `/`, `/health`, `/ready` and `/.well-known/oauth-protected-resource` are at the root. The web container's Caddyfile sends `/health` and the metadata to the API, and a cluster's probes read `/ready` from the API directly. Vue and pytest take the prefix in their base URL and name routes below it; the CLI adds it in `cli/internal/api/client.go`.

**RFC 9728 metadata:** `/.well-known/oauth-protected-resource` is served without authentication, only where `PUBLIC_URL` is set. `docs/authentication-architecture.md` says why the address is configured rather than derived.

**OIDC bearer (a service, running the CLI or calling the API itself):** a `life-svc-` client is a `ScopedClient`, never a user, and reaches only the routes `life/api/client_scopes.py` lists. `docs/authentication-architecture.md` gives the checks and why the prefix, not `sub`, decides.

**Login and token lifecycle belong to `github.com/datapointchris/goclilogin`**; the CLI holds only the mapping in `config.Login`, so do not reintroduce an `internal/auth` here.

The mapping passes `StateDir` explicitly rather than taking goclilogin's default, which would resolve under the keyring service name. That directory holds the refresh lock and the mode-600 token file used where there is no OS keyring. The lock is `$XDG_STATE_HOME/life/<client_id>.refresh.lock`, whose path follows the product name alone, because two versions naming different lock files would not exclude each other during an upgrade.

**Vue (Production):** Same-origin proxy — Vue calls `/api/v1/...`, and the web container's Caddy forwards `/api/*` to FastAPI unchanged. No CORS needed.

**Vue (Dev and test):** Same-origin, as in production — Vue calls `/api/v1/...`, and the Vite dev server proxies `/api/*`, `/.well-known/*` and `/health` to FastAPI. The proxy adds `Life-Edge-Secret` from the web container's `LIFE_EDGE_SECRET`, which compose fills from the dev `.env` or `tests/testing.env`. No Traefik runs in either stack.

**A cross-site write answers 403.** `RefuseCrossSiteWriteMiddleware` refuses a write whose `Sec-Fetch-Site` or `Origin` marks it cross-site, as Go's `CrossOriginProtection` does, because the edge's cookie rides on a form posted from any site. Every environment's page writes from the API's own origin, so no origin is trusted beyond it.

**FastAPI:** a handler takes the person as `CurrentUser`, and one on a route `SCOPE_ROUTES` lists takes `CurrentCaller`, both from `life/api/endpoints/auth.py`. `tests/conftest.py` overrides `caller` by function identity, and `txn_api_trusting` leaves it alone and trusts the identity provider stand-in's tokens.

### Configuration & Secrets

- Development loads a `.env` file via `python-dotenv` and sets `LIFE_ENVIRONMENT=development`. Production reads no `.env`: its pods set every key, `LIFE_ENVIRONMENT=production` among them. `testing` never reads a `.env`: importing the `tests` package loads the committed `tests/testing.env`, and the test stack's compose file passes it to each container. Every value in it was made for the tests. The process environment overrides any file.
- Production's secrets live in the cluster, and no file in this repo holds them.
- **The API logs in to Postgres as `life_app`, and only the migrations as `life`, the owner.** `life_app` holds DML on every table and no DDL, and reads the audit trail without writing it. `life/database/roles.sql` converges both roles as the superuser for pytest and the test stack, through `life/database/roles.py`. On the cluster the database's own reconciler converges the same two roles. The owner's login reaches only the migration Job, and no API pod holds it.

### Outbound HTTP Goes Through One Function

Fetching a page from a third party is `get_page` in
`life/services/outbound_http.py`. It sends a real browser's TLS fingerprint
through `curl_cffi`, follows redirects, applies a 60-second timeout and returns a
`FetchedPage`. It opens its own client span, because no OpenTelemetry
instrumentation covers `curl_cffi`. Sites behind bot protection refuse a plain HTTP client whatever user
agent it claims. Never fetch an outside URL any other way; add the case to
`get_page` instead.

Turning a URL into a title and text is `read_article_page` in
`services/url_extraction.py`, used by the recipe import. It refuses a redirect
to the homepage, a bot check and a page with too little text, each as its own
exception.

A YouTube URL never reaches `get_page`. `services/ypl_client.py` reads the
video's details and transcript from ypl, which paces every read of YouTube.
`read_article_page` and the recipe import each route a YouTube URL there. A
transcript that ypl refuses, such as a 503 while its door is busy, leaves the
video read without one, and the log names the `Retry-After`.
`YPL_API_URL` and `YPL_CLIENT_SECRET` configure it, and production's sit in
its pods' settings. Unset, a YouTube URL answers 424.

Two callers are deliberately outside `get_page`, because neither fetches a
third-party page. pyapiauth, outside `life/`, reads the identity provider's
discovery document and keys with its own client. The ypl client
talks to the deployment's own service as a client of its own.
ruff's `TID251` refuses an HTTP client imported anywhere else in the repo,
naming the file and line. `pyproject.toml` lists the clients under
`flake8-tidy-imports.banned-api`. A new exception goes under `per-file-ignores`
as its own file, with the reason beside it.

One subprocess is sanctioned: the Claude Code CLI that `claude-agent-sdk`
starts for each call from `ai/assistants/anthropic.py`.

### Background Work Is a Row in `jobs`

`life/api/jobs.py` is life's work queue in Postgres. Each API process runs one worker thread, started in `create_api`'s lifespan, which claims the oldest due row `FOR UPDATE SKIP LOCKED` and commits it `running`. The handler then runs outside any lock. A kind is a `JobKind` in `HANDLERS`, which declares its deadline, its `max_failures`, the errors worth a retry or a wait, and how long its finished rows stay, so the queue's code names no kind. `failures` is the retry budget, apart from `attempt`, the claim number that fences each ending. A wait the far end asked for, such as ypl's `Retry-After`, counts no failure, and neither does the hand-back a stopping worker makes of what it holds. The sweep takes back a claim that outlives its kind's lease, the deadline plus `CLAIM_MARGIN`, because its process died. Python cannot stop a thread, so a deadline holds by the handler's own timeouts, and a slow run is never ended from outside. A kind whose `JobKind` carries a `schedule` recurs: every worker ticks every few seconds, busy or idle, and queues its latest due occurrence. The unique index on `jobs.occurrence` admits it once, so no worker leads. The occurrence is named for its day on the person's calendar, so a zone change runs no day twice. A row in `job_kinds_paused` pauses a kind. autotasks and autofun recur on the person's clock (`life/api/daily_tasks.py`). Each runs `one_at_a_time`, and each keeps its finished rows as the scheduler page's history. `docs/scheduler.md` has the rest.

### What a Dependency Can Reach

`docs/dependency-reach.md` records what each wide-reaching dependency sees; a new one that receives user content, makes outbound requests or touches the host gets an entry there.
The Claude Code CLI that `claude-agent-sdk` starts inherits the API's whole environment, its secrets included, and that is accepted.
`options()` blanks `ANTHROPIC_API_KEY` and `ANTHROPIC_AUTH_TOKEN` on every call, because either outranks the subscription token inside Claude Code and usage must draw on the plan, never API credits.

**One driver, not two.** `psycopg` (3) is what the connection URL names (`postgresql+psycopg://`), so its errors are `psycopg.*`.

### Database Patterns

- SQLAlchemy 2.0 declarative base, `Mapped[type]` annotations
- **Session pattern decision tree** — `create_session(settings)` requires explicit settings (no default):

  | Context | Pattern | Why |
  | --- | --- | --- |
  | FastAPI routes | `Depends(get_sqlalchemy_session)` | DI wrapper calls `get_settings()` internally |
  | Queue handlers | The `session` the queue passes `run(session, job)` | The queue commits its writes with the row's `done` |
  | CLI / scripts | `create_session(get_settings())` | Caller owns the settings lookup |
  | Tests | Transactional fixtures (`test_settings`) | Session-scoped fixtures in `conftest.py` |

- Pydantic schemas: `*Create` (POST), base (GET), `*Update` (PATCH), `ConfigDict(from_attributes=True)`. Every `*Update` field may be omitted, written `T | None = None`. Every `*Update` also subclasses `PartialUpdate` (`schemas/partial_update.py`) and names its model in `updates = models.<Name>`. The base reads that model's NOT NULL columns, so an explicit null on one answers 422 naming the field rather than reaching the column as a 500, and a new column is covered with nothing listed.
- **Every write is audited in `life_audit_trail`** by a row trigger on each table, so no write path needs anything. A new table's migration writes no trigger: once a migration run reaches head, the models' opt-outs go into `life_audit_trail_tables` and `life_audit_trail_reconcile()` attaches each trigger. A secret column opts out with `info={'record_changes': False}`. `docs/life-audit-trail.md` has the rest.
- Migrations: Alembic (`life/alembic/`). A migration creates any schema it writes into, as `e1f2a3b4c5d6_add_coffee_tables` does, because nothing creates schemas ahead of alembic. pytest's session setup migrates its own database to head.
- **A revision ID comes from `alembic revision`, never by hand.** Many files carry a hand-written sliding sequence (`c8d9e0f1a2b3`, `d9e0f1a2b3c4`), and two branches continuing it from one head pick the same ID. Production, already at that ID, then skips the second migration. `docs/alembic.md` has the rest.

## Testing

**pytest starts its own Postgres.** Every session starts a private one with testcontainers (`PrivateServices` in `tests/environment.py`), on a port Docker picks, migrates it to head and truncates it; the reaper removes it when the session ends, however it ends. The API runs in-process, so pytest needs no stack, and `lifeops test run` and a bare `uv run pytest` behave alike. Any number of checkouts run pytest at once. An environment with no Docker daemon provides the server instead: `TEST_DATABASE_URL` replaces the container, and the session migrates and truncates the database it names. `tests/web/test_caddyfile_routes.py` still needs a daemon there, because it runs production's Caddyfile in a Caddy container. The database URL logs in as the server's superuser, which only creates the database's two roles: the owner, named for the database, and `<database>_app`. The session migrates and empties tables as the owner, through `as_owner`, and runs everything else as the app role, so a grant a migration forgot fails a test.

**The e2e suite runs inside the checkout's own test stack.** `lifeops test e2e [spec]` starts the stack if it is down and runs Playwright in its web container, whose image is Playwright's. The stack is a compose project named `life-test-<checkout directory>-<hash of its path>`, from `docker-compose.test.yml` alone. `ops/lib/test-project-name.sh` computes it from the whole path, because every fleet worker's checkout is a directory named `tree`. Compose scopes its containers (`<project>-api`), network and node_modules volume to it, and the API runs its own image (`life:<project>`). Its web and api ports publish on 127.0.0.1 at host ports Docker picks, so every worktree runs its own beside the others. `lifeops testing start` and `testing status` print them, with the project name. The page and the API share the web port's origin, through the Vite dev server's proxy. The browser runs inside because Chromium in the host's network namespace aborts in-flight requests whenever any container on the machine starts or stops (`ERR_NETWORK_CHANGED`). `playwright.config.ts` takes its `baseURL` from `LIFE_WEB_STACK_URL`, which `test e2e` sets to `http://127.0.0.1:5173`, the dev server beside the browser. Postgres publishes no port: `docker exec -it <project>-postgres psql -U postgres life` is the way in. `testing start` removes every `life-test-*` stack, image included, whose checkout no longer holds `.git`. `docs/testing/environment.md` has the rest.

**The stack's database is ephemeral** — its Postgres keeps its data on tmpfs, so every stop or recreate empties it. Every verb that brings the stack up (`testing start`, `testing restart`, `testing rebuild` with any flags, and `test e2e`'s cold start) ends by initializing the database. If the test DB is in a broken state, the fix is `testing stop` then `testing start` (fresh DB with migrations). Never manually manipulate the test database with psql, alembic stamps, or raw SQL. If the CLI can't recover the DB, that's a CLI bug to fix.

**Test `.venv` is an anonymous Docker volume (matches dev/prod)** (⚠️ MANDATORY): The api service in `docker-compose.test.yml` mounts `/app/.venv` as an anonymous volume (no `source:`), which Docker seeds from the image layer. Every `lifeops` `up` passes `--renew-anon-volumes`, because compose otherwise hands a recreated container its predecessor's volume and a rebuilt venv never runs. Commands are direct (`uvicorn`, `python -m …`) — **never** `uv run` at container startup. A named volume for `.venv` or the uv cache, combined with `uv run`, keeps stale venv state across rebuilds and leaves the API stuck in "health: starting" while uv resyncs at runtime. Do not reintroduce named volumes for `.venv` or the uv cache in test, dev, or CI compose files — that architectural invariant is what makes the three environments behave the same way.

**If test containers still misbehave — wipe first, investigate second**: Even with anonymous `.venv` volumes, Docker can keep stale state in other named volumes (notably `<project>-web-node-modules`). Partial-install state in that volume (e.g., npm install interrupted mid-run) produces `ENOTEMPTY: directory not empty` errors in a restart loop that — if it runs long enough — can crash `dockerd` itself. Use the CLI flag FIRST:

```bash
./ops/lifeops testing rebuild --all --volumes   # down --volumes + rebuild all + up + initialize the database
# or for dev:
./ops/lifeops dev rebuild --all --volumes
```

Fallback when the CLI is wedged or docker itself has crashed (restart-looping web container brought down the daemon). `./ops/lifeops testing status` prints the project name:

```bash
sudo systemctl restart docker
project=life-test-<directory>-<hash>
docker rm -f "$project-web" 2>/dev/null     # kill the loop before restart policy puts docker back in the same state
docker volume rm "$project-web-node-modules" 2>/dev/null
docker ps -a --filter "label=com.docker.compose.project=$project" -q | xargs -r docker rm -f
docker volume ls --filter "label=com.docker.compose.project=$project" -q | xargs -r docker volume rm
docker network ls --filter "label=com.docker.compose.project=$project" -q | xargs -r docker network rm
./ops/lifeops testing start
```

Do not edit the Dockerfile, compose files, or add entrypoint scripts to "fix" state problems. If fresh containers from a clean wipe still fail, THEN investigate.

**Bind mount + named volume overlap creates root-owned empty host dirs** (expected, not a bug): The web services mount `./web:/app` (bind) AND `web_*_node_modules:/app/node_modules` (named volume). Docker needs `./web/node_modules/` to exist on the host as a mount point — if it doesn't, the Docker daemon auto-creates it, which means `root:root` ownership. At runtime the named volume shadows it, so container writes go to the volume, NOT the host directory. Host-side `npm install` writes are therefore invisible to the container. Don't try to "fix" the ownership in compose — either accept the empty host dir, or `mkdir web/node_modules` as your user BEFORE bringing up containers if you need host-side node_modules for pre-commit typecheck.

**Python fixtures** (`tests/conftest.py`): Session-scoped (the private Postgres, table lifecycle, test users), module-scoped (`test_api`, `test_api_logged_in`, `test_api_logged_in_admin`), function-scoped (`*_function` suffix for isolation).

**Vue test layers**: `test:build` (TypeScript + Vite), `test:unit` (Vitest — store/composable tests *and* the `@pinia/testing` view integration tests; one script covers both layers), `test:e2e` (Playwright through the Vite dev server's origin, which `lifeops test e2e` runs inside the test stack). E2E tests ALWAYS run against test containers, never dev.

**Component integration tests** (`web/src/views/__tests__/`): Mount real Vue components with `createTestingPinia({ initialState, stubActions: true, createSpy: vi.fn })`. Verify rendering, conditional CSS classes, store action wiring, and modal props. Stub child components (modals, subnavs) and mock composables (`useNotifications`, `formatDate`).
`stubActions: true` stubs every function a setup store returns, pure helpers included, so a helper a view calls while rendering lives at module level and is imported.

**E2E smoke-only pattern**: E2E tests are trimmed to smoke-level — each page keeps: API check, page load, sidebar nav, one CRUD roundtrip. Interaction-heavy tests (edit modals, toggles, filters, search) live in component tests. An E2E file whose page has a component test names that test in a comment.

**E2E assertion style**: Never assert on exact notification/log text (e.g., `toContainText('Duration added')`). Messages change format frequently and couple tests to implementation details. Assert on generic keywords that verify intent: `'added'`, `'deleted'`, `'completed'`. Test behavior, not message formatting.

**E2E selectors — use `data-testid`**: Never couple tests to CSS class names or DOM structure. Use `data-testid` attributes on interactive elements and `page.getByTestId()` in tests. This decouples tests from styling changes. Naming convention: `{entity}-{element}` — e.g., `countdown-add-button`, `countdown-name-input`, `countdown-item`, `add-edit-modal`. The `data-testid` attributes ship to production (negligible cost, enables prod E2E if needed).

**Critical: Dev/Test vs Production Builds** — Dev and test use bind mounts (code from filesystem, not Docker image). Production uses `COPY . /app`. Docker build issues may NOT be caught in dev/test. CI builds both production images through reusable-workflows' `image-build.yml`, as `release.yml` does. Its `production-build` job then loads the API image, initializes a database from it, starts it on `deploy/app/api.yaml`'s command, and fails unless `/ready` answers 200.

**Test output files**: each checkout keeps its own, in `.test-reports/`. `lifeops test run`, which the pre-commit hook calls, writes `pytest-output.log` (terminal output) and `pytest-report.json` (whose `tests` array holds `nodeid`, `outcome` and `call.longrepr` per test). `lifeops test e2e` writes `playwright-report.json`, with traces and screenshots in `web/test-results/`, and Vitest writes `vitest-report.json`. When tests fail, read these instead of re-running.

**Web test container `node_modules`** — The test web container uses a **named Docker volume** (`web_test_node_modules`, named `<project>-web-node-modules`) for `node_modules`, not a bind mount. The container runs `npm install && npm run dev` on startup. When new npm packages are added to `package.json`, the running container won't have them — you must `testing stop` then `testing start` to trigger a fresh `npm install`. Symptoms: 500 errors on pages that import the new package, while other pages work fine. A new migration reaches pytest without a restart, because its session setup migrates its own database to head. The API container still needs step 1 of the escalation ladder to load changed models.

## Deployment

The Dockerfile is multi-stage (`base` → `development` | `testing` | `production`), so always pass `--target`; the production image runs non-root.
Production rolls out one pod at a time, after the migration Job, so the release still serving runs on the new schema until the rollout ends. Migrations must therefore be backward-compatible. `docs/database-migrations.md` lists the changes that take two releases, and a column's type is one of them: it changes through a new column, never in place. `varchar` to `text` is the exception, because that cast converts nothing.
Every path on life's hosts reaches the web container, whose Caddyfile sets the response headers. The dev and test stacks run no Traefik: `docker-compose.dev.yml` and `docker-compose.test.yml` each stand alone. `lifeops {dev,testing} docker [service]` prints the compose that each runs.

**`release.yml` publishes the app and the CLI from one push.** It builds `life` and `life-web` each through reusable-workflows' `image-build.yml`, tagged `sha-<7>` and `sha-<12>`. Beside it, `release` cuts the app's `vX.Y.Z` through go-semantic-release, with the major held at 0. When it cuts one, `publish-manifests` pushes `ghcr.io/datapointchris/life/manifests:<X.Y.Z>` for k3s's Flux to follow by semver. It signs both images and the manifests with cosign. A push that cuts no version publishes no manifests. A re-run on a released commit publishes that version again, because `app-version` reads the `v*` tag on the commit. The CLI keeps its own `cli/vX.Y.Z` stream through svu.
`deploy/` holds the kustomize paths that k3s applies: `migrate/` runs `alembic upgrade head` as a Job as the schema's owner, then `app/` rolls out `life-api` and `life-web`. `release/pin-manifests` pins each image by digest and labels the version, and validate's `kubernetes-manifests` hook builds each path and checks it with kubeconform and kube-linter. `life-api` keeps a read-only root, so whatever writes files writes under its home or `/tmp`, each an `emptyDir`. The Claude Code CLI writes under its home. life-api's memory request equals its limit: the workers' measured use, plus headroom for the Claude Code process each AI call starts. `deploy/app/api.yaml` gives the readings. A change to `--workers` or to what each worker loads moves that number.

## Never write the breaking-change trailer in a commit message

The `release` job's commit analyzer reads that trailer anywhere in a message, in either number, with or without a colon, in the subject or the body. It matches unanchored against the raw message, so no `.semrelrc` rule can stop it. It marks even a `fix:` commit as a major. `allow-initial-development-versions` in `release.yml` is the only thing that holds the app's major at 0 and cuts such a commit as a minor. The day that input drops, one such commit cuts the app's 1.0.0. The `no-major-release-marker` hook refuses a message that holds the marker.

**The ban covers a commit that merely discusses the trailer.** Name it some other way, such as "the breaking-change trailer" or "that marker", and never quote it.

`fleet how-to show reset-a-go-repo-that-crossed-a-major` prints the steps that undo an accidental major.

## Conventions

### `life` CLI — dev vs prod (data access)

The `life` CLI is the programmatic data surface. The installed binary is **not** repo-aware: it targets its config file's `api`, which is **production** (`https://life.ichrisbirch.com`, Authelia OIDC bearer token), regardless of the working directory. So `life tasks list` from inside this repo reads **prod**, not the local dev stack.

To read or write the **local dev** stack, call its one origin (the dev server's proxy adds the edge secret, so the request runs as the person with no token): `curl -s http://127.0.0.1:5173/api/v1/tasks`. Pass `--api http://127.0.0.1:5173` if you need `life` itself pointed at dev.

### Always "Cooking Technique", never the bare word "technique"

`CookingTechnique`, `cooking_technique`, `cooking-techniques` — the full noun at every layer, in the model, the route, the URL and the prose. The bare word is too generic: "technique" alone reads as a name for anything.

Cooking techniques are part of the Recipes domain and not a separate entity, so the code lives inside the recipes files at every layer — `models/recipe.py` holds the model, and the routes hang under `/recipes/` in `api/endpoints/recipes.py`.

### Must Follow

- **Container code-change escalation ladder** (⚠️ MANDATORY): When edits aren't taking effect in running containers — new/renamed API routes, new dependencies, migrations, schema changes, Vue package.json changes, Python imports — follow THIS sequence in order. Do NOT skip steps. Do NOT substitute manual `docker` subcommands for these CLI steps:
  1. **`./ops/lifeops testing stop && ./ops/lifeops testing start`** (~30s). Fixes most issues — accumulated DB state, FastAPI not having re-registered routes, stale module imports. Test containers are ephemeral and should be killed freely.
  2. **`./ops/lifeops testing rebuild --volumes`** (~60–90s). Use if step 1 didn't resolve it. Fixes stale `.venv` contents, dependency changes (pyproject.toml additions), anonymous-volume staleness, ENOTEMPTY errors, vue node_modules corruption.
  3. **ONLY NOW** reach for `docker logs`, `docker inspect`, `docker exec`, `docker restart`, or any manual docker subcommand. Fresh containers from step 2 still failing is a real bug; containers that haven't been through steps 1–2 aren't.

  The same ladder applies to dev via `./ops/lifeops dev stop && start` then `./ops/lifeops dev rebuild --volumes`. Doing `docker logs` / `docker exec` / `docker restart` BEFORE exhausting steps 1–2 is the single biggest time-waster in this workflow. If you catch yourself about to type `docker ` anything, STOP and check: have both steps 1 and 2 run since the code edit? If not, do them first.

  Ten manual docker subcommands — `exec`, `restart`, `logs`, `images`, `image inspect`, `run --rm`, `volume ls`, `inspect --format` and a `sudo ls` on a volume path — once failed to diagnose what step 2 with `--volumes` then fixed in 90 seconds. Each one feels like progress and all of it is archaeology. The tell that it has gone wrong is proposing a workaround rather than an escalation: baking the venv into the image is a workaround, and the ladder is the escalation.
- **Pre-commit config is generated.** `.pre-commit-config.yaml` and `.github/workflows/validate.yml` carry a `# forge-toolchain:` stamp; hand edits belong in a `# > custom:` block, which regeneration preserves. Each `vue-` hook triggers on its own `files` pattern there, and the patterns differ.
- **Pre-commit "files were modified" failures**: pre-commit fails whichever hook changed a tracked file, so the hook it names is the one that wrote. `devstats capture` writes only gitignored output. It runs every tool itself, because capture exists to keep each tool's structured result, and parsing pre-commit's summary instead was tried and could not. A slow capture is fixed in the slow runner, never by dropping it from the capture list. Every runner in `stats/hooks/` measures without writing: a check flag where the tool has one, and otherwise the tool runs on scratch copies of the staged files (`stats/hooks/_scratch_copies.py`). So a new capture runner whose tool rewrites files takes one of the two. The usual writers are `generate-fixture-diagrams` regenerating SVGs (triggered by `tests/conftest.py` or `mkdocs_plugins/diagrams/` changes) and `ruff-check` auto-fixing code. Stage what they wrote with `git add` and retry.
- **A time column is one of three kinds, and the kind decides the type**: pick before writing the column, because all three are spelled `datetime` in Python and only one of them should be.
  1. **A moment that happened** — a completion, a login, a row appearing. `DateTime(timezone=True)`, written as `datetime.now(UTC)`, `server_default=func.now()`, or `pendulum.now()`. Never bare `datetime.now()`: naive is interpreted using Postgres's session `TimeZone`, so it is correct only while every container happens to run UTC. The three accepted forms all carry an offset, which is the property that matters; `pendulum.now()` carries the machine's zone rather than UTC and is correct for the same reason. Its request field is `AwareDatetime`, which refuses a reading with no offset.
  2. **A calendar day** — a purchase date, a day a habit was done, a due date. `Date`. Not a timestamp: a `YYYY-MM-DD` arriving as a timestamp becomes midnight UTC, and every reader west of UTC then renders the day before. Its request field is `date`.
  3. **A future local wall clock** — an event at a venue. Naive `DateTime(timezone=False)` plus a `Text` column holding the IANA zone name, and every reader resolves the pair before comparing it against anything. Storing an instant is wrong here, because a tzdata change moves it and because 19:00 at the venue is 19:00 for every reader. `events.date` plus `events.timezone` is the one pair, and `useWallClock` / `api.EventInstant` are the resolvers every reader goes through. Its request fields are `WallClock` and `IanaZone` (`life/schemas/wall_clock.py`, `life/iana_zone.py`).

  `test_time_fields_match_their_columns.py` walks every `*Create` and `*Update` against its model and fails on a field of the wrong kind, and on a naive column other than `events.date`.
- **Which day an instant falls on is read in the user's zone, never in UTC or the container's.** The user's zone is the `timezone` preference, which the web app fills from the browser for a user with none; `User.calendar_zone` answers UTC only before that.
  - **API**: a read bounded by time takes `since` and `until` through `TimeWindowQuery` (`api/time_window.py`). Each is an RFC 3339 instant with an offset, and a value with none is a 422. The window is half-open: `since` is inside it and `until` is the first instant past it. The client turns a span or a day into an instant, so the API reads neither. `apply_time_window` compares instants directly on a timestamp column. On a `Date` column it keeps a day whose span overlaps the window, read in `RequestZone` (`api/request_zone.py`) — the `timezone` query parameter when the caller sends one, else `User.calendar_zone`. It raises `TypeError` there when the zone is `None`.
  - **Vue**: every instant is shown in `displayZone()`, and "today" is read there. Day arithmetic goes through `calendarDay.ts`, and the shared date filters are `dateFilters.ts`, which turn a named window into instants with `dayStart` in the same zone.
  - **CLI**: days are read on the machine's calendar (`localDay`), the way `git log` and `date` read them. `--since` and `--until` resolve to instants in `window.go`, and `LocalZoneName()` goes out beside a window on a `Date` column.
  - **Daily tasks**: the person's preference, read by the queue's tick, described in `docs/scheduler.md`.
- **A wall clock is resolved before it is compared, and printed without resolving.** The reading is what goes on the page, with the zone named beside it — converting it into the reader's zone moves the number and says nothing about where the event is. Sorting, "has it happened", and "how long until" all need the instant, so they resolve first. Comparing the readings puts a 09:00 in Tokyo after an 08:00 in New York, thirteen hours backwards.
- **A day never travels as a `datetime`.** The Vue side holds a day as a `YYYY-MM-DD` key. A value with no offset is a reading, which `formatDate` and `dayKeyOf` print as written; one carrying an offset is an instant, and moves into the display zone. If a day-shaped value comes back with a `Z`, the column is the wrong type.
- **The Go CLI decodes a day as a `string`, never a `time.Time`.** `time.Time`'s JSON decode requires RFC3339 and rejects a bare day, and `client.go` decodes a whole slice in one call — so one dated row fails the entire command. `api.Countdown.DueDate` is the shape to copy.
- **Each compose set is one file.** No set layers one file over another, so no list merges across files. `tests/compose-build-tags.bats` resolves every compose set. It fails on a build tagged outside `life`, and on a compose file that no set names.

### Styling & Design Cohesion

**The site keeps its personality.** It is a personal site, so distinctive styling outranks a clean,
generic look: the 3D box shadows, the dark teal palette, the monospace font. A migration keeps the
existing SCSS classes, a design review sharpens the character rather than normalizing it, and a new
component speaks the same shadow vocabulary. Rough but interesting beats the templated look of a
generated frontend.

**Global over scoped**: visual styling comes from the shared SCSS in `web/src/assets/sass/`; a scoped `<style>` block handles layout only (flexbox, grid, spacing).

**Neumorphic shadow variables** (`layout/_grid.scss`): `--shadow-card` is raised, `--shadow-card-active` is sunken, and `--shadow-card-hover` / `--shadow-card-hover-active` are the hover states. Buttons take `--shadow-button`, `--shadow-button-hover` and `--shadow-button-active` (`components/_buttons.scss`).
A highlight is `--clr-shadow-highlight-*` (`abstracts/_colors.scss`), derived from `--clr-primary` in
OKLCH, because a neutral gray highlight on a saturated surface reads as its complement. `/admin/design`
(`AdminDesignView.vue`) renders every shadow state, so a shadow token is tuned there by eye.

**The look is declared once, in `web/src/composables/themes.json`**: each theme, each color role's
OKLCH formula, the default preferences, the touch target and the fonts. `useTheme.ts` reads it, the
stylesheet generates its color variables, `$touch-target` and `@font-face` rules from it through
`web/sass-json-importer.ts`, and the API checks `theme_color` and `font_family` against its ids. A
view that previews a role's color calls `roleColor` in `useTheme.ts` rather than writing the formula. A font is an
entry in `fonts` in `themes.json` and its files in `web/public/fonts/`: a WOFF2 for the web, unless
Google serves it, and a TTF or OTF for the phone, because iOS registers no WOFF2. Each file's license
sits in `web/public/fonts/LICENSES/`. `docs/vue-frontend.md` § "Themes" gives the file's shape.

**Shape variables** (`abstracts/_shape.scss`): the `--radius-*` scale, the `--border-card`, `--border-input` and `--border-subnav` roles, and the `--transition-*` durations. A corner takes a step of the scale, never a literal.

**Shared mixins** (`components/`): `data-table`, `card-row` and `list-item` define the full visual pattern; a consumer includes one at entity level and sets only `grid-template-columns`. `action-button` takes `$button-size` and derives every other proportion, so never override proportions per caller.

**Empty states**: every `{block}__empty` is exactly `color: var(--clr-gray-500); font-style: italic`, with layout inherited from its container.

**Design-style-switch readiness** (⚠️ MANDATORY): The site is being built toward a future design style switcher (neumorphic / jagged / bubbly / etc.) that changes shape, shadow, and border properties site-wide — the same way the color theme switcher changes all colors today. To keep this feasible:

- **NEVER** hardcode `box-shadow`, `border-radius`, or button shapes in scoped `<style>` blocks. Always reference the CSS variable (`--shadow-card`, `--border-radius`, etc.).
- **NEVER** hardcode chart colors, grid colors, or text colors in Chart.js config. Use `getThemeColors()` / `paletteColors()` from `useStatsCharts` composable, which reads live CSS custom properties.
- All visual effects must flow through CSS variables defined in the SCSS abstracts layer. Scoped styles handle **layout only** (flexbox, grid, gaps, padding).
- When the switcher is built, it will toggle a `data-design` attribute on `<html>` and swap variable sets. Components that follow these rules will just work.

**Stats pages** use the shared kit in `web/src/components/stats/` and `web/src/composables/useStatsCharts.ts`, whose chart colors derive from the active theme's CSS custom properties.

### Component Architecture — Consistency Over Convenience

**Every reusable pattern gets a wrapper per entity**: every entity using `AddEditModal` gets its own wrapper (`AddEditTaskModal`, `AddEditCountdownModal`) holding its form markup, state and validation, whatever the form's size.
Either every page follows a pattern or none does; there is no rule-of-thumb threshold for components, composables or shared SCSS.

### Adding a New API Endpoint (⚠️ MANDATORY checklist)

Every new API endpoint group **must** include a seeder script. No exceptions.

1. Create SQLAlchemy model + Alembic migration
2. Create Pydantic schemas (Create, response, Update)
3. Create FastAPI router in `life/api/endpoints/`
4. Register router in `life/api/main.py`
5. **Create seeder in `scripts/seed/seeders/<name>.py`** — implements `seed(session, scale)` and `clear(session)`, returns `SeedResult`
6. **Register seeder in `scripts/seed/seeders/__init__.py`** — add to import list and `SEED_ORDER` (after its FK dependencies)
7. Create test data in `tests/test_data/<name>.py` + register in `tests/test_data/__init__.py`
8. Write API endpoint tests in `tests/life/api/endpoints/test_<name>.py`
9. **A read answering with a list takes `RowLimit` and `apply_row_limit`** from
   `life/services/row_limit.py` — `CappedRowLimit` where the subject grows
   without end and a number is the right default. Declaring `limit: int | None`
   by hand loses the floor, so a negative reaches SQL as `LIMIT -1`, and a falsy
   test answers `limit=0` with the whole collection. Both are invisible in the
   response. `test_every_read_that_takes_a_limit_declares_the_shared_one` walks
   the routes and fails on either, and adding the endpoint to `LIMITED_READS` in
   the same file is what gets it the five behavioral cases.
10. **A handler or dependency is `def` unless it awaits something.** FastAPI runs
   an `async def` one on the event loop and a `def` one in its threadpool. The
   session and every outbound fetch are
   synchronous, so an `async def` handler calling them holds every other request
   in the worker until they return. One that must await the assistant passes each
   fetch to `run_in_threadpool`. Its session queries stay on the loop, because each
   takes milliseconds beside the assistant call.
   `test_blocking_calls_stay_off_the_event_loop.py` fails on an async handler or
   dependency that awaits nothing, and on an async function that calls a known
   outbound fetcher by name. Its held-call cases fail when a slow call on a route
   `HELD_CALLS` names keeps `/health` waiting, which is the only check that sees
   a handler that awaits and then blocks.
11. **Run `task api-spec-write` and commit `openapi.json`.** The phone app's
   client is generated from that file. CI's `OpenAPI document` job fails where
   the file is stale. forge's `openapi-breaking` hook fails where oasdiff reads
   a breaking change against the base, at each commit and in CI's hooks job.
   Each installed app keeps calling the routes that it was built to call.

### Adding a Vue Page

A page is a Pinia store (`createLogger`, `ApiError`, `error: ref<ApiError | null>`), a `<script setup>` view that fetches in `onMounted` and reports through `useNotifications()`, a lazy-loaded route in `web/src/router.ts`, and an entry in `components/sidebarLinks.ts`.
A layout that differs on a phone switches at `@include breakpoints.phone` in SCSS and `usePhoneViewport()` in script, which read one width.
Unit tests mock the API with `vi.mock`; E2E drives the test stack's one origin, where the page calls `/api/v1` through the dev server's proxy as production's page calls it through Caddy.

### Logging

Python logs through structlog into the stdlib root logger, which writes to stderr alone.
The container runtime keeps that output. In production the cluster's log collector reads it from there.
`LOG_FORMAT` (`console`/`json`), `LOG_LEVEL` and `LIFE_LOG_COLORS` configure the logger.
A request's `request_id` is its trace ID, echoed as `X-Request-ID`, and every line written inside a span carries `trace_id` and `span_id`.
The API starts under `opentelemetry-instrument` in production and dev, which loads `life/opentelemetry_distro.py` through this package's entry points. A process with no `OTEL_EXPORTER_OTLP_ENDPOINT` instruments nothing and exports nothing. `docs/logging-configuration.md` § "Traces" has the variables.
Dev sends to its own `otel-collector` service, which prints each span in its log, or forwards where `LIFE_OTEL_FORWARD_ENDPOINT` names. `docs/logging-configuration.md` § "The dev stack's Collector" has the rest.
Vue logs through consola via `createLogger('ModuleName')`, in structlog's key=value shape. `web/src/utils/telemetry.ts` traces each navigation and API request as `life-vue`, sends a `traceparent` on every request, and posts spans and log records only where the build set `VITE_OTEL_ENDPOINT`. `docs/logging-configuration.md` § "The browser's traces" has the trace's shape.
`./ops/lifeops {dev,testing} logs [service]` reads a running environment's logs.

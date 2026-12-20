# Project Layout

## Overview

Life is a monorepo with a multi-service architecture: FastAPI backend (API), Vue 3 frontend, and APScheduler service.

## Directory Structure

```text
life/
├── life/              # Python application code
│   ├── api/                  # FastAPI backend (endpoints, middleware, auth)
│   ├── app/                  # static assets served by the backend
│   ├── scheduler/            # APScheduler background jobs
│   ├── models/               # SQLAlchemy ORM models (shared)
│   ├── schemas/              # Pydantic schemas (shared)
│   ├── database/             # Database session management
│   ├── alembic/              # Database migrations
│   └── config.py             # Centralized settings
├── web/                 # Vue 3 frontend (TypeScript, Vite)
│   ├── src/
│   │   ├── api/              # Axios client, ApiError, type interfaces
│   │   ├── assets/sass/      # SCSS (ITCSS architecture)
│   │   ├── components/       # Reusable Vue components
│   │   ├── composables/      # Vue composables
│   │   ├── stores/           # Pinia stores (state management)
│   │   ├── utils/            # consola logger, helpers
│   │   ├── views/            # Page-level view components
│   │   └── router.ts         # Vue Router configuration
│   ├── e2e/                  # Playwright E2E tests
│   ├── package.json          # npm dependencies and scripts
│   └── vite.config.ts        # Vite build configuration
├── tests/                    # Python test suite
│   ├── conftest.py           # Pytest fixtures (session/module/function scoped)
│   ├── factories/            # factory_boy factories for per-test objects
│   ├── life/          # Tests mirror source structure
│   └── test_data/            # Fixed BASE_DATA model instances per dataset
├── deploy-containers/        # Docker deployment configs
│   └── traefik/              # Traefik reverse proxy
│       ├── certs/            # SSL certificates (mkcert for dev)
│       ├── dynamic/          # Dynamic config (CORS, auth, security)
│       └── scripts/          # Certificate management
├── docs/                     # MkDocs documentation
├── scripts/                  # Utility scripts (backup, restore)
├── ops/                      # `lifeops` bash ops/deploy tool (dev/test/docker/routing/ssl)
├── cli/                      # `life` Go resource CLI — REST client over the API
├── docker-compose.yml        # Production config
├── docker-compose.dev.yml    # Development overrides (incl. Vue + path routing)
├── docker-compose.test.yml   # Testing overrides
├── Dockerfile                # Multi-stage build (Python services)
├── pyproject.toml            # Python dependencies (uv)
└── .pre-commit-config.yaml   # Quality gates (Python + Vue hooks)
```

## Environment Files

| File | Purpose |
| --- | --- |
| `.env` | Environment variables (from `.env.example` for dev, SOPS-decrypted for prod) |
| `secrets/secrets.prod.enc.env` | Production secrets (SOPS + age encrypted) |
| `tests/testing.env` | Every test run's configuration, committed in plain text because none of it is secret |

## Configuration

Centralized in `life/config.py` with nested Pydantic settings classes. Environment detection via `ENVIRONMENT` variable (`development`, `testing`, `production`).

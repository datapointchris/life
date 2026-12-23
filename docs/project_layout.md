# Project Layout

## Overview

Life is a monorepo with a multi-service architecture: a FastAPI backend (API), whose job queue runs the daily tasks, and a Vue 3 frontend.

## Directory Structure

```text
life/
├── life/              # Python application code
│   ├── api/                  # FastAPI backend (endpoints, middleware, auth)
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
├── deploy/                   # Kubernetes manifests: the migration Job, then the app
├── otel-collector/           # The dev stack's Collector config
├── docs/                     # MkDocs documentation
├── scripts/                  # Database seeders, pre-commit validators and one-off scripts
├── ops/                      # `lifeops` bash ops tool (dev/testing/stats)
├── cli/                      # `life` Go resource CLI — REST client over the API
├── docker-compose.dev.yml    # Development stack, on one origin
├── docker-compose.test.yml   # Each checkout's test stack
├── Dockerfile                # Multi-stage build (Python services)
├── pyproject.toml            # Python dependencies (uv)
└── .pre-commit-config.yaml   # Quality gates (Python + Vue hooks)
```

## Environment Files

| File | Purpose |
| --- | --- |
| `.env` | Dev's environment variables, from `.env.example` |
| `tests/testing.env` | Every test run's configuration, committed in plain text because none of it is secret |

## Configuration

Centralized in `life/config.py` with one plain Python settings class per area. Most of their values are read from the environment. Environment detection via `LIFE_ENVIRONMENT` variable (`development`, `testing`, `production`).

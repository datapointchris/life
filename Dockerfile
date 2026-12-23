# Base stage with common system dependencies and UV setup
FROM ghcr.io/astral-sh/uv:python3.14-trixie-slim AS base

# UV optimization settings
ENV UV_COMPILE_BYTECODE=1 UV_LINK_MODE=copy UV_PYTHON_DOWNLOADS=0

# Install system dependencies needed for all environments
# PostgreSQL 16 client from official repo (Debian 13 only has v17)
RUN apt-get update && apt-get install -y --no-install-recommends \
    build-essential \
    libpq-dev \
    libpq5 \
    curl \
    ca-certificates \
    gnupg \
    && curl -fsSL https://www.postgresql.org/media/keys/ACCC4CF8.asc | gpg --dearmor -o /usr/share/keyrings/postgresql-keyring.gpg \
    && echo "deb [signed-by=/usr/share/keyrings/postgresql-keyring.gpg] http://apt.postgresql.org/pub/repos/apt trixie-pgdg main" > /etc/apt/sources.list.d/pgdg.list \
    && apt-get update \
    && apt-get install -y --no-install-recommends postgresql-client-16 \
    && rm -rf /var/lib/apt/lists/* \
    && apt-get clean

WORKDIR /app

# Development stage - includes all dependencies (dev + test + production)
# Runs as root because Compose bind-mounts the source, which a host user owns
FROM base AS development

# Install all dependencies using UV cache mounts
RUN --mount=type=cache,target=/root/.cache/uv \
    --mount=type=bind,source=uv.lock,target=uv.lock \
    --mount=type=bind,source=pyproject.toml,target=pyproject.toml \
    uv sync --locked --no-install-project

# Copy source code and install project
COPY . /app
RUN --mount=type=cache,target=/root/.cache/uv \
    uv sync --locked

ENV PYTHONUNBUFFERED=1 \
    PYTHONDONTWRITEBYTECODE=1 \
    PATH="/app/.venv/bin:$PATH"

# Testing stage - production dependencies + test dependencies only
# Runs as root because Compose bind-mounts the source, which a host user owns
FROM base AS testing

# Install production + test dependencies only
RUN --mount=type=cache,target=/root/.cache/uv \
    --mount=type=bind,source=uv.lock,target=uv.lock \
    --mount=type=bind,source=pyproject.toml,target=pyproject.toml \
    uv sync --locked --no-install-project --no-dev --group test

# Copy source code and install project
COPY . /app
RUN --mount=type=cache,target=/root/.cache/uv \
    uv sync --locked --no-dev --group test

ENV PYTHONUNBUFFERED=1 \
    PYTHONDONTWRITEBYTECODE=1 \
    PATH="/app/.venv/bin:$PATH"

# Production builder - production dependencies only
FROM base AS production-builder

# Install production dependencies only
RUN --mount=type=cache,target=/root/.cache/uv \
    --mount=type=bind,source=uv.lock,target=uv.lock \
    --mount=type=bind,source=pyproject.toml,target=pyproject.toml \
    uv sync --locked --no-install-project --no-dev

COPY . /app
RUN --mount=type=cache,target=/root/.cache/uv \
    uv sync --locked --no-dev

# Final production stage - minimal runtime image
FROM python:3.14-slim-trixie AS production

# Install only runtime system dependencies
# PostgreSQL 16 client from official repo (Debian 13 only has v17)
# The upgrade moves every package the base image carries to Debian's current
# security release, because the base tag is rebuilt less often than Debian
# ships fixes. The app runs from /app/.venv, which uv builds, so the base
# image's own pip is removed: nothing here runs it, and it carries a vendored
# setuptools of its own.
RUN apt-get update && apt-get upgrade -y \
    && apt-get install -y --no-install-recommends \
    ca-certificates \
    libpq5 \
    curl \
    gnupg \
    && curl -fsSL https://www.postgresql.org/media/keys/ACCC4CF8.asc | gpg --dearmor -o /usr/share/keyrings/postgresql-keyring.gpg \
    && echo "deb [signed-by=/usr/share/keyrings/postgresql-keyring.gpg] http://apt.postgresql.org/pub/repos/apt trixie-pgdg main" > /etc/apt/sources.list.d/pgdg.list \
    && apt-get update \
    && apt-get install -y --no-install-recommends postgresql-client-16 \
    && rm -rf /var/lib/apt/lists/* \
    && apt-get clean \
    && python -m pip uninstall --yes pip

# A uid no other app uses, so files it writes on a host or a k3s volume read as
# ichrisbirch's, never as a person's. Its host declares the same account by
# name, and a host cannot rename an account in place, so both keep this one.
RUN groupadd --system --gid 10300 ichrisbirch && \
    useradd --system --uid 10300 --gid ichrisbirch --shell /usr/sbin/nologin --create-home ichrisbirch

# Copy the application and virtual environment from builder
COPY --from=production-builder --chown=ichrisbirch:ichrisbirch /app /app

USER 10300:10300
WORKDIR /app

ENV PYTHONUNBUFFERED=1 \
    PYTHONDONTWRITEBYTECODE=1 \
    PATH="/app/.venv/bin:$PATH"

# Left to its defaults, glibc keeps what each of the threadpool's request
# threads frees, and resident memory climbs to the container's limit. Two
# arenas, and every buffer of 128 KiB or more mapped on its own, keep it level.
ENV MALLOC_ARENA_MAX=2 \
    MALLOC_MMAP_THRESHOLD_=131072

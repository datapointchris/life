# Docker Configuration Troubleshooting

This document covers common Docker-related issues encountered during development and deployment of the Life project, including build failures, networking problems, and container orchestration issues.

## Multi-Stage Build Issues

### Missing Executables in Container Stages

**Problem:** Files copied from previous stages don't work or are missing.

**Symptoms:**

- `/app/.venv/bin/pytest: No such file or directory`
- Commands work in builder stage but fail in runtime stage
- Broken symlinks after `COPY --from=builder`

**Root Cause:** A virtualenv records absolute paths, and `uv sync` writes them
against the directory it ran in. A `COPY --from=` landing the tree somewhere
else leaves every console script pointing at a path that no longer exists.

The root `Dockerfile` builds at `/app` in every stage, and `production` copies
`/app` wholesale out of `production-builder`, in its
`COPY --from=production-builder` line. Both sides of that line are `/app`, so
the paths inside `.venv` stay correct. Changing either one without the other is
what breaks this.

**Prevention:**

- Build one stage at a time: `docker build --target development .`
- Check an executable resolves: `docker run --rm <image> which pytest`
- Keep `WORKDIR` identical across any stage that copies a virtualenv

## Container Networking Issues

### Service Communication Failures

**Problem:** Services can't communicate with each other in Docker Compose.

**Symptoms:**

- `Connection refused` errors between services
- Services start but can't reach database/API
- Works locally but fails in containers

**Common Causes:**

1. **Wrong hostname:** Using `localhost` instead of service name
1. **Port mapping confusion:** Mixing internal and external ports
1. **Network isolation:** Services on different networks

**Resolution:**

```yaml
# docker-compose.dev.yml
services:
  api:
    environment:
      # Use service name 'postgres', not 'localhost'
      - POSTGRES_HOST=postgres
    networks:
      - app-network

  postgres:
    networks:
      - app-network

networks:
  app-network:
    driver: bridge
```

**Debugging Steps:**

```bash
# Check that the service name resolves
docker exec life-dev-api getent hosts postgres

# Verify environment variables
docker exec life-dev-api env | grep POSTGRES

# Check that Postgres accepts connections
docker exec life-dev-api pg_isready -h postgres -p 5432
```

### Containers on Newer Networks Have No Internet (Dual iptables Backends)

**Problem:** Containers on one Docker network can reach their gateway but NOT the internet (ping `1.1.1.1` times out, `wget https://registry.npmjs.org` hangs). Containers on OTHER Docker networks on the same host work fine. DNS resolves correctly.

**Symptoms specific to this repo:** a test stack's `<project>-web` can't finish `npm install` (times out fetching packages) while `life-dev-web` works. Every checkout's stack creates its own networks, so a new worktree is the usual place to meet this. Testing containers show "health: starting" indefinitely.

**Cause (Arch Linux and similar):** The Linux kernel can have BOTH netfilter backends loaded simultaneously — `nftables` (modern) and `xt_tables` (legacy). Both evaluate packets at each netfilter hook. Docker writes MASQUERADE and FORWARD rules to its currently-configured backend (usually nft on modern systems), but if orphan rules exist in the OTHER backend referencing dead bridge IDs, they can drop traffic for newer Docker networks before nft's rules can NAT them.

How orphans appear: if Docker was ever briefly using `iptables-legacy` (an older install, a kernel update that temporarily broke `ip_tables` module loading, a failed daemon start), it wrote rules to legacy. When Docker switches to nft, it stops maintaining the legacy rules. Legacy rules persist until manually flushed, and the legacy kernel modules stay loaded for the session.

**Diagnostic:**

```bash
# Current backend — on Arch this should say iptables (nft-backed)
docker info | grep -i firewall

# Check both rule sets — stale bridge IDs in legacy are the signal
sudo iptables -t nat -L POSTROUTING -n -v        # Docker's current backend
sudo iptables-legacy -t nat -L POSTROUTING -n -v # orphan rules from prior backend

# Confirm legacy modules are loaded (can't evaluate legacy rules without them)
lsmod | grep -E "^(iptable|ip_tables)"

# Compare bridge IDs with actual Docker networks
docker network ls --no-trunc --format '{{.ID}} {{.Name}}'
```

**Recovery:**

```bash
sudo iptables-legacy -F
sudo iptables-legacy -t nat -F
sudo iptables-legacy -X
sudo iptables-legacy -t nat -X
sudo systemctl restart docker
./ops/lifeops testing rebuild --all --volumes
```

**Permanent prevention:** blacklist the legacy kernel modules so they never reload:

```bash
sudo tee /etc/modprobe.d/disable-iptables-legacy.conf <<'EOF'
blacklist iptable_filter
blacklist iptable_nat
blacklist iptable_raw
blacklist ip_tables
EOF
```

A reboot will ensure only `nftables` modules load.

## Build Context and Performance

### Large Build Contexts

**Problem:** Docker builds are slow due to large context.

**Symptoms:**

- `Sending build context to Docker daemon` takes minutes
- Builds timeout or run out of space
- Unnecessary files in containers

**Resolution:**

Create comprehensive `.dockerignore`:

```dockerignore
# Version control
.git/
.gitignore

# Python
__pycache__/
*.pyc
.pytest_cache/

# Development
.vscode/
*.log
node_modules/

# Documentation
docs/
*.md

# CI/CD
.github/

# Local development
.env.local
docker-compose.override.yml
```

**Performance Tips:**

- Put frequently changing files (source code) after stable dependencies
- Use multi-stage builds to separate build dependencies from runtime
- Cache dependency installation layers

### Layer Caching Issues

**Problem:** Dependencies reinstall on every build despite no changes.

**Common Mistake:**

```dockerfile
# Bad: Any file change invalidates dependency cache
COPY . .
RUN uv sync --frozen
```

**Correct Approach:**

```dockerfile
# Good: Cache dependencies separately
COPY pyproject.toml uv.lock ./
RUN uv sync --frozen --no-dev

# Source code in separate layer
COPY . .
RUN uv sync --frozen --group dev
```

## Environment Variable Management

### Missing Environment Variables

**Problem:** Services fail to start with configuration errors.

**Symptoms:**

- Services exit immediately after starting
- "Environment variable not set" errors
- Database connection failures

**Resolution:**

1. **Use environment files:**

```yaml
# docker-compose.dev.yml
services:
  api:
    env_file:
      - .env
      - .env.local  # Optional overrides
```

1. **Provide defaults:**

```yaml
services:
  api:
    environment:
      - POSTGRES_DB=${POSTGRES_DB:-life}
      - DEBUG=${DEBUG:-false}
```

1. **Validate environment:**

```python
# In your application startup
from life.config import get_settings

# Let it fail fast if misconfigured
settings = get_settings()
assert settings.postgres.host, "POSTGRES_HOST must be set"
```

## Volume and Persistence Issues

### Database Data Loss

**Problem:** Database data disappears when containers restart.

**Cause:** No persistent volume configured for database.

**Resolution:**

```yaml
services:
  postgres:
    volumes:
      - postgres_data:/var/lib/postgresql/data

volumes:
  postgres_data:
    driver: local
```

### File Permission Problems

**Problem:** Files created in containers have wrong ownership.

**Symptoms:**

- Permission denied when accessing files from host
- Files owned by root instead of user
- Build failures due to permission issues

**Resolution:**

```dockerfile
# Match host user ID in development
ARG UID=1000
ARG GID=1000
RUN groupadd -g $GID appgroup && \
    useradd -u $UID -g $GID -m appuser
USER appuser
```

Or in docker compose for development:

```yaml
services:
  api:
    user: "${UID:-1000}:${GID:-1000}"
```

### Root-Owned `node_modules/` on the Host (Expected, Not a Bug)

**Problem:** `./web/node_modules/` exists on the host as an empty directory owned by `root:root`, and you can't `npm install` into it as your user.

**Cause:** The Vue services mount `./web:/app` (bind mount) AND `web_*_node_modules:/app/node_modules` (named volume) on top of it. For Docker to satisfy both mounts, the mount point `./web/node_modules/` must exist on the host side of the bind mount. If it doesn't, the Docker daemon auto-creates it — and because the daemon runs as root, that directory inherits root ownership. At runtime, the named volume shadows it, so container writes go to the volume, not the host directory. This is documented Docker behavior, not a bug in the project.

**Consequences:**

- Host-side `npm install` writes go to an empty, shadowed directory (invisible to the container)
- Pre-commit hooks that run `npm` on the host fail with EACCES unless the directory is pre-created by your user
- `git clean -fdx web/` requires sudo

**Resolution (pick based on goal):**

- **Accept the artifact** — if you only ever npm-install inside the container, nothing is broken. Leave the root-owned empty dir alone.
- **Pre-create as your user** — before starting containers, run `mkdir web/node_modules` so Docker finds it existing. Your host's node_modules content will seed the named volume on the next `down --volumes` + `up`, which may or may not be what you want.
- **Never edit compose files to "fix" the ownership** — there is no compose-level fix for this. The root-owned directory is a consequence of Docker's mount-point creation logic running as root.

### Container Crash Loop That Crashes `dockerd`

**Problem:** A container whose restart policy has no retry limit hits a deterministic error (e.g., npm install ENOTEMPTY from partial volume state), restart policy keeps retrying, eventually the daemon dies. `sudo systemctl status docker` may show `inactive (dead)` with `Job: ####` queued.

**Why it's self-inflicted:** Each restart involves creating and tearing down network namespaces, veth pairs, iptables rules, and DNS entries. At ~1 restart/second for extended periods, this can exhaust file descriptors, trigger kernel locking contention, or otherwise destabilize `dockerd`.

**Observed case (2026-04-16):** Vue test container stuck on `ENOTEMPTY: directory not empty, rename '/app/node_modules/data-urls' -> '/app/node_modules/.data-urls-CbOQj4xY'` — a partial npm install left `.data-urls-CbOQj4xY` temp directory non-empty, subsequent installs couldn't rename on top of it. `restartCount` climbed past 11 before dockerd died.

**Recovery:**

```bash
# 1. Bring docker back
sudo systemctl reset-failed docker.service docker.socket
sudo systemctl start docker

# 2. IMMEDIATELY kill the looping container (before restart policy puts docker back in the same loop)
project=life-test-<directory>-<hash>   # ./ops/lifeops testing status prints it
docker rm -f "$project-web" 2>/dev/null
docker volume rm "$project-web-node-modules" 2>/dev/null

# 3. Clean rebuild
./ops/lifeops testing rebuild --all --volumes
```

**Prevention:** Every dev and test service uses `restart: on-failure:3`, so Docker gives up after three failed starts. A checkout removed from under a running test stack fails the same way: its bind mount is gone, so every start finds no `/app`. The next `testing start` in any checkout removes that stack's containers, volumes and networks. The cost is that Docker never restarts an `on-failure` container when the daemon starts, so after a reboot the dev stack stays down until `lifeops dev start`.

## Service Orchestration Issues

### Service Startup Order

**Problem:** Services start before dependencies are ready.

**Symptoms:**

- Application fails to connect to database during startup
- Race conditions in service initialization
- Containers restart repeatedly

**Resolution:**

Use `depends_on` with health checks:

```yaml
services:
  api:
    depends_on:
      postgres:
        condition: service_healthy

  postgres:
    healthcheck:
      test: ["CMD-SHELL", "pg_isready -U ${POSTGRES_USER}"]
      interval: 30s
      timeout: 10s
      retries: 5
      start_period: 30s
```

### Resource Constraints

**Problem:** Services crash due to insufficient resources.

**Resolution:**

Set resource limits:

```yaml
services:
  api:
    deploy:
      resources:
        limits:
          memory: 512M
        reservations:
          memory: 256M
```

## Debugging Techniques

### Container Inspection

```bash
# Check the dev stack's containers
./ops/lifeops dev status

# View logs
./ops/lifeops dev logs api
./ops/lifeops dev logs api --tail=100

# Execute commands in container
docker exec -it life-dev-api bash
docker exec life-dev-api python -c "import sys; print(sys.path)"

# Inspect container configuration
docker inspect life-dev-api
```

### Network Debugging

```bash
# List networks
docker network ls

# Inspect the dev stack's network
docker network inspect life-dev_default

# Test connectivity between services
docker exec life-dev-api getent hosts postgres
docker exec life-dev-api pg_isready -h postgres -p 5432
```

### Build Debugging

```bash
# Build with verbose output
docker build --target=development --progress=plain --no-cache .

# Build specific stage
docker build --target=development .

# Inspect intermediate stages
docker build --rm=false .
docker run -it <intermediate-id> bash
```

## Common Error Messages

### "No such file or directory"

**Error:** `/app/.venv/bin/pytest: No such file or directory`

**Cause:** In dev or test, a stale anonymous `/app/.venv` volume. In a
production build, a virtualenv copied to a path other than the one it was
created at.

**Fix:** For dev and test, `lifeops testing rebuild --volumes`, which re-seeds
the anonymous volume from the image layer. For a build, check that every stage
copying `.venv` uses the same `WORKDIR`.

### "Connection refused"

**Error:** `psycopg.OperationalError: connection to server at "localhost" (127.0.0.1) port 5432 refused`

**Cause:** Using `localhost` instead of Docker service name.

**Fix:** Update connection string to use service name: `postgres:5432`

### "Port already in use"

**Error:** `Error starting userland proxy: listen tcp 0.0.0.0:5432: bind: address already in use`

**Cause:** Port conflict with host system or another container.

**Fix:** Change external port mapping or stop conflicting service.

## Prevention Checklist

- [ ] Use `.dockerignore` to exclude unnecessary files
- [ ] Test each Docker stage individually
- [ ] Use service names for inter-service communication
- [ ] Configure health checks for critical services
- [ ] Set up persistent volumes for data
- [ ] Document required environment variables
- [ ] Test builds on clean systems (CI/CD)
- [ ] Monitor resource usage and set limits

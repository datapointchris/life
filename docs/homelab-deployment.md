# Homelab Production Deployment

This document covers deploying life to a Proxmox homelab environment with Docker and Cloudflare Tunnel.

## Architecture

```text
Internet → Cloudflare (SSL/CDN) → Cloudflare Tunnel → Traefik (port 80) → Docker Services
```

- **SSL/TLS**: Handled by Cloudflare (no certificates needed locally)
- **Reverse Proxy**: Traefik handles routing, CORS, security headers, rate limiting
- **No port forwarding**: Tunnel connects outbound, no open ports on router
- **Security**: Home IP hidden behind Cloudflare

## Current Status

- **Infrastructure**: A self-hosted Linux container running Docker
- **Database**: PostgreSQL, in the always-running `life-infra` project
- **Containers**: Traefik, Postgres and Redis in `life-infra`, and the API and web in the active color
- **External Access**: Via Cloudflare Tunnel

## Quick Start (Bootstrap Script)

For a fresh LXC container, use the bootstrap script:

```bash
# As root on the LXC container
curl -fsSL https://raw.githubusercontent.com/datapointchris/life/main/scripts/bootstrap-homelab.sh | bash
```

Or if you've already cloned the repo:

```bash
sudo ./scripts/bootstrap-homelab.sh
```

The script handles Docker, sops and age, cloudflared, repository setup, secret decryption, and database initialization interactively.

## Manual Setup

### 1. Proxmox LXC Configuration

Ensure LXC has Docker-compatible settings in `/etc/pve/lxc/<id>.conf`:

```yaml
lxc.apparmor.profile: unconfined
lxc.cgroup2.devices.allow: a
lxc.cap.drop:
lxc.mount.auto: proc:rw sys:rw
```

### 2. Container Setup

```bash
# Install prerequisites
apt update && apt install -y curl git

# Install Docker
curl -fsSL https://get.docker.com | sh

# Install age; install sops from https://github.com/getsops/sops/releases
apt install -y age

# Clone repository
cd /srv
git clone https://github.com/datapointchris/life.git
cd life

# Install CLI
sudo ln -sf /srv/life/ops/lifeops /usr/local/bin/lifeops

# Copy the age private key that decrypts secrets/secrets.prod.enc.env
mkdir -p ~/.config/sops/age
# scp ~/.config/sops/age/keys.txt from your laptop into that directory
```

## Cloudflare Tunnel Setup

### Step 1: Add Domain to Cloudflare

1. Create account at [dash.cloudflare.com](https://dash.cloudflare.com)
2. Click **"Add a site"** → enter `ichrisbirch.com`
3. Select **Free plan**
4. Note the nameservers Cloudflare provides (e.g., `aria.ns.cloudflare.com`)

### Step 2: Update Namecheap DNS

1. Log into [Namecheap](https://namecheap.com)
2. **Domain List** → **Manage** → find **Nameservers**
3. Change to **"Custom DNS"**
4. Enter both Cloudflare nameservers
5. Wait for activation email (10 min - 48 hours, usually ~30 min)

### Step 3: Create Tunnel

1. In Cloudflare: **Zero Trust** → **Networks** → **Tunnels**
2. Click **"Create a tunnel"** → select **"Cloudflared"**
3. Name it `life-homelab`
4. Copy the tunnel token (long string starting with `eyJ...`)

### Step 4: Install cloudflared

On the LXC container:

```bash
# Add Cloudflare repository
curl -fsSL https://pkg.cloudflare.com/cloudflare-main.gpg | sudo tee /usr/share/keyrings/cloudflare-main.gpg >/dev/null
echo "deb [signed-by=/usr/share/keyrings/cloudflare-main.gpg] https://pkg.cloudflare.com/cloudflared $(lsb_release -cs) main" | sudo tee /etc/apt/sources.list.d/cloudflared.list

# Install
sudo apt update && sudo apt install -y cloudflared

# Install as service with your token
sudo cloudflared service install <YOUR_TUNNEL_TOKEN>

# Verify it's running
sudo systemctl status cloudflared
```

### Step 5: Configure Tunnel Routes

In Cloudflare dashboard, configure **Public Hostnames** for your tunnel.

All routes point to Traefik on port 80, which handles internal routing:

| Hostname | Service | Notes |
| --- | --- | --- |
| ichrisbirch.com | <http://localhost:80> | Vue app, and the FastAPI backend under `/api/v1` |
| <www.ichrisbirch.com> | <http://localhost:80> | Vue app (www redirect) |

Traefik routes based on the `Host` header to the appropriate service.

## Deployment

Production uses **blue/green deployment** for zero-downtime deploys. See [Blue/Green Deployment](blue-green-deployment.md) for the full guide.

### How It Works

Infrastructure (Traefik, PostgreSQL, Redis) runs in `life-infra` and is always up. App services deploy as alternating `life-blue` / `life-green` projects. Traefik switches routing via a file provider config — no restart needed.

A push to `main` runs `release.yml`, which builds and pushes the images and the deploy directory naming them by digest, under one version. When it finishes, GitHub fires a `workflow_run` webhook. Its receiver writes that version's deploy directory over the install directory and runs `scripts/deploy-homelab.sh` with the version and its commit. The script pulls the new images into the idle color, verifies health + smoke tests, then switches traffic. If anything fails, the old color keeps serving.

The same run also publishes what k3s deploys. When go-semantic-release cuts a `vX.Y.Z`, `publish-manifests` pushes `ghcr.io/datapointchris/life/manifests:X.Y.Z`: the kustomize paths under `deploy/`, with both images pinned by digest and signed with cosign. homelab's `k3s-cluster/apps/life/flux.yaml` says how the cluster follows that artifact and applies `migrate/` and `app/`. Both deployments run from the same images, and [CI/CD Pipeline](cicd.md) § "Release Workflow" lists each job.

### Start Services

```bash
cd /srv/life

# Start production (blue/green aware — starts infra + active color)
lifeops prod start
```

This will:

- Decrypt secrets via SOPS + age
- Start infrastructure services (Traefik, PostgreSQL, Redis) if not running
- Start the active color's app services

### Verify Services

```bash
# Check deployment state (which color is active)
lifeops prod deploy-status

# Check container status
lifeops prod status

# View logs
lifeops prod logs

# Test health endpoints
lifeops prod health

# Run smoke tests
lifeops prod smoke

# Check tunnel status
sudo systemctl status cloudflared
```

### Rollback

If a problem is discovered after a deploy:

```bash
lifeops prod rollback    # Switch traffic back to previous color
```

### Access URLs

Once tunnel is configured:

- **App**: <https://life.ichrisbirch.com> (also <https://ichrisbirch.com> and <www.ichrisbirch.com>)
- **API**: <https://life.ichrisbirch.com/api/v1>, and the same path on the root

## Configuration

Production settings live in `secrets/secrets.prod.enc.env`, encrypted with SOPS and age.
The deploy pulls `main`, then decrypts that file to `.env`.
The app containers read `.env` through `env_file`, and log in to Postgres as `life_app`.
`secrets/secrets.postgres-roles.prod.enc.env` holds the passwords of `life`, the owner the
migrations log in as, and of `postgres`, the superuser. It is never decrypted to a file:
`sops exec-env` hands it to the role convergence and the migration command alone.
`lifeops prod` commands decrypt it into their own environment instead.

To change a setting, run `sops secrets/secrets.prod.enc.env`, then commit and push.
`POSTGRES_HOST` points at the `postgres` service in `docker-compose.infra.yml`. The app reads no `REDIS_*` key. Only that file's Redis reads `REDIS_PASSWORD`.

## CLI Commands

```bash
lifeops prod start          # Start infra + active color
lifeops prod stop           # Stop active color + infra
lifeops prod restart        # Restart active color + infra
lifeops prod status         # Show container status
lifeops prod health         # Run health checks
lifeops prod smoke          # Run smoke tests against all endpoints
lifeops prod deploy-status  # Show blue/green state and routing
lifeops prod rollback       # Switch traffic back to previous color
lifeops prod logs           # View container logs
lifeops prod logs deploy    # View deployment event logs
lifeops prod logs build     # View latest Docker build log
```

## Troubleshooting

### Tunnel Not Connecting

```bash
# Check cloudflared logs
sudo journalctl -u cloudflared -f

# Restart tunnel
sudo systemctl restart cloudflared
```

### Services Not Accessible via Tunnel

```bash
# Verify Traefik is listening
curl -I http://localhost:80

# Check container status
lifeops prod status

# View Traefik logs
docker logs life-prod-traefik
```

### Database Role Does Not Exist

If you see `FATAL: role "life_app" does not exist` or `role "life" does not exist`, converge both
roles the way every deploy does, from `/srv/life`:

```bash
sops exec-env secrets/secrets.prod.enc.env \
  'sops exec-env secrets/secrets.postgres-roles.prod.enc.env scripts/converge-database-roles.sh'
```

### Database Restore from Backup

If you need to restore from a `.dump` or `.sql.gz` file:

```bash
# Stop app services first
docker stop life-<color>-api life-<color>-web

# Terminate existing connections and recreate database
docker exec life-infra-postgres psql -U postgres -c "SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = 'life' AND pid <> pg_backend_pid();"
docker exec life-infra-postgres psql -U postgres -c "DROP DATABASE life;"
docker exec life-infra-postgres psql -U postgres -c "CREATE DATABASE life OWNER life;"

# Restore from dump
cat /path/to/backup.dump | docker exec -i life-infra-postgres pg_restore -U life -d life --no-owner --exit-on-error

# A gzipped plain SQL dump restores through psql instead
gunzip -c /path/to/backup.sql.gz | docker exec -i life-infra-postgres psql -U postgres -d life --set ON_ERROR_STOP=1

# Start services
docker start life-<color>-api life-<color>-web
```

### SSL/Protocol Errors

If you see `[SSL: WRONG_VERSION_NUMBER]` errors in logs:

The internal services are trying to use HTTPS to communicate, but with Cloudflare Tunnel,
internal communication should be HTTP (Cloudflare handles TLS externally).

Check `PROTOCOL` in the production settings:

```bash
sops decrypt secrets/secrets.prod.enc.env | grep '^PROTOCOL='
```

It should be `http`. If it is `https`, change it with `sops secrets/secrets.prod.enc.env`, then commit and push so the deploy picks it up.

### Volume Naming Issues

Docker Compose prefixes volumes with the project name. If you rebuild with a different project name,
you may get new empty volumes.

The CLI uses `--project-name life-prod`, creating volumes like `life-prod-postgres-data`.

If your data is in differently-named volumes, check:

```bash
docker volume ls | grep postgres
```

You may need to copy data between volumes or update the project name.

## Container Info

- **Application host**: runs every container below; addressed as `$LIFE_PROD_HOST`
- **Webhook host**: receives the push notification and runs the deploy; addressed as `$LIFE_WEBHOOK_HOST`
- **Infrastructure** (project `life-infra`, always running):
  - `life-infra-traefik` (port 80, receives tunnel traffic)
  - `life-infra-postgres` (5432, Docker internal)
  - `life-infra-redis` (6379, Docker internal)
- **App Services** (project `life-blue` or `life-green`, alternates per deploy):
  - `life-{color}-api` (8000, Docker internal)
  - `life-{color}-web` (8080, Docker internal; proxies the API's paths to `life-{color}-api`)
- **System Services**:
  - cloudflared (tunnel daemon, systemd service)

# Traefik Reverse Proxy Deployment Guide

This guide covers the complete deployment of Traefik reverse proxy for the Life application, providing modern HTTPS termination, dynamic load balancing, and browser-trusted certificates for local development.

## 🎯 Overview

**Traefik v3.4** serves as the reverse proxy for all environments:

- **File provider routing** in `deploy-containers/traefik/dynamic/{dev,test,prod}/routing.yml`
- **Docker provider** for service discovery (container ports) in dev and production; the test stack reads files alone
- **Browser-trusted HTTPS** with mkcert for local development
- **The `web` router** sends every path on the app's hosts to the web container, so a new page needs no routing edit
- **Separate CORS and security middlewares** in dev and test; production's response headers come from the web container's Caddyfile

## 🏗️ Architecture Overview

### Dual Provider Architecture

Traefik uses two providers simultaneously:

| Provider | Configures | Source |
| --- | --- | --- |
| **File provider** | Routers (rules, middleware, priorities) | `deploy-containers/traefik/dynamic/{env}/routing.yml` |
| **Docker provider** | Services (container ports, health) | Docker labels on containers |

File provider routers reference Docker-discovered services via `service: name@docker`. This separates routing logic (YAML files, diffable) from service discovery (Docker labels, minimal).

The test stack is the exception. Its routers name `api@file` and `web@file`, which `dynamic/test/services.yml` points at `http://api:8000` and `http://web:5173`. A Docker provider watches the whole daemon, so every checkout's test stack would add its `api` to one load balancer.

### Environment Separation

- **Development**: `*.docker.localhost` with mkcert browser-trusted certificates
- **Testing**: `*.test.localhost:8443`, inside each checkout's own stack, with isolated testing certificates
- **Production**: `*.ichrisbirch.com` via Cloudflare Tunnel (see [Homelab Deployment](homelab-deployment.md))

### Proxy Network Isolation

Each environment uses its own proxy network to avoid routing conflicts:

| Environment | Proxy Network | Traefik Constraint |
| --- | --- | --- |
| Development | `life-dev-proxy` | `traefik.environment=development` |
| Testing | `life-test-<checkout>_proxy`, one per stack | none: no Docker provider |
| Production | `proxy` | (no constraint needed) |

This allows all environments to run simultaneously. Dev Traefik discovers only containers labeled for development, and a test stack's Traefik sees only its own project's network.

## 📁 Directory Structure

```text
deploy-containers/traefik/
├── certs/                           # SSL certificates
│   ├── dev.crt, dev.key            # Development (mkcert generated)
│   └── test.crt, test.key          # Testing
└── dynamic/                         # Per-environment Traefik file provider configs
    ├── dev/
    │   ├── routing.yml             # api, otel-collector, and web for every app-host path
    │   ├── middlewares.yml         # dev-cors, dev-security, dev-authelia-sim
    │   └── tls.yml
    ├── test/
    │   ├── routing.yml             # api, api-admin, and web for every app-host path
    │   ├── services.yml            # api and web, on the stack's own network
    │   ├── middlewares.yml         # cors-test, security-headers-test, etc.
    │   └── tls.yml
    └── prod/
        ├── routing.yml             # routers, web first
        ├── services.yml            # Generated per deploy (blue/green color)
        └── middlewares.yml         # middlewares the routers name
```

## 🔧 Configuration Details

### Routing (File Provider)

All routing rules live in `routing.yml` per environment. Docker labels only declare service ports:

```yaml
# Docker Compose label (minimal — just port discovery)
api:
  labels:
    - "traefik.enable=true"
    - "traefik.http.services.api.loadbalancer.server.port=8000"

# deploy-containers/traefik/dynamic/dev/routing.yml (full routing)
http:
  routers:
    api:
      rule: "Host(`api.docker.localhost`)"
      entrypoints: [websecure]
      service: api@docker
      middlewares: [dev-cors@file, dev-security@file, dev-authelia-sim@file]
      tls: {}
```

### Middleware Stack

CORS and security headers are in **separate middlewares** to prevent chaining conflicts (wildcard `*` in one middleware overriding explicit lists in another). In production the page and the API share one origin, so the `web` router takes no CORS middleware, and the web container's Caddyfile (`web/Caddyfile.docker`) sets the security headers:

| Middleware | Dev | Test | Prod |
| --- | --- | --- | --- |
| CORS | `dev-cors` | `cors-test` | (one origin) |
| Security Headers | `dev-security` | `security-headers-test` | (Caddyfile) |
| Auth Simulation | `dev-authelia-sim` | `test-authelia-sim` | (Authelia ForwardAuth) |
| Rate Limiting | (none) | `rate-limit-test` | `rate-limit-prod` |

In prod the Caddyfile passes the `Remote-*` identity headers on for its `@api` matcher alone, and deletes them on `@api_root`.
The `web` router sends every path to the web container, so Traefik cannot strip them per path.

### Network Architecture

```mermaid
graph TB
    Client[Client Browser] --> Traefik[Traefik Reverse Proxy]
    Traefik -->|"every path on life's hosts"| WEB[web: Caddy and the built SPA]
    WEB -->|"the API's paths"| API[FastAPI Backend]
    API --> DB[(PostgreSQL)]
    API --> CACHE[(Redis)]

    subgraph "Docker Networks"
        Traefik -.-> PROXY[proxy network]
        API -.-> DEFAULT[default network]
        WEB -.-> DEFAULT
        DB -.-> DEFAULT
        CACHE -.-> DEFAULT
    end
```

### Every Path to the Web Container

Production's `web` router sends every path on life's hosts to the web container. Its Caddyfile sends the paths in its `@api` and `@api_root` matchers to the API and serves the page for every other path, so a new page needs no routing edit. In dev and test the web container is the Vite dev server, which takes every path on `app.*.localhost`, and the page calls the API at `api.*.localhost` across origins.

### Dev Auth Simulation

In production, the edge adds `Life-Edge-Secret` once Authelia's ForwardAuth passes a browser request, and the API takes such a request as the person. In dev, a Traefik middleware sends the same header with a test value:

```yaml
# deploy-containers/traefik/dynamic/dev/middlewares.yml
dev-authelia-sim:
  headers:
    customRequestHeaders:
      Life-Edge-Secret: "life-edge-secret-for-dev-and-test"
```

This middleware is applied to the API router so Vue's cross-origin API calls run as the person without running Authelia locally. The dev `.env`'s `EDGE_SECRET` holds the same value.

## 🌐 Environment URLs

### Development Environment

- **API**: <https://api.docker.localhost/>
- **App**: <https://app.docker.localhost/>
- **Dashboard**: <https://dashboard.docker.localhost/> (dev/devpass)

### Testing Environment

These resolve only inside a checkout's test stack, which publishes no ports. The e2e suite runs there through `./ops/lifeops test e2e`. The test stack has no dashboard.

- **API**: `https://api.test.localhost:8443/`
- **App**: `https://app.test.localhost:8443/`

### Production Environment

Production uses **Cloudflare Tunnel** for secure external access without exposing ports:

- **App**: <https://life.ichrisbirch.com/>, and the same on <https://ichrisbirch.com/>
- **API**: <https://life.ichrisbirch.com/api/v1/>, a bearer request only from outside the browser

Cloudflare handles TLS termination. Traefik receives HTTP internally, rate-limits, and sends every path to the web container, whose Caddy sets the security headers and proxies the API's paths to the API.

> **Note**: See [Homelab Deployment Guide](homelab-deployment.md) for complete production setup

## 🚀 Simplified Deployment Commands

### Modern CLI Interface (Post-Refactoring)

**All environments now use simplified commands** with Traefik + HTTPS by default:

```bash
# Start any environment (uses Traefik automatically)
lifeops dev start               # Development
lifeops testing start          # Testing
lifeops prod start             # Production

# Status and monitoring
lifeops dev status             # Service status + URLs
lifeops dev health             # Comprehensive health checks
lifeops dev logs               # View service logs

# SSL certificate management
lifeops ssl-manager generate dev    # Generate certificates (prefers mkcert)
lifeops ssl-manager info dev        # Certificate information
lifeops ssl-manager validate dev    # Validate certificates
```

### Config Commands

```bash
# See fully merged Docker Compose output (debug overrides)
lifeops dev docker [service]
lifeops testing docker [service]
```

## SSL certificate management

```bash
lifeops ssl-manager generate ENV   # Generate certificates
lifeops ssl-manager validate ENV   # Validate existing
lifeops ssl-manager info ENV       # Show certificate info
```

## 🔒 SSL Certificate Management

### Automatic Certificate Generation

Certificates are generated automatically with appropriate Subject Alternative Names (SANs):

```bash
# Generate certificates for all environments
lifeops ssl-manager generate all

# Generate specific environment
lifeops ssl-manager generate dev
```

### Certificate Details

- **Algorithm**: RSA 2048-bit
- **Validity**: 365 days
- **SANs**: Wildcard domain + specific subdomains
- **Storage**: `deploy-containers/traefik/certs/`

### DNS Configuration

For local development, add entries to `/etc/hosts`:

```bash
127.0.0.1 api.docker.localhost
127.0.0.1 app.docker.localhost
127.0.0.1 dashboard.docker.localhost
```

The `*.test.localhost` names need none. They resolve only inside a test stack,
where Traefik carries them as network aliases.

## 📊 Health Monitoring

### Comprehensive Health Checks

The health check system validates:

- **Docker Containers**: Status and health checks
- **DNS Resolution**: Local hosts and external domains
- **HTTP Endpoints**: API health, app frontend
- **Dashboard Access**: Authentication and API availability

### Health Check Output

```bash
$ lifeops dev health

Health Check for dev Environment
========================================

[✓] Container: life-dev-traefik (Up 5 minutes)
[✓] Container: life-dev-api (Up 5 minutes (healthy))
[✓] DNS: api.docker.localhost found in /etc/hosts (127.0.0.1)
[✓] API Health: HTTP 200 (OK)
```

## 🔧 Troubleshooting

### Common Issues

1. **Port Conflicts**

   ```bash
   # Stop conflicting services
   docker stop $(docker ps -q --filter "name=life")
   ```

2. **DNS Resolution**

   ```bash
   # Add to /etc/hosts
   echo "127.0.0.1 api.docker.localhost" | sudo tee -a /etc/hosts
   ```

3. **Certificate Issues**

   ```bash
   # Regenerate certificates
   lifeops ssl-manager generate all
   ```

4. **Container Health**

   ```bash
   # Check specific container logs
   lifeops dev logs api
   ```

### Verification Steps

1. **Network Connectivity**

   ```bash
   curl -k -I https://api.docker.localhost/health
   ```

2. **Container Status**

   ```bash
   lifeops dev status
   ```

3. **Certificate Validation**

   ```bash
   lifeops ssl-manager validate dev
   ```

## 📈 Performance Considerations

### Development vs. Production

- **Development**: Optimized for fast iteration with file watching
- **Test**: Isolated with in-memory databases for speed
- **Production**: Optimized for performance with persistent storage

### Resource Allocation

- **Traefik**: Lightweight proxy with minimal overhead
- **API**: Multiple workers for production (4 workers)
- **Database**: Production-tuned PostgreSQL settings

## 🔄 The nginx configuration

Traefik replaced nginx. `deploy-metal/` keeps the nginx configuration for the port layout it records, and [NGINX](devops/nginx.md) describes it.

## 🛠️ Advanced Configuration

### Custom Middleware

Add custom middleware in dynamic configuration files:

```yaml
# deploy-containers/traefik/dynamic/dev/middlewares.yml
http:
  middlewares:
    custom-headers:
      headers:
        customRequestHeaders:
          X-Custom-Header: "development"
```

### Load Balancing

For production scaling:

```yaml
labels:
  - "traefik.http.services.api.loadbalancer.server.port=8000"
  - "traefik.http.services.api.loadbalancer.healthcheck.path=/health"
  - "traefik.http.services.api.loadbalancer.healthcheck.interval=30s"
```

### Monitoring Integration

Traefik provides metrics endpoints for monitoring:

- **Prometheus**: `/metrics` endpoint
- **Dashboard**: Real-time service overview
- **Access Logs**: Structured request logging

## 📚 Additional Resources

- [Traefik Documentation](https://doc.traefik.io/traefik/)
- [Docker Compose Override](https://docs.docker.com/compose/extends/)

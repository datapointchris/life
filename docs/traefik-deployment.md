# Traefik in Production

Traefik is the reverse proxy in front of life's production on the homelab host. Cloudflare's tunnel ends TLS and sends HTTP to Traefik on port 80. Traefik rate-limits, and sends every path on life's hosts to the web container. The dev and test stacks run no Traefik.

## Production's Traefik routes every path to the web container

```mermaid
graph TB
    Client[Client Browser] --> CF[Cloudflare Tunnel]
    CF -->|"HTTP on :80"| Traefik[Traefik]
    Traefik -->|"every path on life's hosts"| WEB[web: Caddy and the built SPA]
    WEB -->|"/api/*, /.well-known/*, /health"| API[FastAPI Backend]
    API -->|"rows, and the job queue"| DB[(PostgreSQL)]
```

- **Routers** live in `deploy-containers/traefik/dynamic/prod/routing.yml`, read by the file provider.
- **Services** are discovered by the Docker provider from each container's labels, which declare only the port. Blue/green writes `dynamic/prod/services.yml` per deploy, naming the active color.
- **Middlewares** the routers name are in `dynamic/prod/middlewares.yml`. Authelia's ForwardAuth passes each browser request, and the edge then adds `Life-Edge-Secret`.
- **Response headers** come from the web container's Caddyfile, `web/Caddyfile.docker`, rather than a Traefik middleware. The page and the API share one origin, so no router takes a CORS middleware.

The `web` router sends every path to the web container, whose Caddyfile sends the paths in its `@api` and `@api_root` matchers to the API and serves the page for every other path. So a new page needs no routing edit. The Caddyfile passes the `Remote-*` identity headers on for its `@api` matcher alone, and deletes them on `@api_root`. Traefik cannot strip them per path.

```text
deploy-containers/traefik/dynamic/prod/
├── routing.yml       # routers, web first
├── middlewares.yml   # middlewares the routers name
└── services.yml      # written per deploy for the active color, gitignored
```

## Production's URLs

- **App**: <https://life.ichrisbirch.com/>, and the same on <https://ichrisbirch.com/>
- **API**: <https://life.ichrisbirch.com/api/v1/>, a bearer request only from outside the browser

[Homelab Deployment](homelab-deployment.md) covers the production host, and [Blue/Green Deployment](blue-green-deployment.md) the color switch.

## Dev and test serve one origin from the Vite dev server

The dev and test stacks have no Traefik, no certificates and no `*.localhost` names. Each stack's web container runs the Vite dev server, which serves the page and proxies `/api/*`, `/.well-known/*` and `/health` to the API. The proxy adds `Life-Edge-Secret`, as production's edge does after its login. `server.proxy` in `web/vite.config.ts` holds it.

| Stack | Origin | Ports |
| --- | --- | --- |
| Dev | `http://127.0.0.1:5173` | fixed, on 127.0.0.1 |
| Test | `http://127.0.0.1:<port>` | picked by Docker per checkout, which `lifeops testing status` prints |

[Test Environment Configuration](testing/environment.md) covers the test stack.

## The nginx configuration

Traefik replaced nginx. `deploy-metal/` keeps the nginx configuration for the port layout it records, and [NGINX](devops/nginx.md) describes it.

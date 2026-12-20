# Life Documentation

Welcome to the Life application documentation.

## 🚀 Getting Started

- **[Quick Start Guide](quick-start.md)** - Get running in under 5 minutes with modern Traefik deployment and browser-trusted HTTPS

## Architecture

- [Project Layout](project_layout.md) - Overall project structure and organization
- [Configuration](configuration.md) - Environment and settings management
- [Logging Configuration](logging-configuration.md) - Structlog setup, request tracing, and log viewing
- [Dependency Reach](dependency-reach.md) - What each wide-reaching dependency sees and which callers feed it
- [Admin Dashboard](admin.md) - The admin pages, the API guard behind them, and why the health read bounds every probe
- [The life Audit Trail](life-audit-trail.md) - Why every write lands in one table, why a trigger writes it, and how its writer is named

## Development

- [Developer Setup](developer_setup.md) - Getting started with development
- [Testing](testing/overview.md) - Testing strategy and guidelines
- [Testing Documentation](testing/index.md) - Every testing page: environment, fixtures, test data, writing tests
- [Adding New Apps](add_new_app.md) - How to add new features

## Docker & Deployment

- [Docker](docker/index.md) - the containerized stack, its compose layering and the build
- [Docker Architecture](docker/docker.md) - Multi-stage Docker builds and container strategy
- [Docker Compose](docker/docker-compose.md) - Service orchestration across environments
- [Docker Quick Reference](docker/docker-quick-reference.md) - Common commands and troubleshooting

### Traefik Reverse Proxy (Modern Implementation)

- **[CLI Management Guide](cli-traefik-usage.md)** - Simplified CLI interface with eliminated command duplication
- **[Traefik Deployment Guide](traefik-deployment.md)** - Modern reverse proxy with mkcert browser-trusted certificates

## DevOps

- [CI/CD](cicd.md) - Continuous integration and deployment
- [Homelab Deployment](homelab-deployment.md) - Production deployment with Cloudflare Tunnel
- [Terraform](terraform.md) - Infrastructure as code
- [DevOps](devops/index.md) - Server, database, nginx, supervisor and pg_cron setup notes
- [Blue/Green Deployment](blue-green-deployment.md) - Zero-downtime deploys across alternating app container colors

## API

- [API Documentation](api/index.md) - Backend API reference
- [Authentication](authentication-architecture.md) - Which caller each strategy serves, how an access token is verified, and what a service token reaches

## Frontend

The frontend is a Vue 3 SPA (TypeScript) in `web/`. In production the web image's Caddy serves it and proxies the API's paths to the API, and in dev it is a Vite dev server at `app.docker.localhost`.

- [Vue Frontend](vue-frontend.md) - Vue 3 architecture, testing, migration patterns, and the phone layout with the page a phone opens on
- [CSS](css.md) - Styling guidelines and SCSS architecture (ITCSS)
- [CSS BEM](css_bem.md) - BEM methodology for CSS
- [HTML5 Semantic](html5_semantic.md) - Semantic HTML structure

## Tools & Utilities

- [Alembic](alembic.md) - Database migrations
- [Scheduler](scheduler.md) - Background job processing
- [Tasks](tasks.md) - Why the task list sorts by a silent sort date and per-category windows
- [Shopping List](shopping.md) - Why an item outlives the trip, why order is a float rank, and what a purchase copies
- [Documentation Tools](documentation_tools.md) - Docs generation and maintenance
- [Documentation](documentation.md) - How MkDocs builds these pages and publishes them to gh-pages
- [Troubleshooting](troubleshooting.md) - Common issues and solutions
- [Troubleshooting Guide](troubleshooting/index.md) - Symptoms indexed by component, with root causes and fixes

Docs here

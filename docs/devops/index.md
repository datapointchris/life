# DevOps

## Documentation

- [New Server Setup](new_server.md) — standing up the production container with its bootstrap script
- [New Database](new_database.md) — creating the schemas by hand, then the first alembic autogenerate
- [pg_cron](pg_cron.md) — the Postgres job scheduler, kept for reference and replaced by the API's job queue
- [NGINX](nginx.md) — the bare-metal reverse proxy and its port layout, replaced by Traefik
- [Supervisor](supervisor.md) — the bare-metal process manager and its worker counts, replaced by Docker

The last three describe how the app ran before it was containerized. Each says
what replaced it, because the config files are still in the tree and reading one
without that note leads to a deploy path that no longer exists.

## Scheduled work

The daily tasks are recurring kinds in the API's job queue, declared in
`HANDLERS` in `life/api/jobs.py`. `docs/scheduler.md` describes the tick that
queues them.

`lifeops stats` is the project-statistics surface — `summary`, `code`, `tests`,
`quality`, `activity`, `events`, `trends`, `churn` and `snapshot`.

`scripts/bootstrap-homelab.sh` restores a database dump into
`life-infra-postgres` with `pg_restore`.

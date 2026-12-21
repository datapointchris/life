# DevOps

## Documentation

- [New Database](new_database.md) — creating the schemas by hand, then the first alembic autogenerate
- [pg_cron](pg_cron.md) — the Postgres job scheduler, kept for reference and unused

[Production on k3s](../production-on-k3s.md) is how production runs.

## Scheduled work

The daily tasks are recurring kinds in the API's job queue, declared in
`HANDLERS` in `life/api/jobs.py`. `docs/scheduler.md` describes the tick that
queues them.

`lifeops stats` is the project-statistics surface — `summary`, `code`, `tests`,
`quality`, `activity`, `events`, `trends`, `churn` and `snapshot`.

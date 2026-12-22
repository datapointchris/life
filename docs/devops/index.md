# DevOps

## Documentation

- [New Database](new_database.md) — initializing an empty database, whose schemas and tables the migrations create
- [pg_cron](pg_cron.md) — the Postgres job scheduler, kept for reference and unused

[Production on k3s](../production-on-k3s.md) is how production runs.

## Scheduled work

The daily tasks are recurring kinds in the API's job queue, declared in
`HANDLERS` in `life/api/jobs.py`. `docs/scheduler.md` describes the tick that
queues them.

`lifeops stats` is the project-statistics surface — `summary`, `code`, `tests`,
`quality`, `activity`, `events`, `trends`, `churn` and `snapshot`.

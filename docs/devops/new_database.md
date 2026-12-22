# Setup a New Postgres Database

The migrations in `life/alembic/versions/` create every schema and table, so an
empty database needs no schema made by hand and no new revision.

## Dev

`./ops/lifeops dev start` initializes the database it starts. On a stack that is
already running, this does the same:

```bash
./ops/lifeops dev db init
```

It migrates the database to head, then inserts the person's `users` row where the
table is empty.

## Any other empty database

Create the database, point the `POSTGRES_*` settings at it, and run the same
initialization from the root of the checkout:

```bash
uv run python -m life.database.initialization
```

To run the migrations alone, run `uv run alembic upgrade head` from `life/`, where
`alembic.ini` is. That leaves the `users` table empty, and the API refuses to start
until it holds a row.

[Alembic Migrations](../alembic.md) covers changing the schema afterwards.

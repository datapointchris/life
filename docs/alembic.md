# Alembic Migrations

Run from `life/life` (where `alembic.ini` is located).

## Creating a Migration

```bash
# 1. Make changes to models/schemas
# 2. Generate migration
alembic revision --autogenerate -m 'add notes field to tasks table'
# 3. Review the generated file — autogenerate is not perfect
# 4. Apply locally
alembic upgrade head
```

For data migrations (INSERT, UPDATE, type conversions), use `alembic revision -m '...'` without `--autogenerate` and write the migration by hand.

The revision ID is the one `alembic revision` picks at random. Never write one by hand, and never continue the sliding sequence many files here carry (`c8d9e0f1a2b3`, `d9e0f1a2b3c4`, ...). Two branches cut from the same head continue it to the same ID. A database already at that ID then reads the second migration as applied and skips it. `tests/life/database/test_migration_revision_ids.py` fails when two files share an ID.

Name every constraint with `op.f()`, as in `name=op.f('ck_tasks_window_days_positive')`. Alembic passes a bare name through the naming convention in `life/database/base.py` when the migration runs, not when it was written. A bare name therefore moves whenever the convention does, and a replay builds names production never held. The check constraints created before `464a363261aa` are pinned to the backticked names an earlier convention gave them. Production held those names until that revision renamed them. `tests/life/database/test_check_constraint_names.py` fails when a table's check constraints differ from the names its model renders, which `alembic check` never compares.

## Squashing Migrations

When migration history gets too long or messy, squash into a single baseline.

**The key rule: set the new baseline's `revision` ID to match the current production head.** This way production's `alembic_version` already matches and `alembic upgrade head` is a no-op. No stamping, no deploy failures.

### Procedure

```bash
# 1. Find production's revision. Its migration Job upgrades to the head of the release it runs,
#    so the revision is `uv run alembic heads` in a checkout of that release's tag
kubectl --namespace life get deployment life-api -o jsonpath='{.metadata.labels.app\.kubernetes\.io/version}'
# Example output: 0.10.1, so check out v0.10.1 and run `uv run alembic heads`

# 2. Delete all migration files
rm life/alembic/versions/*.py

# 3. Drop every schema in this checkout's test-stack database
#    drop_all_tables issues `DROP SCHEMA ... CASCADE` for every non-system
#    schema via live introspection and recreates `public`. The stack's
#    Postgres publishes no port, so both steps run inside its api container,
#    which mounts the checkout at /app. `testing start` prints the container's name under `shell`.
./ops/lifeops testing start
api=life-test-<directory>-<hash>-api
docker exec "$api" python -c "
from life.config import get_settings
from life.database.initialization import drop_all_tables
drop_all_tables(get_settings())
"

# 4. Generate new baseline, as yourself so the new file is yours
docker exec --user "$(id -u):$(id -g)" --env HOME=/tmp -w /app/life "$api" \
  python -m alembic revision --autogenerate -m "baseline schema"

# 5. CRITICAL: Change the revision ID to match production's current head
# In the generated file, change:
#   revision = 'abc123random'
# To:
#   revision = 'e010f859f025'  # whatever production is on
# Also rename the file to match.

# 6. Create every schema the baseline writes into, at the top of upgrade()
# Autogenerate emits create_table(..., schema='x') but never CREATE SCHEMA, and
# nothing creates schemas ahead of alembic:
#   op.execute('CREATE SCHEMA IF NOT EXISTS x')

# 7. Add INSERT statements for lookup table data
# Autogenerate only handles DDL (CREATE TABLE), not DML (INSERT).
# Lookup tables need their rows inserted in the migration.

# 8. Verify from clean database
alembic upgrade head
alembic check  # should say "No new upgrade operations detected"

# 9. Run full test suite, then deploy
```

### Why this works

Production's `alembic_version` table contains `e010f859f025`. The new baseline migration also has `revision = 'e010f859f025'`. When `alembic upgrade head` runs, it sees the database is already at head — nothing to do. New databases (dev/test) run the single migration from scratch.

### Common mistakes

- **Using a new random revision ID**: Production can't find its current revision in the new chain → deploy fails with "Can't locate revision"
- **Deleting migrations before stamping production**: Same failure — production references a revision that no longer exists
- **Forgetting INSERT statements**: Autogenerate only creates tables, not data. Lookup tables need their rows inserted in the migration
- **Forgetting CREATE SCHEMA**: Autogenerate never creates a schema. A replay from an empty database then fails on the first table in a non-`public` schema
- **Forgetting a sequence's start**: `alembic check` does not compare it. A baseline's `CREATE SEQUENCE` needs the `START WITH` its model declares, or a fresh database numbers from 1
- **Using `alembic stamp --purge` as a deployment strategy**: This is a recovery tool, not a workflow. If you need `--purge`, something already went wrong

## Lookup Tables (Replacing PostgreSQL ENUMs)

Never use PostgreSQL ENUM types. Use lookup tables with text primary keys instead.

### Adding a new value to an existing lookup table

```bash
# 1. Add to the constant list in the model file (e.g. TASK_CATEGORIES in task.py)
# 2. Create a migration:
alembic revision -m "add Gaming task category"
# 3. Write the migration by hand:
#    op.execute("INSERT INTO task_categories (name) VALUES ('Gaming')")
# 4. Deploy normally — alembic runs the migration
```

### Creating a new lookup table for a new feature

```python
# Model (in life/models/)
class MyLookup(Base):
    __tablename__ = 'my_lookups'
    name: Mapped[str] = mapped_column(Text, primary_key=True)

# Column that references it
category: Mapped[str] = mapped_column(Text, ForeignKey('my_lookups.name'), nullable=False)

# Schema (in life/schemas/) — just use str, not an enum
category: str
```

## Key Commands

| Command | What it does |
| --- | --- |
| `alembic revision --autogenerate -m "msg"` | Generate migration from model changes |
| `alembic revision -m "msg"` | Create empty migration (for hand-written) |
| `alembic upgrade head` | Apply all pending migrations |
| `alembic downgrade -1` | Roll back one migration. An irreversible revision refuses, and its message names the recovery |
| `alembic current` | Show current database revision |
| `alembic history` | Show migration chain |
| `alembic check` | Verify models match database (no pending changes) |
| `alembic stamp <rev>` | Set alembic_version without running migrations |
| `alembic stamp --purge <rev>` | Force-set alembic_version (recovery only) |

## Troubleshooting

**"Can't locate revision"**: Production's `alembic_version` points to a revision that doesn't exist in the current migration files. Usually means migrations were squashed without matching the revision ID. Fix with `alembic stamp --purge head`, but understand why it happened first. If the missing revision was applied and then reverted, do not stamp. A stamp records a revision over a database it does not describe, and the next upgrade then fails on what that database already lost. Restore the dump the revision's refusal names.

**"Target database is not up to date"**: Run `alembic upgrade head`. If that fails, check `SELECT version_num FROM alembic_version` and compare against `alembic history`.

**Tests vs production use different code paths**: Tests now use `alembic upgrade head` (same as production). If a migration has a bug, tests will catch it. If tests use `create_all` instead, migration bugs are invisible until production deploy.

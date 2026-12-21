# Database Migrations

A release's migration runs before its pods roll out. Flux applies `deploy/migrate/`, a Job that runs
`alembic upgrade head` as the schema's owner. The Kustomization for `deploy/app/` depends on it, so the
API and the web app roll out only once the Job succeeds.

The rollout is a rolling update. Each new pod starts and turns ready before an old one stops. So the
release still serving runs on the new schema for the length of the rollout. A rollout whose pods
never turn ready leaves it serving there for longer.

So a migration leaves the schema readable and writable by the release still serving.
`docs/alembic.md` says how a migration is written: its revision ID, its constraint names and a
baseline.

## A change that only adds takes one release

- Add a nullable column
- Add a new table
- Add an index
- Backfill data in existing columns

## A change that removes or narrows takes two releases

| Operation | First release | Second release |
| --- | --- | --- |
| Make column NOT NULL | Backfill NULLs + update code to always set value | Add NOT NULL constraint |
| Add a CHECK the outgoing code can break | Add the column + update code to keep the rule | Clear the rows the outgoing code wrote against the rule, then add the CHECK constraint |
| Rename column | Add new column + backfill + update code to use new | Drop old column |
| Drop column | Stop every statement naming it | Drop the column, and its attribute from the model |
| Change column type | Add new column with new type + backfill + a trigger filling whichever column a row arrives without | Drop the trigger and the old column |
| Drop a table or schema | Remove all code references | Drop the table or schema, and its model |

A mapped column is named by every `select()` of its model, even where no code reads the attribute.
`alembic check` needs the model to keep the column until the drop. So the first release of a column
drop marks it `deferred=True, deferred_raiseload=True`. No statement then names it, and a read of it
raises in the tests. Migration `da20c22ae1b5` dropped four `users` columns that way.

A type changed in place does not fail in the previous release the way a rename
or a drop does. Postgres casts between the two types on every compare and every
write, so the release still serving keeps running and returns the wrong rows. A
`date` compared with a `timestamptz` becomes midnight in the session
`TimeZone`, which is UTC here, so
`date '2026-09-20' >= timestamptz '2026-09-20 00:00 America/New_York'` is false.

`varchar` to `text`, or an array of one to an array of the other, is the one
type change that takes a single release. `varchar` has no operators of its own
and casts to `text` without converting anything. Both releases therefore compare
with `text`'s operators and read the same rows.

The second release waits until the first one serves. Its migration runs before its rollout. A
rollout that never turns ready then leaves the previous release serving, with the objects already
gone. That release is safe only if it carries no reference to what was dropped, which is what the
first release establishes. So before the second merges, the `life-api` Deployment's image names the
first release, or a later one.

## Example: Adding NOT NULL Constraint

Column `tasks.category` has NULLs, you want NOT NULL with default `"general"`.

**Release 1** — backfill + update code:

```python
# Migration
def upgrade():
    op.execute("UPDATE tasks SET category = 'general' WHERE category IS NULL")

# Code change: schema now always provides a value
category: str = "general"  # was: category: str | None = None
```

**Release 2** — add constraint:

```python
def upgrade():
    op.execute("UPDATE tasks SET category = 'general' WHERE category IS NULL")
    op.alter_column('tasks', 'category', nullable=False, server_default='general')
```

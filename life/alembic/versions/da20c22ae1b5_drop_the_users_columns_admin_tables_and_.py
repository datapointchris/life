"""drop the users columns, admin tables and scheduler tables nothing reads

Revision ID: da20c22ae1b5
Revises: 0acf63312520
Create Date: 2026-12-20 19:10:58.085379

The release before this one names none of what this drops, so the release still
serving while the next one starts keeps working on the new schema.

- `users` keeps the one row `PERSON_EMAIL` names. The others were logins from
  before life served one person. The trail records each delete, without the
  password, which the users trigger still ignores at this point.
- `alternative_id`, `password`, `is_admin` and `last_login` leave `users`.
- `admin.settings` held the signup switch. `admin.scheduler_job_runs` held the
  retired scheduler's runs, which `0acf63312520` copied into `jobs`. The `admin`
  schema holds nothing else, so it goes too.
- `apscheduler_jobs` is the retired scheduler's jobstore. A database created
  after that scheduler retired never held it, so its drop reads IF EXISTS.

Each dropped table's declaration leaves `life_audit_trail_tables`. The
declaration after the run then sets `users` to ignore no column.

There is no downgrade. The deleted rows, the dropped columns' values and the
scheduler's history are only in a dump taken before this ran.
"""

import sqlalchemy as sa
from alembic import op

from life.config import get_settings

# revision identifiers, used by Alembic.
revision = 'da20c22ae1b5'
down_revision = '0acf63312520'
branch_labels = None
depends_on = None

DROPPED_USERS_COLUMNS = ('alternative_id', 'password', 'is_admin', 'last_login')


def upgrade() -> None:
    bind = op.get_bind()
    person_email = get_settings().auth.person_email
    has_person = bind.execute(sa.text('SELECT EXISTS (SELECT FROM users WHERE email = :email)'), {'email': person_email}).scalar_one()
    others = bind.execute(sa.text('SELECT count(*) FROM users WHERE email <> :email'), {'email': person_email}).scalar_one()
    if others and not has_person:
        raise RuntimeError(f'no users row carries PERSON_EMAIL {person_email!r}, so keeping only its row would remove the person')
    bind.execute(sa.text('DELETE FROM users WHERE email <> :email'), {'email': person_email})

    for column in DROPPED_USERS_COLUMNS:
        op.drop_column('users', column)
    op.drop_table('settings', schema='admin')
    op.drop_table('scheduler_job_runs', schema='admin')
    op.execute('DROP SCHEMA admin')
    op.execute('DROP TABLE IF EXISTS public.apscheduler_jobs')
    op.execute(
        'DELETE FROM life_audit_trail_tables WHERE (table_schema, table_name) IN '
        "(('admin', 'settings'), ('admin', 'scheduler_job_runs'), ('public', 'apscheduler_jobs'))"
    )


def downgrade() -> None:
    raise NotImplementedError(
        "da20c22ae1b5 deletes every users row but the person's, drops four of its columns, and drops the "
        "admin schema and the retired scheduler's tables with their rows. There is no downgrade. Restore a "
        'database dump taken before it ran, as docs/production-on-k3s.md says.'
    )

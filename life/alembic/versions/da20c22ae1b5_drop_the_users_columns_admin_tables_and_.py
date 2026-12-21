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

The downgrade restores the columns and tables empty. The deleted rows and the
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
    op.execute('CREATE SCHEMA admin')
    op.create_table(
        'scheduler_job_runs',
        sa.Column('id', sa.Integer(), sa.Identity(always=True), nullable=False),
        sa.Column('job_id', sa.Text(), nullable=False),
        sa.Column('started_at', sa.DateTime(timezone=True), nullable=False),
        sa.Column('finished_at', sa.DateTime(timezone=True), nullable=False),
        sa.Column('duration_seconds', sa.Float(), nullable=False),
        sa.Column('success', sa.Boolean(), nullable=False),
        sa.Column('error_type', sa.Text(), nullable=True),
        sa.Column('error_message', sa.Text(), nullable=True),
        sa.Column('job_run_id', sa.Text(), nullable=True),
        sa.PrimaryKeyConstraint('id', name=op.f('pk_scheduler_job_runs')),
        schema='admin',
    )
    op.create_index(op.f('ix_admin_scheduler_job_runs_job_id'), 'scheduler_job_runs', ['job_id'], schema='admin')
    op.create_index(op.f('ix_admin_scheduler_job_runs_job_run_id'), 'scheduler_job_runs', ['job_run_id'], schema='admin')
    op.create_table(
        'settings',
        sa.Column('id', sa.Integer(), nullable=False),
        sa.Column('is_signup_open', sa.Boolean(), nullable=False),
        sa.CheckConstraint('id = 1', name=op.f('ck_settings_single_row')),
        sa.PrimaryKeyConstraint('id', name=op.f('pk_settings')),
        schema='admin',
    )
    op.execute('INSERT INTO admin.settings (id, is_signup_open) VALUES (1, false)')
    op.execute(
        'INSERT INTO life_audit_trail_tables (table_schema, table_name, is_recorded) '
        "VALUES ('admin', 'scheduler_job_runs', false) ON CONFLICT DO NOTHING"
    )
    op.add_column('users', sa.Column('alternative_id', sa.BigInteger(), nullable=True))
    op.create_unique_constraint(op.f('uq_users_alternative_id'), 'users', ['alternative_id'])
    op.execute("UPDATE life_audit_trail_tables SET ignored_columns = '{password}' WHERE table_schema = 'public' AND table_name = 'users'")
    op.add_column('users', sa.Column('password', sa.Text(), nullable=True))
    op.add_column('users', sa.Column('is_admin', sa.Boolean(), nullable=True))
    op.add_column('users', sa.Column('last_login', sa.DateTime(timezone=True), nullable=True))

"""run the daily tasks as recurring jobs

Revision ID: 0acf63312520
Revises: a2dd4387f469
Create Date: 2026-12-20 11:56:41.119599

autotasks and autofun become recurring kinds in `jobs`, queued by every
worker's tick. The unique index on `jobs.occurrence` admits one row per
occurrence. `job_kinds_paused` holds each paused kind, and takes over autofun's
pause from the `autofun.is_paused` preference.

Every `admin.scheduler_job_runs` row is copied into `jobs` as a finished row,
and nothing is dropped. Each copied run of a daily task carries the occurrence
the tick names for it, so the first tick after the deploy finds the day's run
already held and queues nothing. Where two runs fall on one occurrence, as when
two colors' schedulers both fired, the earlier holds it and the later keeps
none. A retired job's runs keep their job id as the kind, which no worker
claims or deletes.
"""

import datetime as dt
import json
from zoneinfo import ZoneInfo

import sqlalchemy as sa
from alembic import op
from sqlalchemy.dialects import postgresql

from life.config import get_settings

# revision identifiers, used by Alembic.
revision = '0acf63312520'
down_revision = 'a2dd4387f469'
branch_labels = None
depends_on = None

# The function names the scheduler recorded each run under, and the APScheduler ids it ran them as.
KINDS = {
    'check_and_run_autotasks': 'autotasks',
    'check_and_run_autotasks_daily': 'autotasks',
    'check_and_run_autofun': 'autofun',
    'check_and_run_autofun_daily': 'autofun',
}
DAILY_AT = dt.time(1, 0)

jobs = sa.table(
    'jobs',
    sa.column('kind', sa.Text),
    sa.column('payload', postgresql.JSONB),
    sa.column('occurrence', sa.Text),
    sa.column('due_at', sa.DateTime(timezone=True)),
    sa.column('status', sa.Text),
    sa.column('attempt', sa.Integer),
    sa.column('failures', sa.Integer),
    sa.column('error', sa.Text),
    sa.column('actor', sa.Text),
    sa.column('created_at', sa.DateTime(timezone=True)),
    sa.column('claimed_at', sa.DateTime(timezone=True)),
    sa.column('finished_at', sa.DateTime(timezone=True)),
)


def occurrence_of_run(kind: str, started_at: dt.datetime, zone: ZoneInfo) -> str:
    """The occurrence the tick names for a daily run that started at `started_at`: the day of the latest 01:00 at or before it."""
    today = started_at.astimezone(zone).date()
    due = dt.datetime.combine(today, DAILY_AT, tzinfo=zone)
    if due > started_at:
        due = dt.datetime.combine(today - dt.timedelta(days=1), DAILY_AT, tzinfo=zone)
    return f'{kind}@{due.date().isoformat()}'


def person_zone(bind: sa.Connection, person_email: str) -> ZoneInfo:
    """The person's `timezone` preference, or UTC, as the tick reads it."""
    zone = bind.execute(
        sa.text("SELECT preferences ->> 'timezone' FROM users WHERE email = :email"), {'email': person_email}
    ).scalar_one_or_none()
    return ZoneInfo(zone or 'UTC')


def move_autofun_pause(bind: sa.Connection, person_email: str) -> bool:
    """Pause autofun in `job_kinds_paused` where the person's preference paused it, then drop the preference from every row."""
    paused = bind.execute(
        sa.text("SELECT CAST(preferences -> 'autofun' ->> 'is_paused' AS boolean) FROM users WHERE email = :email"),
        {'email': person_email},
    ).scalar_one_or_none()
    if paused:
        bind.execute(sa.text("INSERT INTO job_kinds_paused (kind) VALUES ('autofun') ON CONFLICT (kind) DO NOTHING"))
    bind.execute(
        sa.text(
            "UPDATE users SET preferences = preferences #- '{autofun,is_paused}' WHERE preferences -> 'autofun' -> 'is_paused' IS NOT NULL"
        )
    )
    return bool(paused)


def copy_scheduler_runs(bind: sa.Connection, zone: ZoneInfo) -> int:
    """Copy every scheduler run into `jobs` as a finished row, and return how many."""
    runs = bind.execute(
        sa.text(
            'SELECT id, job_id, job_run_id, started_at, finished_at, success, error_type, error_message '
            'FROM admin.scheduler_job_runs ORDER BY started_at, id'
        )
    ).all()
    held: set[str] = set()
    copies = []
    for run in runs:
        kind = KINDS.get(run.job_id, run.job_id)
        occurrence = occurrence_of_run(kind, run.started_at, zone) if run.job_id in KINDS else None
        if occurrence in held:
            occurrence = None
        elif occurrence is not None:
            held.add(occurrence)
        error = f'{run.error_type}: {run.error_message}' if run.error_type else run.error_message
        copies.append(
            {
                'kind': kind,
                'payload': {'scheduler_job_run_id': run.id, 'job_run_id': run.job_run_id},
                'occurrence': occurrence,
                'due_at': run.started_at,
                'status': 'done' if run.success else 'failed',
                'attempt': 1,
                'failures': 0 if run.success else 1,
                'error': None if run.success else error,
                # What the audit trail named the run's writes.
                'actor': f'scheduler/{run.job_id}',
                'created_at': run.started_at,
                'claimed_at': run.started_at,
                'finished_at': run.finished_at,
            }
        )
    if copies:
        bind.execute(jobs.insert(), copies)
    return len(copies)


def upgrade() -> None:
    op.create_index('ix_jobs_occurrence', 'jobs', ['occurrence'], unique=True)
    op.create_table(
        'job_kinds_paused',
        sa.Column('kind', sa.Text(), nullable=False),
        sa.Column('paused_at', sa.DateTime(timezone=True), server_default=sa.func.now(), nullable=False),
        sa.Column('until', sa.DateTime(timezone=True), nullable=True),
        sa.PrimaryKeyConstraint('kind', name=op.f('pk_job_kinds_paused')),
    )
    bind = op.get_bind()
    person_email = get_settings().auth.person_email
    move_autofun_pause(bind, person_email)
    copy_scheduler_runs(bind, person_zone(bind, person_email))


def downgrade() -> None:
    bind = op.get_bind()
    if bind.execute(sa.text("SELECT 1 FROM job_kinds_paused WHERE kind = 'autofun'")).first():
        bind.execute(
            sa.text(
                "UPDATE users SET preferences = jsonb_set(COALESCE(preferences, '{}'), '{autofun}', "
                "COALESCE(preferences -> 'autofun', '{}') || CAST(:paused AS jsonb)) WHERE email = :email"
            ),
            {'paused': json.dumps({'is_paused': True}), 'email': get_settings().auth.person_email},
        )
    bind.execute(sa.text("DELETE FROM jobs WHERE payload -> 'scheduler_job_run_id' IS NOT NULL"))
    op.drop_table('job_kinds_paused')
    op.drop_index('ix_jobs_occurrence', table_name='jobs')

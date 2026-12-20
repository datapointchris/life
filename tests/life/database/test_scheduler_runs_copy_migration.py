"""Migration `0acf63312520` copies the scheduler's runs into `jobs`, and moves autofun's pause into `job_kinds_paused`.

pytest migrates an empty database, so `upgrade()` never meets a run there. These
run the migration's steps against rows the test inserts, inside a transaction the
test rolls back.
"""

import datetime as dt
import importlib.util
import json
from pathlib import Path

import pytest
import sqlalchemy as sa
from sqlalchemy.orm import Session

from life.api import jobs
from life.database.session import get_db_engine
from tests.environment import as_owner
from tests.utils.database import test_settings

MIGRATION = Path(__file__).parents[3] / 'life/alembic/versions/0acf63312520_run_the_daily_tasks_as_recurring_jobs.py'
PERSON_EMAIL = test_settings.auth.person_email


def load_migration():
    spec = importlib.util.spec_from_file_location('run_the_daily_tasks_as_recurring_jobs', MIGRATION)
    assert spec and spec.loader, MIGRATION
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


@pytest.fixture
def conn():
    with get_db_engine(as_owner(test_settings)).connect() as connection:
        transaction = connection.begin()
        yield connection
        transaction.rollback()


def set_preferences(conn, preferences: dict) -> None:
    conn.execute(
        sa.text('UPDATE users SET preferences = CAST(:p AS jsonb) WHERE email = :email'),
        {'p': json.dumps(preferences), 'email': PERSON_EMAIL},
    )


def insert_run(conn, job_id: str, started_at: dt.datetime, error: tuple[str, str] | None = None) -> None:
    conn.execute(
        sa.text(
            'INSERT INTO admin.scheduler_job_runs (job_id, job_run_id, started_at, finished_at, duration_seconds, success, error_type, '
            'error_message) VALUES (:job_id, :run, :started, :finished, 0.2, :success, :error_type, :error_message)'
        ),
        {
            'job_id': job_id,
            'run': 'run-1',
            'started': started_at,
            'finished': started_at + dt.timedelta(seconds=1),
            'success': error is None,
            'error_type': error[0] if error else None,
            'error_message': error[1] if error else None,
        },
    )


def test_each_copied_daily_run_holds_its_occurrence_so_the_first_tick_queues_nothing(conn):
    migration = load_migration()
    set_preferences(conn, {'timezone': 'America/New_York'})
    # 06:00 UTC is 01:00 in New York. The second autotasks run is the other color's scheduler firing too.
    insert_run(conn, 'check_and_run_autotasks', dt.datetime(2026, 12, 20, 6, 0, 0, 36000, tzinfo=dt.UTC))
    insert_run(conn, 'check_and_run_autofun', dt.datetime(2026, 12, 20, 6, 0, 0, 147000, tzinfo=dt.UTC), ('YplUnreachable', 'no answer'))
    insert_run(conn, 'check_and_run_autotasks', dt.datetime(2026, 12, 20, 6, 0, 1, tzinfo=dt.UTC))
    insert_run(conn, 'docker_prune', dt.datetime(2026, 12, 20, 8, tzinfo=dt.UTC))

    assert migration.copy_scheduler_runs(conn, migration.person_zone(conn, PERSON_EMAIL)) == 4
    jobs.queue_due_occurrences(
        Session(bind=conn, join_transaction_mode='create_savepoint'), dt.datetime(2026, 12, 20, 17, tzinfo=dt.UTC), test_settings
    )

    rows = conn.execute(
        sa.text(
            "SELECT kind, occurrence, status, error, actor FROM jobs WHERE kind IN ('autotasks', 'autofun', 'docker_prune') ORDER BY id"
        )
    ).all()
    assert [tuple(row) for row in rows] == [
        ('autotasks', 'autotasks@2026-12-20T01:00:00-05:00', 'done', None, 'scheduler/check_and_run_autotasks'),
        ('autofun', 'autofun@2026-12-20T01:00:00-05:00', 'failed', 'YplUnreachable: no answer', 'scheduler/check_and_run_autofun'),
        ('autotasks', None, 'done', None, 'scheduler/check_and_run_autotasks'),
        ('docker_prune', None, 'done', None, 'scheduler/docker_prune'),
    ]


def test_a_paused_autofun_moves_into_job_kinds_paused_and_leaves_the_preferences(conn):
    set_preferences(conn, {'autofun': {'is_paused': True, 'max_concurrent': 2}})

    assert load_migration().move_autofun_pause(conn, PERSON_EMAIL)

    preferences = conn.execute(sa.text('SELECT preferences FROM users WHERE email = :email'), {'email': PERSON_EMAIL}).scalar_one()
    assert preferences == {'autofun': {'max_concurrent': 2}}
    assert conn.execute(sa.text('SELECT kind, until FROM job_kinds_paused')).all() == [('autofun', None)]

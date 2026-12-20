"""Migration `22d50c2b8667` copies the admin row's daily-task preferences onto the person's row.

pytest migrates an empty database, so `upgrade()` never meets a row there. These
run the migration's copy against rows the test inserts, inside a transaction the
test rolls back.
"""

import importlib.util
import json
from pathlib import Path

import pytest
import sqlalchemy as sa

from life.database.session import get_db_engine
from tests.environment import as_owner
from tests.utils.database import test_settings

MIGRATION = Path(__file__).parents[3] / 'life/alembic/versions/22d50c2b8667_copy_daily_task_preferences_onto_the_person.py'
PERSON_EMAIL = test_settings.auth.person_email


def load_migration():
    spec = importlib.util.spec_from_file_location('copy_daily_task_preferences', MIGRATION)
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


def set_preferences(conn, email: str, preferences: dict) -> None:
    conn.execute(
        sa.text('UPDATE users SET preferences = CAST(:p AS jsonb) WHERE email = :email'),
        {'p': json.dumps(preferences), 'email': email},
    )


def insert_admin(conn, email: str, preferences: dict) -> None:
    conn.execute(
        sa.text(
            "INSERT INTO users (name, email, is_admin, created_on, preferences) VALUES ('admin', :email, true, now(), CAST(:p AS jsonb))"
        ),
        {'email': email, 'p': json.dumps(preferences)},
    )


def person_preferences(conn) -> dict:
    return conn.execute(sa.text('SELECT preferences FROM users WHERE email = :email'), {'email': PERSON_EMAIL}).scalar_one()


def test_the_person_gains_each_daily_task_key_it_lacks_and_keeps_its_own(conn):
    set_preferences(conn, PERSON_EMAIL, {'theme_color': 'green', 'timezone': None, 'autofun': {'max_concurrent': 1}})
    insert_admin(conn, 'cli@admin.test', {'timezone': 'Asia/Tokyo', 'autofun': {'max_concurrent': 3, 'task_window_days': 12}})

    assert load_migration().copy_daily_task_preferences(conn, PERSON_EMAIL)

    assert person_preferences(conn) == {
        'theme_color': 'green',
        'timezone': 'Asia/Tokyo',
        'autofun': {'max_concurrent': 1, 'task_window_days': 12},
    }


def test_the_copy_reads_the_first_admin_row_by_id(conn):
    set_preferences(conn, PERSON_EMAIL, {})
    insert_admin(conn, 'first@admin.test', {'timezone': 'Asia/Tokyo'})
    insert_admin(conn, 'second@admin.test', {'timezone': 'Europe/Paris'})

    load_migration().copy_daily_task_preferences(conn, PERSON_EMAIL)

    assert person_preferences(conn) == {'timezone': 'Asia/Tokyo'}


def test_the_copy_changes_nothing_without_an_admin_row(conn):
    set_preferences(conn, PERSON_EMAIL, {})

    assert not load_migration().copy_daily_task_preferences(conn, PERSON_EMAIL)

    assert person_preferences(conn) == {}


def test_the_copy_changes_nothing_without_a_person_row(conn):
    insert_admin(conn, 'cli@admin.test', {'timezone': 'Asia/Tokyo'})

    assert not load_migration().copy_daily_task_preferences(conn, 'nobody@nowhere.test')

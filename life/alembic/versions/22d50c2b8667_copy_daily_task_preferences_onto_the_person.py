"""copy the admin row's daily-task preferences onto the person, and make four users columns nullable

Revision ID: 22d50c2b8667
Revises: afbdd90516f2
Create Date: 2026-12-20 13:00:24.551362

The scheduler's daily tasks read the person's row. So `timezone` and each
`autofun` key that the admin row holds are copied onto the person's row
wherever that row lacks them. The person's row is the one whose email is
`PERSON_EMAIL`. The admin row is the lowest-id row with `is_admin` true. No
fixed id names either. With no person row, or no admin row, the copy does
nothing.

No code at this revision reads `alternative_id`, `password`, `is_admin` or
`last_login`, so a new row need not fill them.
"""

import json
from typing import Any

import sqlalchemy as sa
from alembic import op

from life.config import get_settings

# revision identifiers, used by Alembic.
revision = '22d50c2b8667'
down_revision = 'afbdd90516f2'
branch_labels = None
depends_on = None

UNREAD_COLUMNS: dict[str, sa.types.TypeEngine[Any]] = {
    'alternative_id': sa.BigInteger(),
    'password': sa.Text(),
    'is_admin': sa.Boolean(),
    'last_login': sa.DateTime(timezone=True),
}


def with_daily_task_preferences(person: dict, admin: dict) -> dict:
    """The person's preferences, with the admin's `timezone` and `autofun` keys where the person's are missing or null."""
    merged = dict(person)
    if merged.get('timezone') is None and admin.get('timezone') is not None:
        merged['timezone'] = admin['timezone']
    admin_autofun = admin.get('autofun')
    person_autofun = merged.get('autofun')
    if isinstance(admin_autofun, dict) and isinstance(person_autofun, dict | None):
        autofun = dict(person_autofun or {})
        for key, value in admin_autofun.items():
            if autofun.get(key) is None and value is not None:
                autofun[key] = value
        if autofun:
            merged['autofun'] = autofun
    return merged


def copy_daily_task_preferences(bind: sa.Connection, person_email: str) -> bool:
    """Copy onto the person's row from the first admin row, and say whether the person's row changed."""
    person = bind.execute(sa.text('SELECT id, preferences FROM users WHERE email = :email'), {'email': person_email}).first()
    admin = bind.execute(sa.text('SELECT id, preferences FROM users WHERE is_admin IS TRUE ORDER BY id LIMIT 1')).first()
    if person is None or admin is None or person.id == admin.id:
        return False
    merged = with_daily_task_preferences(person.preferences or {}, admin.preferences or {})
    if merged == (person.preferences or {}):
        return False
    bind.execute(
        sa.text('UPDATE users SET preferences = CAST(:preferences AS jsonb) WHERE id = :id'),
        {'preferences': json.dumps(merged), 'id': person.id},
    )
    return True


def upgrade() -> None:
    copy_daily_task_preferences(op.get_bind(), get_settings().auth.person_email)
    for column, existing_type in UNREAD_COLUMNS.items():
        op.alter_column('users', column, existing_type=existing_type, nullable=True)


def downgrade() -> None:
    # Postgres refuses a NOT NULL while a row holds a null, naming the column. The copied preferences stay.
    for column, existing_type in UNREAD_COLUMNS.items():
        op.alter_column('users', column, existing_type=existing_type, nullable=False)

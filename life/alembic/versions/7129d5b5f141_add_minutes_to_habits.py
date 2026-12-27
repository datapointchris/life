"""add minutes to habits

Revision ID: 7129d5b5f141
Revises: 9f62791c11ee
Create Date: 2026-12-27 00:03:33.016378

`habits.habits.minutes` is how long one day's doing of a habit takes. It is
nullable with no default, so every existing habit reads null until the person
enters its minutes. The release still serving names no such column, so it keeps
working on the new schema.
"""

import sqlalchemy as sa
from alembic import op

# revision identifiers, used by Alembic.
revision = '7129d5b5f141'
down_revision = '9f62791c11ee'
branch_labels = None
depends_on = None


def upgrade() -> None:
    op.add_column('habits', sa.Column('minutes', sa.Integer(), nullable=True), schema='habits')
    op.create_check_constraint(op.f('ck_habits_minutes_positive'), 'habits', 'minutes IS NULL OR minutes >= 1', schema='habits')


def downgrade() -> None:
    op.drop_constraint(op.f('ck_habits_minutes_positive'), 'habits', schema='habits', type_='check')
    op.drop_column('habits', 'minutes', schema='habits')

"""add the job queue and the article import batches

Revision ID: a2dd4387f469
Revises: 22d50c2b8667
Create Date: 2026-12-20 10:14:56.172232

`jobs` is life's work queue, and `article_import_batches` counts one bulk
article import's jobs as each ends. Both opt out of the audit trail, which the
reconcile after head reads from the models.
"""

import sqlalchemy as sa
from alembic import op
from sqlalchemy.dialects import postgresql

revision = 'a2dd4387f469'
down_revision = '22d50c2b8667'
branch_labels = None
depends_on = None


def upgrade() -> None:
    op.create_table(
        'jobs',
        sa.Column('id', sa.BigInteger(), sa.Identity(always=True), nullable=False),
        sa.Column('kind', sa.Text(), nullable=False),
        sa.Column('payload', postgresql.JSONB(), server_default=sa.text("'{}'::jsonb"), nullable=False),
        sa.Column('occurrence', sa.Text(), nullable=True),
        sa.Column('due_at', sa.DateTime(timezone=True), server_default=sa.func.now(), nullable=False),
        sa.Column('status', sa.Text(), server_default='queued', nullable=False),
        sa.Column('attempt', sa.Integer(), server_default='0', nullable=False),
        sa.Column('failures', sa.Integer(), server_default='0', nullable=False),
        sa.Column('claimed_by', sa.Text(), nullable=True),
        sa.Column('error', sa.Text(), nullable=True),
        sa.Column('actor', sa.Text(), nullable=True),
        sa.Column('request_id', sa.Text(), nullable=True),
        sa.Column('trace_context', postgresql.JSONB(), server_default=sa.text("'{}'::jsonb"), nullable=False),
        sa.Column('created_at', sa.DateTime(timezone=True), server_default=sa.func.now(), nullable=False),
        sa.Column('claimed_at', sa.DateTime(timezone=True), nullable=True),
        sa.Column('finished_at', sa.DateTime(timezone=True), nullable=True),
        sa.CheckConstraint("status IN ('queued', 'running', 'done', 'failed')", name=op.f('ck_jobs_status_known')),
        sa.PrimaryKeyConstraint('id', name=op.f('pk_jobs')),
    )
    op.create_index('ix_jobs_queued_due_at', 'jobs', ['due_at'], postgresql_where=sa.text("status = 'queued'"))
    op.create_index('ix_jobs_running_claimed_at', 'jobs', ['claimed_at'], postgresql_where=sa.text("status = 'running'"))

    op.create_table(
        'article_import_batches',
        sa.Column('id', postgresql.UUID(as_uuid=True), nullable=False),
        sa.Column('status', sa.Text(), server_default='queued', nullable=False),
        sa.Column('total', sa.Integer(), nullable=False),
        sa.Column('processed', sa.Integer(), server_default='0', nullable=False),
        sa.Column('succeeded', sa.Integer(), server_default='0', nullable=False),
        sa.Column('failed_count', sa.Integer(), server_default='0', nullable=False),
        sa.Column('errors', postgresql.JSONB(), server_default=sa.text("'[]'::jsonb"), nullable=False),
        sa.Column('results', postgresql.JSONB(), server_default=sa.text("'[]'::jsonb"), nullable=False),
        sa.Column('created_at', sa.DateTime(timezone=True), server_default=sa.func.now(), nullable=False),
        sa.Column('updated_at', sa.DateTime(timezone=True), server_default=sa.func.now(), nullable=False),
        sa.CheckConstraint("status IN ('queued', 'processing', 'completed')", name=op.f('ck_article_import_batches_status_known')),
        sa.PrimaryKeyConstraint('id', name=op.f('pk_article_import_batches')),
    )


def downgrade() -> None:
    op.drop_table('article_import_batches')
    op.drop_index('ix_jobs_running_claimed_at', table_name='jobs')
    op.drop_index('ix_jobs_queued_due_at', table_name='jobs')
    op.drop_table('jobs')

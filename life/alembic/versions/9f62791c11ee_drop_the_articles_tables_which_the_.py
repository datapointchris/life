"""drop the articles tables, which the content library holds

Revision ID: 9f62791c11ee
Revises: da20c22ae1b5
Create Date: 2026-12-24 22:32:10.247125

The release before this one names neither table, so the release still serving
while the next one starts keeps working on the new schema.

- `articles` held the reading list, which the content library holds now. Every
  row was imported there, and a dump of the library restored with every one.
- `article_import_batches` counted each bulk import's jobs. Nothing queues one.
- A `jobs` row of kind `article_import` names a kind that no handler claims.

Each dropped table's declaration leaves `life_audit_trail_tables`. The trail
keeps every change it recorded to either table.

There is no downgrade. The rows are only in a dump taken before this ran, and in
the content library.
"""

from alembic import op

# revision identifiers, used by Alembic.
revision = '9f62791c11ee'
down_revision = 'da20c22ae1b5'
branch_labels = None
depends_on = None


def upgrade() -> None:
    op.execute("DELETE FROM jobs WHERE kind = 'article_import'")
    op.drop_table('article_import_batches')
    op.drop_table('articles')
    op.execute(
        "DELETE FROM life_audit_trail_tables WHERE (table_schema, table_name) IN (('public', 'articles'), ('public', 'article_import_batches'))"
    )


def downgrade() -> None:
    raise NotImplementedError(
        '9f62791c11ee drops the articles and article_import_batches tables with their rows. There is no '
        'downgrade. Restore a database dump taken before it ran, as docs/production-on-k3s.md says.'
    )

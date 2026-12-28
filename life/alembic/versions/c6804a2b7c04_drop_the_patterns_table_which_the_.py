"""drop the patterns table, which the content library holds

Revision ID: c6804a2b7c04
Revises: 7129d5b5f141
Create Date: 2026-12-28 04:13:23.953126

The release before this one names the table nowhere, so the release still
serving while the next one starts keeps working on the new schema.

`patterns` held the observations noticed in passing. Each row went through
ingestion's push as a typed note labeled `pattern`, under the connector
`life-patterns-import`, and lands in the content library as a `note` on its
`patterns` list. A pattern's first part there carries the alias
`life/pattern/<id>`, and each later part `life/pattern/<id>#<n>`. On
2026-12-28 the move's second run read 26 of life's 26 patterns in the library:
26 aliases in `item_alias`, each pattern's parts joined matching its message.

The table's declaration leaves `life_audit_trail_tables`. The trail keeps every
change it recorded to the table.

There is no downgrade. The rows are only in a dump taken before this ran, and in
the content library.
"""

from alembic import op

# revision identifiers, used by Alembic.
revision = 'c6804a2b7c04'
down_revision = '7129d5b5f141'
branch_labels = None
depends_on = None


def upgrade() -> None:
    op.drop_table('patterns')
    op.execute("DELETE FROM life_audit_trail_tables WHERE (table_schema, table_name) = ('public', 'patterns')")


def downgrade() -> None:
    raise NotImplementedError(
        'c6804a2b7c04 drops the patterns table with its rows. There is no downgrade. '
        'Restore a database dump taken before it ran, as docs/production-on-k3s.md says.'
    )

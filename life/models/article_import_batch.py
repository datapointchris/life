import datetime as dt
import uuid
from typing import Any

from sqlalchemy import CheckConstraint
from sqlalchemy import DateTime
from sqlalchemy import Integer
from sqlalchemy import Text
from sqlalchemy import func
from sqlalchemy import text
from sqlalchemy.dialects import postgresql
from sqlalchemy.orm import Mapped
from sqlalchemy.orm import mapped_column

from life.database.base import Base


class ArticleImportBatch(Base):
    """One bulk article import's progress, counted as each of its `article_import` jobs ends.

    Its counters change once per job, so the table opts out of the audit trail.
    """

    __tablename__ = 'article_import_batches'
    __table_args__ = (
        CheckConstraint("status IN ('queued', 'processing', 'completed')", name='status_known'),
        {'info': {'record_changes': False}},
    )

    id: Mapped[uuid.UUID] = mapped_column(postgresql.UUID(as_uuid=True), primary_key=True)
    status: Mapped[str] = mapped_column(Text, nullable=False, server_default='queued')
    total: Mapped[int] = mapped_column(Integer, nullable=False)
    processed: Mapped[int] = mapped_column(Integer, nullable=False, server_default='0')
    succeeded: Mapped[int] = mapped_column(Integer, nullable=False, server_default='0')
    failed_count: Mapped[int] = mapped_column(Integer, nullable=False, server_default='0')
    # Each failed URL as {url, error}, and each saved one as {url, title}.
    errors: Mapped[list[dict[str, Any]]] = mapped_column(postgresql.JSONB, nullable=False, server_default=text("'[]'::jsonb"))
    results: Mapped[list[dict[str, Any]]] = mapped_column(postgresql.JSONB, nullable=False, server_default=text("'[]'::jsonb"))
    created_at: Mapped[dt.datetime] = mapped_column(DateTime(timezone=True), nullable=False, server_default=func.now())
    updated_at: Mapped[dt.datetime] = mapped_column(DateTime(timezone=True), nullable=False, server_default=func.now())

    def __repr__(self) -> str:
        return f'ArticleImportBatch(id={self.id!r}, status={self.status!r}, processed={self.processed!r}/{self.total!r})'

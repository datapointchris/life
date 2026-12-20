import datetime as dt
from typing import Any

from sqlalchemy import BigInteger
from sqlalchemy import CheckConstraint
from sqlalchemy import DateTime
from sqlalchemy import Identity
from sqlalchemy import Index
from sqlalchemy import Integer
from sqlalchemy import Text
from sqlalchemy import func
from sqlalchemy import text
from sqlalchemy.dialects import postgresql
from sqlalchemy.orm import Mapped
from sqlalchemy.orm import mapped_column

from life.database.base import Base


class Job(Base):
    """One unit of work in life's queue, which a worker thread in each API process claims.

    `life/api/jobs.py` claims, runs and sweeps the rows. Each claim, finish and
    retry is a write, so the table opts out of the audit trail. The writes a job's
    handler makes are audited under the job's `actor`.
    """

    __tablename__ = 'jobs'
    __table_args__ = (
        CheckConstraint("status IN ('queued', 'running', 'done', 'failed')", name='status_known'),
        Index('ix_jobs_queued_due_at', 'due_at', postgresql_where=text("status = 'queued'")),
        Index('ix_jobs_running_claimed_at', 'claimed_at', postgresql_where=text("status = 'running'")),
        # Not partial, so an `ON CONFLICT (occurrence)` infers it. Nulls never conflict, so work queued once is never refused.
        Index('ix_jobs_occurrence', 'occurrence', unique=True),
        {'info': {'record_changes': False}},
    )

    id: Mapped[int] = mapped_column(BigInteger, Identity(always=True), primary_key=True)
    kind: Mapped[str] = mapped_column(Text, nullable=False)
    payload: Mapped[dict[str, Any]] = mapped_column(postgresql.JSONB, nullable=False, server_default=text("'{}'::jsonb"))
    # Which run of a recurring kind the row stands for, as `occurrence_name` in `life/api/jobs.py` writes it.
    # Work queued once, and a run started by hand, leave it null.
    occurrence: Mapped[str | None] = mapped_column(Text, nullable=True)
    due_at: Mapped[dt.datetime] = mapped_column(DateTime(timezone=True), nullable=False, server_default=func.now())
    status: Mapped[str] = mapped_column(Text, nullable=False, server_default='queued')
    # The claims made so far. The one running now is this number, and only that run may end the row.
    attempt: Mapped[int] = mapped_column(Integer, nullable=False, server_default='0')
    # The runs that raised, or whose worker stopped answering. A wait the far end asked for and a hand-back count none.
    failures: Mapped[int] = mapped_column(Integer, nullable=False, server_default='0')
    # The process that made the latest claim, as host:pid, so a stopping worker hands back what it holds.
    claimed_by: Mapped[str | None] = mapped_column(Text, nullable=True)
    error: Mapped[str | None] = mapped_column(Text, nullable=True)
    actor: Mapped[str | None] = mapped_column(Text, nullable=True)
    request_id: Mapped[str | None] = mapped_column(Text, nullable=True)
    # The W3C headers of the request that queued the job, so its run is a span under that request.
    trace_context: Mapped[dict[str, str]] = mapped_column(postgresql.JSONB, nullable=False, server_default=text("'{}'::jsonb"))
    created_at: Mapped[dt.datetime] = mapped_column(DateTime(timezone=True), nullable=False, server_default=func.now())
    claimed_at: Mapped[dt.datetime | None] = mapped_column(DateTime(timezone=True), nullable=True)
    finished_at: Mapped[dt.datetime | None] = mapped_column(DateTime(timezone=True), nullable=True)

    def __repr__(self) -> str:
        return f'Job(id={self.id!r}, kind={self.kind!r}, status={self.status!r}, attempt={self.attempt!r})'


class JobKindPause(Base):
    """A recurring kind that the queue's tick leaves unqueued. A row means paused, until `until` passes.

    A pause with no `until` holds until it is resumed, which deletes the row.
    """

    __tablename__ = 'job_kinds_paused'

    kind: Mapped[str] = mapped_column(Text, primary_key=True)
    paused_at: Mapped[dt.datetime] = mapped_column(DateTime(timezone=True), nullable=False, server_default=func.now())
    until: Mapped[dt.datetime | None] = mapped_column(DateTime(timezone=True), nullable=True)

    def __repr__(self) -> str:
        return f'JobKindPause(kind={self.kind!r}, until={self.until!r})'

"""The bulk article import: one `article_import` job per URL, counted into its batch as each ends.

A job's payload is `{"batch_id", "url", "notes"}`. Its batch is the row in
`article_import_batches` with that id. The batch and its jobs are written in one
transaction. The queue deletes each job BATCH_TTL after it ends, and the batch
BATCH_TTL after it completes.

Each API process runs its own worker, and two releases run side by side during a
deploy, so several workers finish one batch's jobs at once. Each counter
therefore changes in one UPDATE, as `processed = processed + 1` and an append to
the `jsonb` array. A read, then a write, would lose a count.
"""

import datetime as dt
import uuid
from typing import Any

import structlog
from opentelemetry import propagate
from opentelemetry import trace
from sqlalchemy import case
from sqlalchemy import delete
from sqlalchemy import func
from sqlalchemy import literal
from sqlalchemy import update
from sqlalchemy.dialects import postgresql
from sqlalchemy.orm import Session

from life import models
from life.services.article_creation import ArticleAlreadyExists
from life.services.article_creation import save_article_from_url
from life.services.outbound_http import DEFAULT_TIMEOUT
from life.services.outbound_http import PageStatusError
from life.services.url_extraction import PageUnreadable
from life.services.ypl_client import DETAILS_TIMEOUT_SECONDS
from life.services.ypl_client import YplClient
from life.services.ypl_client import YplError
from life.services.ypl_client import YplRefused
from life.services.ypl_client import YplUnreachable
from life.util import clean_url

logger = structlog.get_logger()

KIND = 'article_import'
BATCH_TTL = dt.timedelta(days=1)
# The import's slowest read by its own timeouts: a page under DEFAULT_TIMEOUT, or a YouTube URL's details through ypl.
ARTICLE_IMPORT_DEADLINE = dt.timedelta(seconds=max(DEFAULT_TIMEOUT, YplClient.longest_request_seconds(DETAILS_TIMEOUT_SECONDS)))


def worth_retrying(error: Exception) -> bool:
    """Whether asking again at once could give a different answer.

    A page that is not the article, a duplicate and a 4xx stay the same on a
    second request. ypl answering at all says when to ask again, which
    `wait_asked` reads, or that the answer will not change. A dropped connection
    or a 5xx can pass, so those are retried, ypl's included.
    """
    if isinstance(error, PageUnreadable | ArticleAlreadyExists):
        return False
    if isinstance(error, YplError):
        return isinstance(error, YplUnreachable)
    return not (isinstance(error, PageStatusError) and error.status_code < 500)


def wait_asked(error: Exception) -> dt.timedelta | None:
    """The wait ypl asked for when it refused a read for now, from its `Retry-After`."""
    if isinstance(error, YplRefused) and error.retry_after is not None:
        return dt.timedelta(seconds=error.retry_after)
    return None


def enqueue_bulk_import(session: Session, urls: list[str], notes_map: dict[str, str] | None = None, *, actor: str) -> str:
    """Queue one job per URL and their batch, and return the batch's id.

    Each job carries `actor`, the request's id and its trace headers, so its
    writes are audited under them and its run is a span under the request.
    """
    batch_id = uuid.uuid4()
    notes_map = notes_map or {}
    request_id = structlog.contextvars.get_contextvars().get('request_id')
    trace_context: dict[str, str] = {}
    propagate.inject(trace_context)

    session.add(models.ArticleImportBatch(id=batch_id, total=len(urls)))
    session.add_all(
        models.Job(
            kind=KIND,
            payload={'batch_id': str(batch_id), 'url': clean_url(url.strip()), 'notes': notes_map.get(url)},
            actor=actor,
            request_id=request_id,
            trace_context=trace_context,
        )
        for url in urls
    )
    session.commit()

    logger.info('bulk_import_enqueued', batch_id=str(batch_id), count=len(urls))
    return str(batch_id)


def batch_status(session: Session, batch_id: str) -> dict[str, Any] | None:
    """A batch's progress, or None when no batch has that id."""
    try:
        key = uuid.UUID(batch_id)
    except ValueError:
        return None
    batch = session.get(models.ArticleImportBatch, key)
    if batch is None:
        return None
    return {
        'batch_id': str(batch.id),
        'status': batch.status,
        'total': batch.total,
        'processed': batch.processed,
        'succeeded': batch.succeeded,
        'failed_count': batch.failed_count,
        'errors': batch.errors,
        'results': batch.results,
        'created_at': batch.created_at.isoformat(),
        'updated_at': batch.updated_at.isoformat(),
    }


def run_article_import(session: Session, job: models.Job) -> None:
    """Save the job's URL, and count it into its batch in the transaction that ends the job."""
    batch_id, url = uuid.UUID(job.payload['batch_id']), job.payload['url']
    trace.get_current_span().set_attributes({'article_import.batch_id': str(batch_id), 'url.full': url})
    batch = models.ArticleImportBatch
    session.execute(update(batch).where(batch.id == batch_id, batch.status == 'queued').values(status='processing', updated_at=func.now()))
    session.commit()
    article = save_article_from_url(url, job.payload.get('notes'), session)
    count_one_ended(session, batch_id, succeeded=batch.succeeded + 1, results=appended(batch.results, {'url': url, 'title': article.title}))


def count_failure(session: Session, job: models.Job, error: str) -> None:
    """Count a URL that will not be tried again into its batch, in the transaction that fails its job."""
    batch = models.ArticleImportBatch
    failed = {'url': job.payload['url'], 'error': error}
    count_one_ended(session, uuid.UUID(job.payload['batch_id']), failed_count=batch.failed_count + 1, errors=appended(batch.errors, failed))


def count_one_ended(session: Session, batch_id: uuid.UUID, **outcome: Any) -> None:
    """Count one ended job into its batch, completing the batch with its last."""
    batch = models.ArticleImportBatch
    processed = batch.processed + 1
    status = case((processed >= batch.total, 'completed'), else_='processing')
    session.execute(update(batch).where(batch.id == batch_id).values(processed=processed, status=status, updated_at=func.now(), **outcome))


def appended(column: Any, entry: dict[str, str]) -> Any:
    return column.op('||')(literal([entry], postgresql.JSONB))


def delete_finished_batches(session: Session, now: dt.datetime) -> None:
    """Delete each batch that completed more than BATCH_TTL ago, in the queue's idle pass."""
    batch = models.ArticleImportBatch
    session.execute(delete(batch).where(batch.status == 'completed', batch.updated_at < now - BATCH_TTL))

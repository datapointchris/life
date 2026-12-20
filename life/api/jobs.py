"""life's work queue: rows in `jobs`, which a worker thread in each API process claims.

A claim takes the oldest due row `FOR UPDATE SKIP LOCKED`, so two workers never
take one row, and commits it `running` at once. The handler then runs outside
any lock. When a process dies mid-job, its row stays `running`. The sweep finds
it past STALE_CLAIM and queues it again while `attempt` is under MAX_ATTEMPTS,
or fails it, so a job that kills its process cannot loop.

Each kind's `deadline` is the longest one run takes by its handler's own
timeouts, and stays under STALE_CLAIM. Python cannot stop a thread, so a slow
job is never ended from outside: the sweep would otherwise read it as dead and
start a second run beside it. A run ends its row only while the row still holds
that run's claim, which its `attempt` names.
"""

import datetime as dt
import threading
from collections.abc import Callable
from collections.abc import Iterator
from contextlib import contextmanager
from dataclasses import dataclass

import structlog
from opentelemetry import propagate
from opentelemetry import trace
from opentelemetry.instrumentation.utils import suppress_instrumentation
from opentelemetry.trace import SpanKind
from opentelemetry.trace import StatusCode
from sqlalchemy import func
from sqlalchemy import select
from sqlalchemy import update
from sqlalchemy.orm import Session

from life import models
from life.api import bulk_article_import
from life.config import Settings
from life.database.session import create_session
from life.models.record_change import bind_actor

logger = structlog.get_logger()
tracer = trace.get_tracer(__name__)

MAX_ATTEMPTS = 2
STALE_CLAIM = dt.timedelta(minutes=10)
QUEUE_WAIT_SECONDS = 5
ERROR_WAIT_SECONDS = 2
WORKER_DIED = f'the worker running it stopped before it ended, on each of {MAX_ATTEMPTS} attempts'


def never_retry(error: Exception) -> bool:
    return False


def nothing_to_count(session: Session, job: models.Job, error: str) -> None:
    pass


@dataclass(frozen=True)
class JobKind:
    """How the queue runs one kind of job.

    `run` does the work, and its uncommitted writes commit with the row's `done`.
    `failed` writes what a failure means, in the transaction that fails the row.
    """

    run: Callable[[Session, models.Job], None]
    deadline: dt.timedelta
    worth_retrying: Callable[[Exception], bool] = never_retry
    failed: Callable[[Session, models.Job, str], None] = nothing_to_count


HANDLERS: dict[str, JobKind] = {
    bulk_article_import.KIND: JobKind(
        run=bulk_article_import.run_article_import,
        deadline=bulk_article_import.ARTICLE_IMPORT_DEADLINE,
        worth_retrying=bulk_article_import.worth_retrying,
        failed=bulk_article_import.count_failure,
    ),
}


@contextmanager
def queue_session(settings: Settings) -> Iterator[Session]:
    """A session whose rows keep their values past a commit, so a claimed job reads without a query."""
    with create_session(settings) as session:
        session.expire_on_commit = False
        yield session


def claim(session: Session, now: dt.datetime) -> models.Job | None:
    """Take the oldest due job of a kind this process runs, and commit it `running`."""
    job = session.scalars(
        select(models.Job)
        .where(models.Job.status == 'queued', models.Job.due_at <= now, models.Job.kind.in_(list(HANDLERS)))
        .order_by(models.Job.due_at, models.Job.id)
        .limit(1)
        .with_for_update(skip_locked=True)
    ).one_or_none()
    if job is not None:
        job.status, job.claimed_at, job.attempt = 'running', now, job.attempt + 1
    session.commit()
    return job


def run(session: Session, job: models.Job) -> None:
    """Run a claimed job under the trace and the actor of the request that queued it, then end its row."""
    kind = HANDLERS[job.kind]
    attempt = job.attempt
    parent = propagate.extract(job.trace_context)
    attributes: dict[str, str | int] = {'job.id': job.id, 'job.kind': job.kind, 'job.attempt': attempt}
    with (
        tracer.start_as_current_span(job.kind, context=parent, kind=SpanKind.CONSUMER, attributes=attributes) as span,
        structlog.contextvars.bound_contextvars(request_id=job.request_id, job_id=job.id, job_kind=job.kind),
    ):
        if job.actor:
            bind_actor(session, job.actor)
        try:
            kind.run(session, job)
        except Exception as error:
            session.rollback()
            span.record_exception(error)
            span.set_status(StatusCode.ERROR)
            retrying = attempt < MAX_ATTEMPTS and kind.worth_retrying(error)
            logger.warning('job_failed', attempt=attempt, retrying=retrying, error=str(error))
            end(session, job, attempt, 'queued' if retrying else 'failed', str(error))
        else:
            end(session, job, attempt, 'done')


def end(session: Session, job: models.Job, attempt: int, status: str, error: str | None = None) -> None:
    """Write how one claim ended, only while the row still holds that claim.

    A row the sweep took back belongs to a later claim, so this run's writes roll back.
    """
    # A retry goes behind the jobs already due, and only an ending is a finish.
    timing = {'due_at': func.now()} if status == 'queued' else {'finished_at': func.now()}
    ended = session.scalar(
        update(models.Job)
        .where(models.Job.id == job.id, models.Job.status == 'running', models.Job.attempt == attempt)
        .values(status=status, error=error, **timing)
        .returning(models.Job.id)
        .execution_options(synchronize_session=False)
    )
    if ended is None:
        session.rollback()
        logger.warning('job_claim_lost', attempt=attempt, status=status)
        return
    if status == 'failed' and error is not None:
        HANDLERS[job.kind].failed(session, job, error)
    session.commit()


def run_one(session: Session, now: dt.datetime) -> bool:
    """Run the next due job, if one is due. The claim makes no span, so an empty poll leaves no trace."""
    with suppress_instrumentation():
        job = claim(session, now)
    if job is None:
        return False
    run(session, job)
    return True


def sweep(session: Session, now: dt.datetime) -> None:
    """Queue again each job left `running` past STALE_CLAIM, whose process died, or fail it at MAX_ATTEMPTS."""
    stale = session.scalars(
        select(models.Job)
        .where(models.Job.status == 'running', models.Job.claimed_at < now - STALE_CLAIM, models.Job.kind.in_(list(HANDLERS)))
        .with_for_update(skip_locked=True)
    ).all()
    for job in stale:
        if job.attempt < MAX_ATTEMPTS:
            job.status, job.due_at = 'queued', now
        else:
            job.status, job.error, job.finished_at = 'failed', WORKER_DIED, now
            HANDLERS[job.kind].failed(session, job, WORKER_DIED)
        logger.warning('job_claim_expired', job_id=job.id, job_kind=job.kind, attempt=job.attempt, status=job.status)
    session.commit()


def idle_pass(session: Session, now: dt.datetime) -> None:
    """What a worker does when no job is due. It makes no span, because every worker runs it every few seconds."""
    with suppress_instrumentation():
        sweep(session, now)
        bulk_article_import.delete_finished_batches(session, now)


class JobWorker:
    """One daemon thread per API process, which runs due jobs and otherwise sweeps and waits."""

    def __init__(self, settings: Settings):
        self.settings = settings
        self._stop_event = threading.Event()
        self._thread: threading.Thread | None = None

    def start(self) -> None:
        self._thread = threading.Thread(target=self._run, daemon=True, name='job-worker')
        self._thread.start()
        logger.info('job_worker_started')

    def stop(self) -> None:
        self._stop_event.set()
        if self._thread:
            self._thread.join(timeout=10)
        logger.info('job_worker_stopped')

    def _run(self) -> None:
        """Poll until stopped. An error waits and tries again, so the worker outlives a database not yet ready."""
        while not self._stop_event.is_set():
            try:
                with queue_session(self.settings) as session:
                    if run_one(session, dt.datetime.now(dt.UTC)):
                        continue
                    idle_pass(session, dt.datetime.now(dt.UTC))
                wait = QUEUE_WAIT_SECONDS
            except Exception:
                logger.exception('job_worker_error')
                wait = ERROR_WAIT_SECONDS
            self._stop_event.wait(timeout=wait)

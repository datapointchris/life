"""life's work queue: rows in `jobs`, which a worker thread in each API process claims.

A claim takes the oldest due row `FOR UPDATE SKIP LOCKED`, so two workers never
take one row, and commits it `running` at once. The handler then runs outside
any lock. Each kind declares its own policy as a `JobKind` in HANDLERS, so the
code here names no kind.

`attempt` numbers the claims, and only the run holding the latest may end the
row. `failures` counts the runs that raised and the claims that lapsed, and the
kind's `max_failures` of them end the job. A wait the far end asked for and a
hand-back from a stopping worker count none, so a deploy never reads as a
failure.

A worker told to stop hands back what it holds at once. A process that dies
instead leaves its row `running`, and the sweep takes it back once the claim
outlives the kind's lease. The lease is the kind's deadline plus CLAIM_MARGIN.
Python cannot stop a thread, so a slow run is never ended from outside: the
sweep would otherwise read it as dead and start a second run beside it.
"""

import datetime as dt
import os
import socket
import threading
from collections.abc import Callable
from collections.abc import Iterator
from contextlib import contextmanager
from dataclasses import dataclass
from typing import Any

import structlog
from opentelemetry import propagate
from opentelemetry import trace
from opentelemetry.instrumentation.utils import suppress_instrumentation
from opentelemetry.trace import SpanKind
from opentelemetry.trace import StatusCode
from sqlalchemy import delete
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

QUEUE_WAIT_SECONDS = 5
ERROR_WAIT_SECONDS = 2
# A stopping worker lets its job end on its own this long, then hands it back.
STOP_WAIT_SECONDS = 3
# httpx bounds each connect and each read rather than a whole request, so a run can outlast its
# deadline, and each pod reads its own clock.
CLAIM_MARGIN = dt.timedelta(minutes=5)
WORKER_DIED = 'the worker running it stopped before the job ended'


def never_retry(error: Exception) -> bool:
    return False


def no_wait_asked(error: Exception) -> dt.timedelta | None:
    return None


def nothing_to_count(session: Session, job: models.Job, error: str) -> None:
    pass


def nothing_kept_beside(session: Session, now: dt.datetime) -> None:
    pass


@dataclass(frozen=True)
class JobKind:
    """How the queue runs one kind of job, and how long it keeps what the job leaves.

    `run` does the work, and its uncommitted writes commit with the row's `done`.
    `deadline` is the longest one run takes by its own timeouts.
    `kept` is how long a done or failed row stays.
    `max_failures` failures end the job, and before that `worth_retrying` picks the errors worth another run.
    `wait_asked` reads the wait an error asks for, such as a `Retry-After`. The job then runs again after
    that wait, with no failure counted, until it is `stops_waiting_after` old.
    `failed` writes what a failure means, in the transaction that fails the row.
    `housekeep` deletes what the kind keeps beside its rows, on an idle pass.
    """

    run: Callable[[Session, models.Job], None]
    deadline: dt.timedelta
    kept: dt.timedelta
    max_failures: int
    worth_retrying: Callable[[Exception], bool] = never_retry
    wait_asked: Callable[[Exception], dt.timedelta | None] = no_wait_asked
    stops_waiting_after: dt.timedelta = dt.timedelta(0)
    failed: Callable[[Session, models.Job, str], None] = nothing_to_count
    housekeep: Callable[[Session, dt.datetime], None] = nothing_kept_beside

    @property
    def lease(self) -> dt.timedelta:
        """How long a claim stays live with no ending. Past it, the sweep takes the worker for dead."""
        return self.deadline + CLAIM_MARGIN


HANDLERS: dict[str, JobKind] = {
    bulk_article_import.KIND: JobKind(
        run=bulk_article_import.run_article_import,
        deadline=bulk_article_import.ARTICLE_IMPORT_DEADLINE,
        kept=bulk_article_import.BATCH_TTL,
        max_failures=2,
        worth_retrying=bulk_article_import.worth_retrying,
        wait_asked=bulk_article_import.wait_asked,
        stops_waiting_after=dt.timedelta(hours=1),
        failed=bulk_article_import.count_failure,
        housekeep=bulk_article_import.delete_finished_batches,
    ),
}


def this_process() -> str:
    """The name a worker claims under, as host:pid. In k3s the host is the pod."""
    return f'{socket.gethostname()}:{os.getpid()}'


@contextmanager
def queue_session(settings: Settings) -> Iterator[Session]:
    """A session whose rows keep their values past a commit, so a claimed job reads without a query."""
    with create_session(settings) as session:
        session.expire_on_commit = False
        yield session


def claim(session: Session, now: dt.datetime, worker: str) -> models.Job | None:
    """Take the oldest due job of a kind this process runs, and commit it `running` under `worker`.

    The row is read as locked, never from the session's earlier copy, because an
    ending writes past the session and a stale copy would leave `running` unwritten.
    """
    job = session.scalars(
        select(models.Job)
        .where(models.Job.status == 'queued', models.Job.due_at <= now, models.Job.kind.in_(list(HANDLERS)))
        .order_by(models.Job.due_at, models.Job.id)
        .limit(1)
        .with_for_update(skip_locked=True)
        .execution_options(populate_existing=True)
    ).one_or_none()
    if job is not None:
        job.status, job.claimed_at, job.claimed_by, job.attempt = 'running', now, worker, job.attempt + 1
    session.commit()
    return job


def run(session: Session, job: models.Job) -> None:
    """Run a claimed job under the trace and the actor of the request that queued it, then end its row."""
    attempt = job.attempt
    parent = propagate.extract(job.trace_context)
    attributes: dict[str, str | int] = {'job.id': job.id, 'job.kind': job.kind, 'job.attempt': attempt, 'job.failures': job.failures}
    with (
        tracer.start_as_current_span(job.kind, context=parent, kind=SpanKind.CONSUMER, attributes=attributes) as span,
        structlog.contextvars.bound_contextvars(request_id=job.request_id, job_id=job.id, job_kind=job.kind),
    ):
        if job.actor:
            bind_actor(session, job.actor)
        try:
            HANDLERS[job.kind].run(session, job)
        except Exception as error:
            session.rollback()
            span.record_exception(error)
            span.set_status(StatusCode.ERROR)
            end_after(session, job, attempt, error)
        else:
            end(session, job, attempt, status='done', finished_at=func.now())


def end_after(session: Session, job: models.Job, attempt: int, error: Exception) -> None:
    """Queue the job again after the wait it was asked for, or after a failure worth retrying, or fail it."""
    kind = HANDLERS[job.kind]
    wait = kind.wait_asked(error)
    if wait is not None and dt.datetime.now(dt.UTC) + wait <= job.created_at + kind.stops_waiting_after:
        logger.info('job_waits', attempt=attempt, wait_seconds=wait.total_seconds(), error=str(error))
        end(session, job, attempt, status='queued', error=str(error), due_at=func.now() + wait)
        return
    failures = job.failures + 1
    retrying = failures < kind.max_failures and kind.worth_retrying(error)
    logger.warning('job_failed', attempt=attempt, failures=failures, retrying=retrying, error=str(error))
    # A retry goes behind the jobs already due, and only an ending is a finish.
    timing = {'due_at': func.now()} if retrying else {'finished_at': func.now()}
    end(session, job, attempt, status='queued' if retrying else 'failed', error=str(error), failures=failures, **timing)


def end(session: Session, job: models.Job, attempt: int, **row: Any) -> None:
    """Write how one claim ended, only while the row still holds that claim.

    A row that the sweep took back or a stopping worker handed back belongs to a
    later claim, so this run's writes roll back.
    """
    ended = session.scalar(
        update(models.Job)
        .where(models.Job.id == job.id, models.Job.status == 'running', models.Job.attempt == attempt)
        .values(**row)
        .returning(models.Job.id)
        .execution_options(synchronize_session=False)
    )
    if ended is None:
        session.rollback()
        logger.warning('job_claim_lost', attempt=attempt, status=row['status'])
        return
    if row['status'] == 'failed':
        HANDLERS[job.kind].failed(session, job, row['error'])
    session.commit()


def run_one(session: Session, now: dt.datetime, worker: str) -> bool:
    """Run the next due job, if one is due. The claim makes no span, so an empty poll leaves no trace."""
    with suppress_instrumentation():
        job = claim(session, now, worker)
    if job is None:
        return False
    run(session, job)
    return True


def sweep(session: Session, now: dt.datetime) -> None:
    """Take back each claim that outlived its kind's lease, whose worker died, counting it a failure."""
    for name, kind in HANDLERS.items():
        lapsed = session.scalars(
            select(models.Job)
            .where(models.Job.kind == name, models.Job.status == 'running', models.Job.claimed_at < now - kind.lease)
            .with_for_update(skip_locked=True)
            .execution_options(populate_existing=True)
        ).all()
        for job in lapsed:
            job.failures += 1
            if job.failures < kind.max_failures:
                job.status, job.due_at = 'queued', now
            else:
                job.status, job.error, job.finished_at = 'failed', WORKER_DIED, now
                kind.failed(session, job, WORKER_DIED)
            logger.warning(
                'job_claim_expired',
                job_id=job.id,
                job_kind=name,
                claimed_by=job.claimed_by,
                attempt=job.attempt,
                failures=job.failures,
                status=job.status,
            )
    session.commit()


def delete_finished(session: Session, now: dt.datetime) -> None:
    """Delete each kind's done and failed rows once they are older than its `kept`, and what it keeps beside them."""
    for name, kind in HANDLERS.items():
        finished = (models.Job.kind == name, models.Job.status.in_(('done', 'failed')), models.Job.finished_at < now - kind.kept)
        session.execute(delete(models.Job).where(*finished))
        kind.housekeep(session, now)
    session.commit()


def idle_pass(session: Session, now: dt.datetime) -> None:
    """What a worker does when no job is due. It makes no span, because every worker runs it every few seconds."""
    with suppress_instrumentation():
        sweep(session, now)
        delete_finished(session, now)


def hand_back(session: Session, worker: str) -> None:
    """Queue again each job that `worker` holds, in its place and with no failure counted."""
    handed = session.scalars(
        update(models.Job)
        .where(models.Job.status == 'running', models.Job.claimed_by == worker)
        .values(status='queued')
        .returning(models.Job.id)
        .execution_options(synchronize_session=False)
    ).all()
    session.commit()
    if handed:
        logger.info('job_handed_back', worker=worker, job_ids=list(handed))


class JobWorker:
    """One daemon thread per API process, which runs due jobs and otherwise sweeps and waits."""

    def __init__(self, settings: Settings):
        self.settings = settings
        self.name = this_process()
        self._stop_event = threading.Event()
        self._thread: threading.Thread | None = None

    def start(self) -> None:
        self._thread = threading.Thread(target=self._run, daemon=True, name='job-worker')
        self._thread.start()
        logger.info('job_worker_started', worker=self.name)

    def stop(self) -> None:
        """Let a running job end for a moment, then hand back what is still claimed. The sweep covers a failed hand-back."""
        self._stop_event.set()
        if self._thread:
            self._thread.join(timeout=STOP_WAIT_SECONDS)
        try:
            with queue_session(self.settings) as session:
                hand_back(session, self.name)
        except Exception:
            logger.exception('job_hand_back_error', worker=self.name)
        logger.info('job_worker_stopped', worker=self.name)

    def _run(self) -> None:
        """Poll until stopped. An error waits and tries again, so the worker outlives a database not yet ready."""
        while not self._stop_event.is_set():
            try:
                with queue_session(self.settings) as session:
                    if run_one(session, dt.datetime.now(dt.UTC), self.name):
                        continue
                    idle_pass(session, dt.datetime.now(dt.UTC))
                wait = QUEUE_WAIT_SECONDS
            except Exception:
                logger.exception('job_worker_error')
                wait = ERROR_WAIT_SECONDS
            self._stop_event.wait(timeout=wait)

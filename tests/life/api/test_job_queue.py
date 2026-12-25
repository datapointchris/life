"""The queue across workers. Each worker is its own session, so every claim commits where the others see it."""

import datetime as dt
from unittest.mock import patch

import pytest
from sqlalchemy import delete
from sqlalchemy import func
from sqlalchemy import select
from sqlalchemy import text
from sqlalchemy import update

from life import models
from life.api import jobs
from life.services.ypl_client import YplRefused
from tests.utils.database import database_now
from tests.utils.database import test_settings

KIND = 'queue_stand_in'
URLS = ['https://example.com/first', 'https://example.com/second']
BUSY = YplRefused(503, 'door_busy', 'ypl is busy', retry_after=30)


def refused(session, job):
    raise BUSY


def waited(error):
    if isinstance(error, YplRefused) and error.retry_after is not None:
        return dt.timedelta(seconds=error.retry_after)
    return None


@pytest.fixture
def failures():
    """A kind with a retry budget and a wait it may be asked for, and the failures it was told of."""
    told: list[tuple[str, str]] = []
    kind = jobs.JobKind(
        run=refused,
        deadline=dt.timedelta(minutes=2),
        kept=None,
        max_failures=2,
        wait_asked=waited,
        stops_waiting_after=dt.timedelta(hours=1),
        failed=lambda session, job, error: told.append((job.payload['url'], error)),
    )
    with patch.dict(jobs.HANDLERS, {KIND: kind}), jobs.queue_session(test_settings) as session:
        session.add_all(models.Job(kind=KIND, payload={'url': url}, actor='queue@example.com') for url in URLS)
        session.commit()
        yield told
        session.execute(delete(models.Job).where(models.Job.kind == KIND))
        session.commit()


def state_of(session, job: models.Job) -> tuple[str, int, int]:
    """The row's status, claim number and failures."""
    row = select(models.Job.status, models.Job.attempt, models.Job.failures).where(models.Job.id == job.id)
    return session.execute(row).one()._tuple()


def test_two_workers_claim_apart_and_a_dropped_claim_returns(failures):
    now = database_now()
    lease = jobs.HANDLERS[KIND].lease
    with (
        jobs.queue_session(test_settings) as first_worker,
        jobs.queue_session(test_settings) as second_worker,
        jobs.queue_session(test_settings) as sweeper,
    ):
        first_worker.scalars(select(models.Job).where(models.Job.kind == KIND).order_by(models.Job.id).limit(1).with_for_update()).one()
        # A claim that waited on the locked row would fail here rather than hang the suite.
        second_worker.execute(text("SET LOCAL lock_timeout = '2s'"))
        claimed = jobs.claim(second_worker, now, 'second')
        assert claimed is not None and claimed.payload['url'] == URLS[1], 'the second worker took the row the first was claiming'
        first_worker.rollback()
        dropped = jobs.claim(first_worker, now, 'first')
        assert dropped is not None and dropped.payload['url'] == URLS[0]

        jobs.sweep(sweeper, now + lease - dt.timedelta(seconds=1))
        assert state_of(sweeper, dropped) == ('running', 1, 0), 'a live job inside its lease keeps its claim'
        jobs.sweep(sweeper, now + lease + dt.timedelta(seconds=1))
        assert state_of(sweeper, dropped) == ('queued', 1, 1), "a dead worker's job is queued again, counted a failure"

        later = now + lease + dt.timedelta(seconds=2)
        retried = jobs.claim(second_worker, later, 'second')
        assert retried is not None and (retried.id, retried.attempt) == (dropped.id, 2)
        jobs.end(first_worker, dropped, 1, status='done', finished_at=func.now())
        assert state_of(sweeper, dropped) == ('running', 2, 1), 'a run whose claim was taken back writes nothing'

        jobs.sweep(sweeper, later + lease + dt.timedelta(seconds=1))
        assert state_of(sweeper, dropped) == ('failed', 2, 2), 'a job that keeps killing its worker ends failed'
        assert failures == [(URLS[0], jobs.WORKER_DIED)]


def test_a_hand_back_and_a_wait_ypl_asked_for_spend_no_failure_until_the_wait_runs_out(failures):
    now = database_now()
    with jobs.queue_session(test_settings) as worker:
        held = jobs.claim(worker, now, 'stopping')
        assert held is not None
        jobs.hand_back(worker, 'stopping')
        jobs.end(worker, held, 1, status='done', finished_at=func.now())
        assert state_of(worker, held) == ('queued', 1, 0), 'a hand-back counts no failure, and the run it cut short ends nothing'

        assert jobs.run_one(worker, now, 'next')
        assert state_of(worker, held) == ('queued', 2, 0), 'the handed-back job runs next, and a wait it was asked for counts no failure'
        due_at = worker.scalars(select(models.Job.due_at).where(models.Job.id == held.id)).one()
        assert due_at > now + dt.timedelta(seconds=25)

        worker.execute(update(models.Job).where(models.Job.id == held.id).values(created_at=now - dt.timedelta(hours=2)))
        others = (models.Job.kind == KIND, models.Job.id != held.id)
        worker.execute(update(models.Job).where(*others).values(due_at=now + dt.timedelta(days=1)))
        worker.commit()
        assert jobs.run_one(worker, due_at, 'next')
        assert state_of(worker, held) == ('failed', 3, 1), "past its kind's stops_waiting_after, the refusal is a failure"

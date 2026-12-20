"""The queue across workers. Each worker is its own session, so every claim commits where the others see it."""

import datetime as dt
import uuid

import pytest
from sqlalchemy import delete
from sqlalchemy import select
from sqlalchemy import text

from life import models
from life.api import jobs
from life.api.bulk_article_import import batch_status
from life.api.bulk_article_import import enqueue_bulk_import
from tests.utils.database import test_settings

URLS = ['https://example.com/first', 'https://example.com/second']


@pytest.fixture
def batch_id():
    with jobs.queue_session(test_settings) as session:
        batch_id = enqueue_bulk_import(session, URLS, actor='importer@example.com')
        yield batch_id
        session.execute(delete(models.Job).where(models.Job.payload['batch_id'].astext == batch_id))
        session.execute(delete(models.ArticleImportBatch).where(models.ArticleImportBatch.id == uuid.UUID(batch_id)))
        session.commit()


def state_of(session, job: models.Job) -> tuple[str, int]:
    return session.execute(select(models.Job.status, models.Job.attempt).where(models.Job.id == job.id)).one()._tuple()


@pytest.mark.parametrize('kind', jobs.HANDLERS)
def test_each_kind_ends_by_its_deadline_before_its_claim_goes_stale(kind):
    assert jobs.HANDLERS[kind].deadline < jobs.STALE_CLAIM


def test_two_workers_claim_apart_and_a_dropped_claim_returns(batch_id):
    now = dt.datetime.now(dt.UTC)
    with (
        jobs.queue_session(test_settings) as first_worker,
        jobs.queue_session(test_settings) as second_worker,
        jobs.queue_session(test_settings) as sweeper,
    ):
        first_worker.scalars(
            select(models.Job).where(models.Job.payload['batch_id'].astext == batch_id).order_by(models.Job.id).limit(1).with_for_update()
        ).one()
        # A claim that waited on the locked row would fail here rather than hang the suite.
        second_worker.execute(text("SET LOCAL lock_timeout = '2s'"))
        claimed = jobs.claim(second_worker, now)
        assert claimed is not None and claimed.payload['url'] == URLS[1], 'the second worker took the row the first was claiming'
        first_worker.rollback()
        dropped = jobs.claim(first_worker, now)
        assert dropped is not None and dropped.payload['url'] == URLS[0]

        jobs.sweep(sweeper, now + jobs.STALE_CLAIM - dt.timedelta(seconds=1))
        assert state_of(sweeper, dropped) == ('running', 1), 'a live job inside STALE_CLAIM keeps its claim'
        jobs.sweep(sweeper, now + jobs.STALE_CLAIM + dt.timedelta(seconds=1))
        assert state_of(sweeper, dropped) == ('queued', 1), "a dead worker's job is queued again"

        later = now + jobs.STALE_CLAIM + dt.timedelta(seconds=2)
        retried = jobs.claim(second_worker, later)
        assert retried is not None and (retried.id, retried.attempt) == (dropped.id, 2)
        jobs.end(first_worker, dropped, 1, 'done')
        assert state_of(sweeper, dropped) == ('running', 2), 'a run whose claim was taken back writes nothing'

        jobs.sweep(sweeper, later + jobs.STALE_CLAIM + dt.timedelta(seconds=1))
        assert state_of(sweeper, dropped) == ('failed', 2), 'a job that keeps killing its worker ends failed'
        batch = batch_status(sweeper, batch_id)
        assert batch is not None and batch['errors'] == [{'url': URLS[0], 'error': jobs.WORKER_DIED}]

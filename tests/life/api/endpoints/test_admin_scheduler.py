"""The scheduler page's routes, over the queue's recurring kinds."""

import datetime as dt
from zoneinfo import ZoneInfo

import pytest
from fastapi import status
from sqlalchemy import delete
from sqlalchemy import select

from life import models
from life.api import jobs
from life.database.session import create_session
from tests.util import show_status_and_response
from tests.utils.database import database_now
from tests.utils.database import delete_test_data
from tests.utils.database import insert_test_data
from tests.utils.database import test_settings

SCHEDULER = '/admin/scheduler/jobs'
HISTORY = '/admin/scheduler/history'


@pytest.fixture(autouse=True)
def no_recurring_rows_left():
    yield
    with create_session(test_settings) as session:
        session.execute(delete(models.Job).where(models.Job.kind.in_(list(jobs.recurring_kinds()))))
        session.execute(delete(models.JobKindPause))
        session.commit()


def test_the_scheduler_answers_only_the_person(test_api):
    response = test_api.get(SCHEDULER)
    assert response.status_code == status.HTTP_401_UNAUTHORIZED, show_status_and_response(response)


def test_each_task_is_next_due_at_one_on_the_persons_clock_and_pauses_until_a_time(test_api_logged_in):
    response = test_api_logged_in.get(SCHEDULER)
    assert response.status_code == status.HTTP_200_OK, show_status_and_response(response)
    listed = response.json()
    assert [task['kind'] for task in listed] == ['autotasks', 'autofun']
    for task in listed:
        next_due = dt.datetime.fromisoformat(task['next_due_at']).astimezone(ZoneInfo(task['zone']))
        assert (task['schedule'], next_due.time(), task['paused']) == ('daily at 01:00', dt.time(1), False)

    until = (dt.datetime.now(dt.UTC) + dt.timedelta(days=7)).replace(microsecond=0)
    paused = test_api_logged_in.post(f'{SCHEDULER}/autofun/pause', json={'until': until.isoformat()})
    assert paused.status_code == status.HTTP_200_OK, show_status_and_response(paused)
    assert paused.json()['paused'] is True
    assert dt.datetime.fromisoformat(paused.json()['paused_until']) == until

    resumed = test_api_logged_in.post(f'{SCHEDULER}/autofun/resume')
    assert (resumed.json()['paused'], resumed.json()['paused_until']) == (False, None)

    unnamed = test_api_logged_in.post(f'{SCHEDULER}/no_such_kind/pause')
    assert unnamed.status_code == status.HTTP_404_NOT_FOUND, show_status_and_response(unnamed)


@pytest.fixture
def autotasks():
    insert_test_data('tasks')
    insert_test_data('autotasks')
    yield
    delete_test_data('tasks')
    delete_test_data('autotasks')


def test_run_now_runs_the_task_and_records_it(test_api_logged_in, autotasks):
    asked = test_api_logged_in.post(f'{SCHEDULER}/autotasks/run')
    assert asked.status_code == status.HTTP_202_ACCEPTED, show_status_and_response(asked)
    assert asked.json()['last_run']['status'] == 'queued'

    with jobs.queue_session(test_settings) as session:
        assert jobs.run_one(session, database_now(), 'test')

    history = test_api_logged_in.get(HISTORY, params={'kind': 'autotasks'})
    assert history.status_code == status.HTTP_200_OK, show_status_and_response(history)
    [run] = history.json()
    assert (run['status'], run['actor'], run['occurrence']) == ('done', 'jobs/autotasks', None)
    with create_session(test_settings) as session:
        writers = session.execute(
            select(models.RecordChange.actor, models.RecordChange.job_run_id).where(models.RecordChange.table_name == 'tasks').distinct()
        ).all()
    assert ('jobs/autotasks', str(run['id'])) in writers, "the run's task copies are audited under its kind and its row"

"""`since` and `until` on the reads bounded by time.

Every such read takes its window through one dependency and one helper, so the
two column kinds are pinned once each: a timestamp column on `/tasks/completed`
and a calendar-day column on `/habits/completed`.
"""

import datetime as dt

import pytest
from fastapi import status

from life import models
from tests.factories import TaskFactory
from tests.util import show_status_and_response


def ok_rows(response) -> list[dict]:
    assert response.status_code == status.HTTP_200_OK, show_status_and_response(response)
    return response.json()


@pytest.fixture
def client_with_completed_tasks(txn_api_logged_in):
    client, _ = txn_api_logged_in
    for name, month in (('june', 6), ('july', 7), ('august', 8)):
        TaskFactory(name=name, complete_date=dt.datetime(2026, month, 15, 12, tzinfo=dt.UTC))
    return client


def completed_names(client, **window) -> set[str]:
    return {row['name'] for row in ok_rows(client.get('/tasks/completed', params=window))}


def test_since_is_inside_the_window_and_until_is_past_it(client_with_completed_tasks):
    """The rows are stamped at exactly the two edges, and either bound narrows alone."""
    july, august = '2026-07-15T12:00:00Z', '2026-08-15T08:00:00-04:00'

    assert completed_names(client_with_completed_tasks, since=july, until=august) == {'july'}
    assert completed_names(client_with_completed_tasks, since=july) == {'july', 'august'}
    assert completed_names(client_with_completed_tasks, until=july) == {'june'}


def test_a_calendar_day_column_is_read_in_the_request_zone(txn_api_logged_in):
    """A day is kept when its span in the zone overlaps the window.

    The UTC spelling of New York's midnight names the same instant, so it keeps
    the same days. A window ending at midnight stops before that day, and one
    ending later in the day reaches into it.
    """
    client, session = txn_api_logged_in
    category = models.HabitCategory(name='Windowed reads', is_current=True)
    session.add(category)
    session.flush()
    session.add_all(
        [models.HabitCompleted(name=f'day {day}', category_id=category.id, complete_date=dt.date(2026, 8, day)) for day in (14, 15, 16)]
    )
    session.flush()

    def days(since: str, until: str) -> list[str]:
        params = {'since': since, 'until': until, 'timezone': 'America/New_York'}
        return sorted(row['complete_date'] for row in ok_rows(client.get('/habits/completed', params=params)))

    assert days('2026-08-15T00:00:00-04:00', '2026-08-16T00:00:00-04:00') == ['2026-08-15']
    assert days('2026-08-15T04:00:00Z', '2026-08-16T04:00:00Z') == ['2026-08-15']
    assert days('2026-08-15T00:00:00-04:00', '2026-08-16T09:30:00-04:00') == ['2026-08-15', '2026-08-16']


@pytest.mark.parametrize(
    'window',
    [
        {'since': '2026-07-15'},
        {'until': '2026-07-15T12:00:00'},
        {'since': '7d'},
        {'since': '2026-08-01T00:00:00Z', 'until': '2026-07-01T00:00:00Z'},
    ],
    ids=['a bare day', 'no offset', 'a span', 'since after until'],
)
def test_a_bound_that_names_no_instant_or_runs_backward_is_a_422(client_with_completed_tasks, window):
    """The client resolves days and spans, so either reaching the API is a caller's mistake."""
    response = client_with_completed_tasks.get('/tasks/completed', params=window)
    assert response.status_code == status.HTTP_422_UNPROCESSABLE_CONTENT, show_status_and_response(response)

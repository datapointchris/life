"""The tick across workers: each worker ticks, and each occurrence of a recurring kind is queued once."""

import datetime as dt
import threading
from zoneinfo import ZoneInfo

import pytest
from sqlalchemy import delete
from sqlalchemy import select

from life import models
from life.api import jobs
from life.database.session import create_session
from life.person import the_person
from tests.utils.database import test_settings

NEW_YORK = ZoneInfo('America/New_York')


def at(day: int, hour: int) -> dt.datetime:
    return dt.datetime(2026, 12, day, hour, tzinfo=NEW_YORK)


def occurrence(kind: str, day: int) -> str:
    return f'{kind}@2026-12-{day:02d}'


def move_the_person_to(zone: str) -> None:
    with create_session(test_settings) as session:
        person = the_person(session, test_settings)
        person.preferences = {**(person.preferences or {}), 'timezone': zone}
        session.commit()


@pytest.fixture
def person_in_new_york():
    with create_session(test_settings) as session:
        held = dict(the_person(session, test_settings).preferences or {})
    move_the_person_to('America/New_York')
    yield
    with create_session(test_settings) as session:
        the_person(session, test_settings).preferences = held
        session.commit()


@pytest.fixture
def no_recurring_rows_left():
    """A recurring row left due would be the next claim in every other test of the queue."""
    yield
    with create_session(test_settings) as session:
        session.execute(delete(models.Job).where(models.Job.kind.in_(list(jobs.recurring_kinds()))))
        session.execute(delete(models.JobKindPause))
        session.commit()


def tick(now: dt.datetime) -> None:
    with jobs.queue_session(test_settings) as session:
        jobs.queue_due_occurrences(session, now, test_settings)


def queued(kind: str) -> list[str | None]:
    with create_session(test_settings) as session:
        return list(session.scalars(select(models.Job.occurrence).where(models.Job.kind == kind).order_by(models.Job.due_at)))


def test_each_due_occurrence_is_queued_once_whoever_ticks(person_in_new_york, no_recurring_rows_left):
    together = threading.Barrier(2)

    def pod() -> None:
        with jobs.queue_session(test_settings) as session:
            together.wait(timeout=10)
            jobs.queue_due_occurrences(session, at(20, 15), test_settings)

    pods = [threading.Thread(target=pod) for _ in range(2)]
    for thread in pods:
        thread.start()
    for thread in pods:
        thread.join(timeout=30)
    assert not any(thread.is_alive() for thread in pods)
    assert queued('autotasks') == [occurrence('autotasks', 20)], 'two pods ticking together queue one row'

    move_the_person_to('America/Los_Angeles')
    tick(at(20, 16))
    move_the_person_to('America/New_York')
    assert queued('autotasks') == [occurrence('autotasks', 20)], 'a zone changed after the run queues the day no second time'

    tick(at(23, 15))
    assert queued('autotasks') == [occurrence('autotasks', 20), occurrence('autotasks', 23)], 'a missed 01:00 runs once, late'

    with jobs.queue_session(test_settings) as session:
        jobs.pause_kind(session, 'autofun', None)
    tick(at(24, 15))
    assert queued('autofun') == [occurrence('autofun', 20), occurrence('autofun', 23)], 'a paused kind is not queued'
    assert occurrence('autotasks', 24) in queued('autotasks')

    with jobs.queue_session(test_settings) as session:
        jobs.resume_kind(session, 'autofun')
    tick(at(24, 16))
    tick(at(24, 17))
    assert queued('autofun')[-1] == occurrence('autofun', 24), "a Resume after a pause across 01:00 runs that day's occurrence"

    with jobs.queue_session(test_settings) as session:
        jobs.pause_kind(session, 'autofun', at(25, 12))
    tick(at(25, 11))
    assert queued('autofun')[-1] == occurrence('autofun', 24), 'a pause holds until its end'
    tick(at(25, 13))
    assert queued('autofun')[-1] == occurrence('autofun', 25), 'a pause past its end is ignored'
    assert len(queued('autofun')) == 4

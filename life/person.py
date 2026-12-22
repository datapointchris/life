"""The one person life serves: the lowest-id users row.

`LIFE_PERSON_EMAIL` only names the row a fresh database is seeded with. A test
database holds a login beside it, and the person is the row seeded first.

The API's `caller` and the queue's daily tasks both read the person here, so a
job reaches the row without importing the API's request dependencies.
"""

from zoneinfo import ZoneInfo

from sqlalchemy import select
from sqlalchemy.orm import Session

from life import models
from life.models.user import CALENDAR_FALLBACK_ZONE


class PersonMissing(RuntimeError):
    """The users table holds no row, so no request can be the person."""


def the_person(session: Session) -> models.User:
    """The users row seeded first, or `PersonMissing`."""
    if person := session.scalars(select(models.User).order_by(models.User.id).limit(1)).first():
        return person
    raise PersonMissing('the users table holds no row')


def person_calendar_zone(session: Session) -> ZoneInfo:
    """The zone the queue's calendar reads days in: the person's, or UTC while the users table is empty.

    No task, autotask or habit row records a user, so the person is the one user a job can ask.
    """
    try:
        return ZoneInfo(the_person(session).calendar_zone)
    except PersonMissing:
        return ZoneInfo(CALENDAR_FALLBACK_ZONE)

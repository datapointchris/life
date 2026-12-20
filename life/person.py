"""The one person life serves: the users row `PERSON_EMAIL` names.

The API's `caller` and the queue's daily tasks both read the person here, so a
job reaches the row without importing the API's request dependencies.
"""

from zoneinfo import ZoneInfo

from sqlalchemy import select
from sqlalchemy.orm import Session

from life import models
from life.config import Settings
from life.models.user import CALENDAR_FALLBACK_ZONE


class PersonMissing(RuntimeError):
    """No users row carries `PERSON_EMAIL`, so no request can be the person."""


def the_person(session: Session, settings: Settings) -> models.User:
    """The users row `PERSON_EMAIL` names, or `PersonMissing`."""
    email = settings.auth.person_email
    if person := session.scalars(select(models.User).where(models.User.email == email)).first():
        return person
    raise PersonMissing(f'no users row carries PERSON_EMAIL {email!r}')


def person_calendar_zone(session: Session, settings: Settings) -> ZoneInfo:
    """The zone the queue's calendar reads days in: the person's, or UTC while no row carries `PERSON_EMAIL`.

    No task, autotask or habit row records a user, so the person is the one user a job can ask.
    """
    try:
        return ZoneInfo(the_person(session, settings).calendar_zone)
    except PersonMissing:
        return ZoneInfo(CALENDAR_FALLBACK_ZONE)

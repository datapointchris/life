"""The one person life serves: the users row `PERSON_EMAIL` names.

The API's `caller` and the scheduler's jobs both read the person here, so the
scheduler reaches the row without importing the API's request dependencies.
"""

from sqlalchemy import select
from sqlalchemy.orm import Session

from life import models
from life.config import Settings


class PersonMissing(RuntimeError):
    """No users row carries `PERSON_EMAIL`, so no request can be the person."""


def the_person(session: Session, settings: Settings) -> models.User:
    """The users row `PERSON_EMAIL` names, or `PersonMissing`."""
    email = settings.auth.person_email
    if person := session.scalars(select(models.User).where(models.User.email == email)).first():
        return person
    raise PersonMissing(f'no users row carries PERSON_EMAIL {email!r}')
